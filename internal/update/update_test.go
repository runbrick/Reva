package update

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"regexp"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestCurrentMatchesManifest(t *testing.T) {
	data, err := os.ReadFile("../../viva.toml")
	if err != nil {
		t.Fatal(err)
	}
	match := regexp.MustCompile(`(?m)^version\s*=\s*"([^"]+)"`).FindSubmatch(data)
	if len(match) != 2 || string(match[1]) != Current {
		t.Fatalf("manifest version %q, current %q", match, Current)
	}
}

func TestNewer(t *testing.T) {
	for _, tc := range []struct {
		current, latest string
		want            bool
	}{
		{"0.2.0", "0.2.1", true}, {"v0.2.0", "v0.3.0", true},
		{"0.9.0", "0.10.0", true}, {"1.0.0", "1.0.0", false},
		{"1.0.0", "0.9.0", false}, {"dev", "2.0.0", false},
		{"1.0.0", "1.0.0.1", false}, {"1.0.0", "1.01.0", false},
	} {
		if got := Newer(tc.current, tc.latest); got != tc.want {
			t.Errorf("Newer(%q, %q) = %t, want %t", tc.current, tc.latest, got, tc.want)
		}
	}
}

func TestLatestReadsReleaseAndHandlesMissingRelease(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("User-Agent") != "Reva/"+Current {
			t.Error("missing user agent")
		}
		if r.URL.Path == "/missing" {
			http.NotFound(w, r)
			return
		}
		w.Write([]byte(`{"tag_name":"v0.3.0","html_url":"https://github.com/runbrick/Reva/releases/tag/v0.3.0","body":"## 新功能\n\n- 支持 Reqable 导入。\n"}`))
	}))
	defer server.Close()
	release, err := Latest(context.Background(), server.Client(), server.URL)
	if err != nil || release.Version != "0.3.0" || release.URL != "https://github.com/runbrick/Reva/releases/tag/v0.3.0" ||
		!strings.Contains(release.Notes, "支持 Reqable 导入") {
		t.Fatalf("release %+v, error %v", release, err)
	}
	_, err = Latest(context.Background(), server.Client(), server.URL+"/missing")
	if !errors.Is(err, ErrNoRelease) {
		t.Fatalf("missing release error %v", err)
	}
}

func TestLatestRejectsUnsafeAndUnpublishedReleases(t *testing.T) {
	for name, body := range map[string]string{
		"draft":      `{"tag_name":"v0.3.0","draft":true,"html_url":"https://github.com/runbrick/Reva/releases/tag/v0.3.0"}`,
		"prerelease": `{"tag_name":"v0.3.0","prerelease":true,"html_url":"https://github.com/runbrick/Reva/releases/tag/v0.3.0"}`,
		"bad tag":    `{"tag_name":"nightly","html_url":"https://github.com/runbrick/Reva/releases/tag/nightly"}`,
		"other repo": `{"tag_name":"v0.3.0","html_url":"https://github.com/other/repo/releases/tag/v0.3.0"}`,
		"unsafe url": `{"tag_name":"v0.3.0","html_url":"javascript:alert(1)"}`,
		"too large":  strings.Repeat("x", 1<<20+10),
	} {
		t.Run(name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.Write([]byte(body)) }))
			defer server.Close()
			if _, err := Latest(context.Background(), server.Client(), server.URL); err == nil {
				t.Fatal("invalid release was accepted")
			}
		})
	}
}

func TestLatestUsesETagCacheOnNotModified(t *testing.T) {
	var hits atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n := hits.Add(1)
		if n == 1 {
			w.Header().Set("ETag", `W/"v0.3.0"`)
			_, _ = w.Write([]byte(`{"tag_name":"v0.3.0","html_url":"https://github.com/runbrick/Reva/releases/tag/v0.3.0"}`))
			return
		}
		if got := r.Header.Get("If-None-Match"); got != `W/"v0.3.0"` {
			t.Errorf("second request If-None-Match = %q, want %q", got, `W/"v0.3.0"`)
		}
		w.WriteHeader(http.StatusNotModified)
	}))
	defer server.Close()

	first, err := Latest(t.Context(), server.Client(), server.URL)
	if err != nil || first.Version != "0.3.0" {
		t.Fatalf("first call = %+v, %v", first, err)
	}
	second, err := Latest(t.Context(), server.Client(), server.URL)
	if err != nil || second.Version != "0.3.0" || second.URL != first.URL {
		t.Fatalf("second call = %+v, %v", second, err)
	}
	if hits.Load() != 2 {
		t.Fatalf("server hits = %d, want 2", hits.Load())
	}
}

func TestLatestDetectsRateLimitError(t *testing.T) {
	reset := time.Unix(1800000000, 0)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/rate-limited":
			w.Header().Set("X-RateLimit-Remaining", "0")
			w.Header().Set("X-RateLimit-Reset", strconv.FormatInt(reset.Unix(), 10))
			w.WriteHeader(http.StatusForbidden)
			_, _ = w.Write([]byte(`{"message":"API rate limit exceeded for 1.2.3.4"}`))
		case "/plain-403":
			w.WriteHeader(http.StatusForbidden)
			_, _ = w.Write([]byte(`{"message":"Repository access blocked"}`))
		}
	}))
	defer server.Close()

	_, err := Latest(t.Context(), server.Client(), server.URL+"/rate-limited")
	var rlErr *RateLimitError
	if !errors.Is(err, ErrRateLimited) || !errors.As(err, &rlErr) {
		t.Fatalf("expected RateLimitError, got %v", err)
	}
	if !rlErr.ResetAt.Equal(reset) {
		t.Fatalf("ResetAt = %v, want %v", rlErr.ResetAt, reset)
	}

	_, err = Latest(t.Context(), server.Client(), server.URL+"/plain-403")
	if err == nil || errors.Is(err, ErrRateLimited) || !strings.Contains(err.Error(), "403 Forbidden") {
		t.Fatalf("plain 403 error = %v, want non-rate-limit 403", err)
	}
}

func TestCheckSkipsAPIWhenUpToDateOrNoRelease(t *testing.T) {
	for _, tc := range []struct {
		name     string
		location string
		wantErr  error
		wantVer  string
	}{
		{"up to date", releaseRoot + "tag/v" + Current, nil, Current},
		{"no release", strings.TrimSuffix(releaseRoot, "/"), ErrNoRelease, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var apiHits atomic.Int32
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				switch r.URL.Path {
				case "/releases/latest":
					w.Header().Set("Location", tc.location)
					w.WriteHeader(http.StatusFound)
				case "/api/latest":
					apiHits.Add(1)
					w.WriteHeader(http.StatusForbidden)
				default:
					http.NotFound(w, r)
				}
			}))
			defer server.Close()

			release, err := checkRelease(
				t.Context(),
				server.Client(),
				Current,
				server.URL+"/releases/latest",
				server.URL+"/api/latest",
				server.URL+"/",
				server.URL+"/raw/",
				nil,
			)
			if !errors.Is(err, tc.wantErr) {
				t.Fatalf("err = %v, want %v", err, tc.wantErr)
			}
			if release.Version != tc.wantVer {
				t.Fatalf("version = %q, want %q", release.Version, tc.wantVer)
			}
			if apiHits.Load() != 0 {
				t.Fatalf("expected 0 API calls, got %d", apiHits.Load())
			}
		})
	}
}

func TestCheckFallsBackToChecksumsWhenAPIRateLimited(t *testing.T) {
	const nextVersion = "9.2.0"
	const pkgName = "reva-9.2.0-windows-amd64-setup.exe"
	const pkgSize = 12345
	hash := fmt.Sprintf("%x", sha256.Sum256([]byte("installer")))

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/releases/latest":
			w.Header().Set("Location", releaseRoot+"tag/v"+nextVersion)
			w.WriteHeader(http.StatusFound)
		case "/api/latest":
			w.Header().Set("X-RateLimit-Remaining", "0")
			w.WriteHeader(http.StatusForbidden)
			_, _ = w.Write([]byte(`{"message":"API rate limit exceeded"}`))
		case "/download/v" + nextVersion + "/SHA256SUMS":
			fmt.Fprintf(w, "%s  %s\n", hash, pkgName)
		case "/download/v" + nextVersion + "/" + pkgName:
			if r.Method != http.MethodHead {
				t.Errorf("expected HEAD for asset size, got %s", r.Method)
			}
			w.Header().Set("Content-Length", strconv.Itoa(pkgSize))
			w.WriteHeader(http.StatusOK)
		case "/raw/v" + nextVersion + "/docs/releases/" + nextVersion + ".md":
			_, _ = w.Write([]byte("## 新功能\n\n- 支持请求全链路追踪。\n"))
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()

	release, err := checkRelease(
		t.Context(),
		server.Client(),
		Current,
		server.URL+"/releases/latest",
		server.URL+"/api/latest",
		server.URL+"/",
		server.URL+"/raw/",
		func(v string) string { return assetName(v, "windows", "amd64", setup) },
	)
	if err != nil {
		t.Fatalf("checkRelease failed: %v", err)
	}
	if release.Version != nextVersion || release.URL != releaseRoot+"tag/v"+nextVersion {
		t.Fatalf("unexpected release: %+v", release)
	}
	if !strings.Contains(release.Notes, "支持请求全链路追踪") {
		t.Fatalf("expected fallback notes from docs/releases, got %q", release.Notes)
	}
	offer := release.offerFor("windows", "amd64", "reva.exe", setup)
	if !offer.Available() {
		t.Fatal("expected fallback offer to be available")
	}
	if offer.asset.Size != pkgSize || offer.asset.Digest != "sha256:"+hash ||
		offer.asset.URL != releaseRoot+"download/v"+nextVersion+"/"+pkgName {
		t.Fatalf("unexpected fallback asset: %+v", offer.asset)
	}
}

func TestCheckFallsBackToManualReleaseWhenAPIAndChecksumsFail(t *testing.T) {
	const nextVersion = "9.3.0"
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/releases/latest":
			w.Header().Set("Location", releaseRoot+"tag/v"+nextVersion)
			w.WriteHeader(http.StatusFound)
		case "/api/latest":
			w.Header().Set("X-RateLimit-Remaining", "0")
			w.WriteHeader(http.StatusForbidden)
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()

	release, err := checkRelease(
		t.Context(),
		server.Client(),
		Current,
		server.URL+"/releases/latest",
		server.URL+"/api/latest",
		server.URL+"/",
		server.URL+"/raw/",
		func(v string) string { return assetName(v, "windows", "amd64", setup) },
	)
	if err != nil {
		t.Fatalf("checkRelease failed: %v", err)
	}
	if release.Version != nextVersion || release.URL != releaseRoot+"tag/v"+nextVersion {
		t.Fatalf("unexpected release: %+v", release)
	}
	if release.offerFor("windows", "amd64", "reva.exe", setup).Available() {
		t.Fatal("expected manual-only release when checksums are unavailable")
	}
}

func TestCheckFallsBackToAPIWhenRedirectFails(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/releases/latest":
			w.WriteHeader(http.StatusBadGateway)
		case "/api/ok":
			_, _ = w.Write([]byte(`{"tag_name":"v9.4.0","html_url":"https://github.com/runbrick/Reva/releases/tag/v9.4.0"}`))
		case "/api/limited":
			w.Header().Set("X-RateLimit-Remaining", "0")
			w.WriteHeader(http.StatusForbidden)
		}
	}))
	defer server.Close()

	release, err := checkRelease(t.Context(), server.Client(), Current, server.URL+"/releases/latest", server.URL+"/api/ok", server.URL+"/", server.URL+"/raw/", nil)
	if err != nil || release.Version != "9.4.0" {
		t.Fatalf("fallback ok = %+v, %v", release, err)
	}
	_, err = checkRelease(t.Context(), server.Client(), Current, server.URL+"/releases/latest", server.URL+"/api/limited", server.URL+"/", server.URL+"/raw/", nil)
	if !errors.Is(err, ErrRateLimited) {
		t.Fatalf("fallback limited err = %v, want ErrRateLimited", err)
	}
}

func TestLatestFromRedirectRejectsUnsafeRedirects(t *testing.T) {
	for name, tc := range map[string]struct {
		status   int
		location string
	}{
		"other repo":  {http.StatusFound, "https://github.com/other/repo/releases/tag/v1.0.0"},
		"unsafe url":  {http.StatusFound, "javascript:alert(1)"},
		"bad tag":     {http.StatusFound, releaseRoot + "tag/nightly"},
		"no redirect": {http.StatusOK, ""},
	} {
		t.Run(name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				if tc.location != "" {
					w.Header().Set("Location", tc.location)
				}
				w.WriteHeader(tc.status)
			}))
			defer server.Close()
			if _, err := latestFromRedirect(t.Context(), server.Client(), server.URL); err == nil {
				t.Fatal("invalid redirect was accepted")
			}
		})
	}
}

func TestParseChecksumDigest(t *testing.T) {
	good := strings.Repeat("a", 64)
	if got, ok := parseChecksumDigest([]byte(good+"  reva.zip\n"), "reva.zip"); !ok || got != "sha256:"+good {
		t.Fatalf("two-space format = %q, %t", got, ok)
	}
	if got, ok := parseChecksumDigest([]byte(strings.ToUpper(good)+" *reva.zip\r\n"), "reva.zip"); !ok || got != "sha256:"+good {
		t.Fatalf("binary format = %q, %t", got, ok)
	}
	for name, data := range map[string]string{
		"duplicate": good + "  reva.zip\n" + good + "  reva.zip\n",
		"bad hex":   "zzzz  reva.zip\n",
		"missing":   good + "  other.zip\n",
	} {
		t.Run(name, func(t *testing.T) {
			if _, ok := parseChecksumDigest([]byte(data), "reva.zip"); ok {
				t.Fatal("invalid checksums input was accepted")
			}
		})
	}
}

func TestCheckFetchesDocsReleasesNotesWhenAPIBodyEmpty(t *testing.T) {
	const nextVersion = "9.5.0"
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/releases/latest":
			w.Header().Set("Location", releaseRoot+"tag/v"+nextVersion)
			w.WriteHeader(http.StatusFound)
		case "/api/latest":
			_, _ = w.Write([]byte(`{"tag_name":"v9.5.0","html_url":"https://github.com/runbrick/Reva/releases/tag/v9.5.0","body":""}`))
		case "/raw/v9.5.0/docs/releases/9.5.0.md":
			_, _ = w.Write([]byte("## 新功能\n\n- 升级弹窗展示版本更新说明。\n"))
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()

	release, err := checkRelease(t.Context(), server.Client(), Current, server.URL+"/releases/latest", server.URL+"/api/latest", server.URL+"/", server.URL+"/raw/", nil)
	if err != nil {
		t.Fatalf("checkRelease failed: %v", err)
	}
	if !strings.Contains(release.Notes, "升级弹窗展示版本更新说明") {
		t.Fatalf("Notes = %q, want docs/releases fallback", release.Notes)
	}
}
