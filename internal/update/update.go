// Package update checks and installs releases published by Reva on GitHub.
package update

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf8"
)

const Current = "0.25.5"
const Feed = "https://api.github.com/repos/runbrick/Reva/releases/latest"
const releaseRoot = "https://github.com/runbrick/Reva/releases/"
const latestPage = releaseRoot + "latest"
const rawNotesRoot = "https://raw.githubusercontent.com/runbrick/Reva/"
const maxNotesBytes = 16 << 10

var (
	ErrNoRelease   = errors.New("no published release")
	ErrRateLimited = errors.New("GitHub API rate limit exceeded")
)

// RateLimitError reports that GitHub rejected the release API request due to rate limiting.
type RateLimitError struct {
	Status  string
	ResetAt time.Time
	Message string
}

func (e *RateLimitError) Error() string {
	if !e.ResetAt.IsZero() {
		return fmt.Sprintf("GitHub release API rate limit exceeded (resets at %s)", e.ResetAt.Local().Format("15:04"))
	}
	return "GitHub release API rate limit exceeded"
}

func (e *RateLimitError) Unwrap() error { return ErrRateLimited }

type Release struct {
	Version string
	URL     string
	// Notes holds the Markdown release notes published from docs/releases/<version>.md.
	Notes  string
	assets []releaseAsset
}

type releaseAsset struct {
	Name   string `json:"name"`
	URL    string `json:"browser_download_url"`
	Size   int64  `json:"size"`
	Digest string `json:"digest"`
}

type cachedFeedRelease struct {
	etag    string
	release Release
}

var (
	feedCacheMu sync.Mutex
	feedCache   = map[string]cachedFeedRelease{}
)

func noRedirect(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }

func noRedirectClient(client *http.Client) *http.Client {
	if client == nil {
		return &http.Client{Timeout: 15 * time.Second, CheckRedirect: noRedirect}
	}
	cloned := *client
	cloned.CheckRedirect = noRedirect
	return &cloned
}

func cloneRelease(r Release) Release {
	r.assets = slices.Clone(r.assets)
	return r
}

func cachedRelease(feed string) (cachedFeedRelease, bool) {
	feedCacheMu.Lock()
	defer feedCacheMu.Unlock()
	entry, ok := feedCache[feed]
	if !ok {
		return cachedFeedRelease{}, false
	}
	entry.release = cloneRelease(entry.release)
	return entry, true
}

func storeCachedRelease(feed, etag string, release Release) {
	if etag == "" {
		return
	}
	feedCacheMu.Lock()
	defer feedCacheMu.Unlock()
	if len(feedCache) >= 16 {
		clear(feedCache)
	}
	feedCache[feed] = cachedFeedRelease{etag: etag, release: cloneRelease(release)}
}

// Check resolves the latest published Reva release while avoiding unnecessary
// GitHub REST API calls that share a strict unauthenticated IP rate limit.
func Check(ctx context.Context) (Release, error) {
	return checkRelease(ctx, nil, Current, latestPage, Feed, releaseRoot, rawNotesRoot, currentAssetName)
}

func checkRelease(
	ctx context.Context,
	client *http.Client,
	current, pageURL, apiFeed, downloadBase, notesBase string,
	assetNameForVersion func(string) string,
) (Release, error) {
	webRelease, webErr := latestFromRedirect(ctx, client, pageURL)
	if errors.Is(webErr, ErrNoRelease) {
		return Release{}, ErrNoRelease
	}
	if webErr == nil {
		if !Newer(current, webRelease.Version) {
			return webRelease, nil
		}
		if apiRelease, apiErr := Latest(ctx, client, apiFeed); apiErr == nil &&
			(apiRelease.Version == webRelease.Version || Newer(webRelease.Version, apiRelease.Version)) {
			if apiRelease.Notes == "" && notesBase != "" {
				if notes, ok := fetchReleaseNotes(ctx, client, apiRelease.Version, notesBase); ok {
					apiRelease.Notes = notes
				}
			}
			return apiRelease, nil
		}
		if assetNameForVersion != nil {
			if name := assetNameForVersion(webRelease.Version); name != "" {
				if asset, ok := fetchAssetFromChecksums(ctx, client, webRelease.Version, downloadBase, name); ok {
					webRelease.assets = []releaseAsset{asset}
				}
			}
		}
		if notesBase != "" {
			if notes, ok := fetchReleaseNotes(ctx, client, webRelease.Version, notesBase); ok {
				webRelease.Notes = notes
			}
		}
		return webRelease, nil
	}
	if ctx.Err() != nil {
		return Release{}, ctx.Err()
	}
	apiRelease, err := Latest(ctx, client, apiFeed)
	if err == nil && apiRelease.Notes == "" && notesBase != "" {
		if notes, ok := fetchReleaseNotes(ctx, client, apiRelease.Version, notesBase); ok {
			apiRelease.Notes = notes
		}
	}
	return apiRelease, err
}

func fetchReleaseNotes(ctx context.Context, client *http.Client, version, notesBase string) (string, bool) {
	if _, valid := parse(version); !valid || strings.TrimSpace(notesBase) == "" {
		return "", false
	}
	base := strings.TrimRight(notesBase, "/") + "/"
	notesURL := base + "v" + version + "/docs/releases/" + version + ".md"
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, notesURL, nil)
	if err != nil {
		return "", false
	}
	req.Header.Set("User-Agent", "Reva/"+Current)
	resp, err := noRedirectClient(client).Do(req)
	if err != nil {
		return "", false
	}
	data, readErr := io.ReadAll(io.LimitReader(resp.Body, maxNotesBytes+1))
	_ = resp.Body.Close()
	if readErr != nil || resp.StatusCode != http.StatusOK {
		return "", false
	}
	notes := strings.TrimSpace(cutUTF8(string(data), maxNotesBytes))
	if notes == "" {
		return "", false
	}
	return notes, true
}

func cutUTF8(text string, limit int) string {
	if len(text) <= limit {
		return text
	}
	for limit > 0 && !utf8.RuneStart(text[limit]) {
		limit--
	}
	return text[:limit]
}

func latestFromRedirect(ctx context.Context, client *http.Client, pageURL string) (Release, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, pageURL, nil)
	if err != nil {
		return Release{}, err
	}
	req.Header.Set("User-Agent", "Reva/"+Current)
	resp, err := noRedirectClient(client).Do(req)
	if err != nil {
		return Release{}, err
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusNotFound {
		return Release{}, ErrNoRelease
	}
	switch resp.StatusCode {
	case http.StatusMovedPermanently, http.StatusFound, http.StatusSeeOther,
		http.StatusTemporaryRedirect, http.StatusPermanentRedirect:
	default:
		return Release{}, fmt.Errorf("GitHub releases page: %s", resp.Status)
	}
	loc := strings.TrimSpace(resp.Header.Get("Location"))
	if loc == strings.TrimSuffix(releaseRoot, "/") || loc == releaseRoot {
		return Release{}, ErrNoRelease
	}
	tag, ok := strings.CutPrefix(loc, releaseRoot+"tag/")
	if !ok {
		return Release{}, errors.New("GitHub releases page: invalid redirect")
	}
	version := strings.TrimPrefix(tag, "v")
	if _, valid := parse(version); !valid || tag != "v"+version {
		return Release{}, errors.New("GitHub releases page: invalid release")
	}
	return Release{Version: version, URL: loc}, nil
}

func fetchAssetFromChecksums(ctx context.Context, client *http.Client, version, downloadBase, name string) (releaseAsset, bool) {
	if name == "" {
		return releaseAsset{}, false
	}
	if _, valid := parse(version); !valid {
		return releaseAsset{}, false
	}
	httpClient := client
	if httpClient == nil {
		httpClient = &http.Client{Timeout: 15 * time.Second, CheckRedirect: assetRedirect}
	}
	base := strings.TrimRight(downloadBase, "/") + "/"
	sumsURL := base + "download/v" + version + "/SHA256SUMS"
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, sumsURL, nil)
	if err != nil {
		return releaseAsset{}, false
	}
	req.Header.Set("User-Agent", "Reva/"+Current)
	resp, err := httpClient.Do(req)
	if err != nil {
		return releaseAsset{}, false
	}
	const maxChecksumsBytes = 64 << 10
	data, readErr := io.ReadAll(io.LimitReader(resp.Body, maxChecksumsBytes+1))
	_ = resp.Body.Close()
	if readErr != nil || resp.StatusCode != http.StatusOK || len(data) > maxChecksumsBytes {
		return releaseAsset{}, false
	}
	digest, ok := parseChecksumDigest(data, name)
	if !ok {
		return releaseAsset{}, false
	}
	headURL := base + "download/v" + version + "/" + name
	headReq, err := http.NewRequestWithContext(ctx, http.MethodHead, headURL, nil)
	if err != nil {
		return releaseAsset{}, false
	}
	headReq.Header.Set("User-Agent", "Reva/"+Current)
	headResp, err := httpClient.Do(headReq)
	if err != nil {
		return releaseAsset{}, false
	}
	_ = headResp.Body.Close()
	if headResp.StatusCode != http.StatusOK || headResp.ContentLength <= 0 || headResp.ContentLength > maxAssetBytes {
		return releaseAsset{}, false
	}
	return releaseAsset{
		Name:   name,
		URL:    releaseRoot + "download/v" + version + "/" + name,
		Size:   headResp.ContentLength,
		Digest: digest,
	}, true
}

func parseChecksumDigest(data []byte, target string) (string, bool) {
	var found string
	scanner := bufio.NewScanner(bytes.NewReader(data))
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" {
			continue
		}
		hexHash, rest, ok := strings.Cut(line, " ")
		if !ok {
			continue
		}
		file := strings.TrimLeft(rest, " \t")
		file = strings.TrimPrefix(file, "*")
		if file != target {
			continue
		}
		digest := "sha256:" + strings.ToLower(hexHash)
		if !validDigest(digest) || found != "" {
			return "", false
		}
		found = digest
	}
	if scanner.Err() != nil || found == "" {
		return "", false
	}
	return found, true
}

func parseRateLimitError(resp *http.Response) *RateLimitError {
	var apiErr struct {
		Message string `json:"message"`
	}
	const maxErrorBytes = 4 << 10
	if data, err := io.ReadAll(io.LimitReader(resp.Body, maxErrorBytes)); err == nil {
		_ = json.Unmarshal(data, &apiErr)
	}
	msg := strings.TrimSpace(apiErr.Message)
	remaining := strings.TrimSpace(resp.Header.Get("X-RateLimit-Remaining"))
	retryAfter := strings.TrimSpace(resp.Header.Get("Retry-After"))
	isRateLimit := resp.StatusCode == http.StatusTooManyRequests ||
		remaining == "0" ||
		retryAfter != "" ||
		strings.Contains(strings.ToLower(msg), "rate limit")
	if !isRateLimit {
		return nil
	}
	var resetAt time.Time
	if rawReset := strings.TrimSpace(resp.Header.Get("X-RateLimit-Reset")); rawReset != "" {
		if sec, err := strconv.ParseInt(rawReset, 10, 64); err == nil && sec > 0 {
			resetAt = time.Unix(sec, 0)
		}
	}
	if resetAt.IsZero() && retryAfter != "" {
		if sec, err := strconv.ParseInt(retryAfter, 10, 64); err == nil && sec > 0 {
			resetAt = time.Now().Add(time.Duration(sec) * time.Second)
		} else if parsed, err := http.ParseTime(retryAfter); err == nil {
			resetAt = parsed
		}
	}
	return &RateLimitError{
		Status:  resp.Status,
		ResetAt: resetAt,
		Message: msg,
	}
}

// Latest reads only a bounded GitHub response. The caller chooses when to check.
func Latest(ctx context.Context, client *http.Client, feed string) (Release, error) {
	if client == nil {
		client = noRedirectClient(nil)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, feed, nil)
	if err != nil {
		return Release{}, err
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", "Reva/"+Current)
	cached, hasCache := cachedRelease(feed)
	if hasCache && cached.etag != "" {
		req.Header.Set("If-None-Match", cached.etag)
	}
	resp, err := client.Do(req)
	if err != nil {
		return Release{}, err
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusNotModified && hasCache {
		return cached.release, nil
	}
	if resp.StatusCode == http.StatusNotFound {
		return Release{}, ErrNoRelease
	}
	if resp.StatusCode == http.StatusForbidden || resp.StatusCode == http.StatusTooManyRequests {
		if rlErr := parseRateLimitError(resp); rlErr != nil {
			return Release{}, rlErr
		}
	}
	if resp.StatusCode != http.StatusOK {
		return Release{}, fmt.Errorf("GitHub release API: %s", resp.Status)
	}
	var body struct {
		Tag        string         `json:"tag_name"`
		URL        string         `json:"html_url"`
		Notes      string         `json:"body"`
		Draft      bool           `json:"draft"`
		Prerelease bool           `json:"prerelease"`
		Assets     []releaseAsset `json:"assets"`
	}
	const maxMetadataBytes = 1 << 20
	data, err := io.ReadAll(io.LimitReader(resp.Body, maxMetadataBytes+1))
	if err != nil {
		return Release{}, err
	}
	if len(data) > maxMetadataBytes {
		return Release{}, errors.New("GitHub release API: response is too large")
	}
	if err := json.Unmarshal(data, &body); err != nil {
		return Release{}, fmt.Errorf("GitHub release API: %w", err)
	}
	version := strings.TrimPrefix(body.Tag, "v")
	if _, valid := parse(version); !valid || body.Draft || body.Prerelease ||
		body.Tag != "v"+version || body.URL != releaseRoot+"tag/"+body.Tag {
		return Release{}, errors.New("GitHub release API: invalid release")
	}
	release := Release{
		Version: version,
		URL:     body.URL,
		Notes:   strings.TrimSpace(cutUTF8(body.Notes, maxNotesBytes)),
		assets:  body.Assets,
	}
	if etag := strings.TrimSpace(resp.Header.Get("ETag")); etag != "" {
		storeCachedRelease(feed, etag, release)
	}
	return release, nil
}

func Newer(current, latest string) bool {
	a, okA := parse(strings.TrimPrefix(current, "v"))
	b, okB := parse(strings.TrimPrefix(latest, "v"))
	if !okA || !okB {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return b[i] > a[i]
		}
	}
	return false
}

func parse(version string) ([3]int, bool) {
	var parts [3]int
	fields := strings.Split(version, ".")
	if len(fields) != 3 {
		return parts, false
	}
	for i, field := range fields {
		if field == "" || (len(field) > 1 && field[0] == '0') {
			return parts, false
		}
		if strings.Trim(field, "0123456789") != "" {
			return parts, false
		}
		n, err := strconv.Atoi(field)
		if err != nil || n < 0 || n > 1<<20 {
			return parts, false
		}
		parts[i] = n
	}
	return parts, true
}
