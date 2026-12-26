package main

import (
	"bytes"
	"errors"
	"fmt"
	"strings"
	"testing"
)

const (
	headSHA   = "0123456789abcdef0123456789abcdef01234567"
	originSHA = "0123456789abcdef0123456789abcdef01234567"
)

type fakeRepo struct {
	git    map[string]string
	gitErr map[string]error
	gh     map[string]string
	ghErr  map[string]error
	files  map[string]string
	writes map[string]string
}

func newFakeRepo() *fakeRepo {
	return &fakeRepo{
		git:    map[string]string{},
		gitErr: map[string]error{},
		gh:     map[string]string{},
		ghErr:  map[string]error{},
		files:  map[string]string{},
		writes: map[string]string{},
	}
}

func (f *fakeRepo) deps() deps {
	lookup := func(table map[string]string, failures map[string]error) func(args ...string) (string, error) {
		return func(args ...string) (string, error) {
			key := strings.Join(args, " ")
			if err := failures[key]; err != nil {
				return "", err
			}
			value, ok := table[key]
			if !ok {
				return "", fmt.Errorf("unexpected call: %s", key)
			}
			return value, nil
		}
	}
	return deps{
		git: lookup(f.git, f.gitErr),
		gh:  lookup(f.gh, f.ghErr),
		read: func(file string) ([]byte, error) {
			value, ok := f.files[file]
			if !ok {
				return nil, errors.New("no such file")
			}
			return []byte(value), nil
		},
		write: func(file string, body []byte) error {
			f.files[file] = string(body)
			f.writes[file] = string(body)
			return nil
		},
	}
}

func (f *fakeRepo) standard(releases, runs string) {
	f.git["status --porcelain"] = "?? docs/releases/0.22.0.md"
	f.git["branch --show-current"] = "main"
	f.git["fetch -q origin main"] = ""
	f.git["rev-parse HEAD"] = headSHA
	f.git["rev-parse origin/main"] = originSHA
	f.gitErr["rev-parse --verify refs/tags/v0.22.0"] = errors.New("not found")
	f.git["ls-remote --tags origin refs/tags/v0.22.0"] = ""
	f.gh["release list --limit 50 --json tagName,isDraft,isPrerelease"] = releases
	f.gh["run list --workflow "+ciWorkflow+" --commit "+headSHA+" --limit 1 --json status,conclusion,url"] = runs
	f.files[manifestFile] = "[app]\nname = \"Reva\"\nversion = \"0.21.1\"\n"
	f.files[updateFile] = "package update\n\nconst Current = \"0.21.1\"\n"
	f.files["docs/releases/0.22.0.md"] = "## 新功能\n\n- 支持 Reqable 导入。\n"
}

const (
	stableReleases = `[{"tagName":"v0.21.1","isDraft":false,"isPrerelease":false},{"tagName":"v0.21.0","isDraft":false,"isPrerelease":false},{"tagName":"v0.22.0","isDraft":true,"isPrerelease":false},{"tagName":"v0.23.0","isDraft":false,"isPrerelease":true}]`
	greenRuns      = `[{"status":"completed","conclusion":"success","url":"https://example.test/run/1"}]`
)

func TestPrepareBumpsBothVersionFiles(t *testing.T) {
	repo := newFakeRepo()
	repo.standard(stableReleases, greenRuns)
	var out bytes.Buffer
	if err := prepare(repo.deps(), options{version: "0.22.0"}, &out); err != nil {
		t.Fatal(err)
	}
	if got := repo.writes[manifestFile]; got != "[app]\nname = \"Reva\"\nversion = \"0.22.0\"\n" {
		t.Fatalf("manifest = %q", got)
	}
	if got := repo.writes[updateFile]; got != "package update\n\nconst Current = \"0.22.0\"\n" {
		t.Fatalf("update.go = %q", got)
	}
	for _, want := range []string{
		"next after v0.21.1",
		"v0.22.0 exists neither locally nor on origin",
		"CI for 0123456 passed",
		"git tag -a --cleanup=verbatim v0.22.0 -F docs/releases/0.22.0.md",
		"git push --atomic origin HEAD:refs/heads/main refs/tags/v0.22.0",
	} {
		if !strings.Contains(out.String(), want) {
			t.Fatalf("output misses %q:\n%s", want, out.String())
		}
	}
}

func TestPrepareBlocks(t *testing.T) {
	tests := []struct {
		name   string
		mutate func(*fakeRepo, *options)
		want   string
	}{
		{
			name: "dirty worktree",
			mutate: func(r *fakeRepo, _ *options) {
				r.git["status --porcelain"] = " M viva.toml"
			},
			want: "worktree is not clean",
		},
		{
			name: "wrong branch",
			mutate: func(r *fakeRepo, _ *options) {
				r.git["branch --show-current"] = "feature"
			},
			want: "on main",
		},
		{
			name: "behind origin",
			mutate: func(r *fakeRepo, _ *options) {
				r.git["rev-parse origin/main"] = "ffffffffffffffffffffffffffffffffffffffff"
			},
			want: "not origin/main",
		},
		{
			name: "tag exists locally",
			mutate: func(r *fakeRepo, _ *options) {
				delete(r.gitErr, "rev-parse --verify refs/tags/v0.22.0")
				r.git["rev-parse --verify refs/tags/v0.22.0"] = headSHA
			},
			want: "already exists locally",
		},
		{
			name: "tag exists remotely",
			mutate: func(r *fakeRepo, _ *options) {
				r.git["ls-remote --tags origin refs/tags/v0.22.0"] = "abc\trefs/tags/v0.22.0"
			},
			want: "already exists on origin",
		},
		{
			name: "english notes are allowed too",
			mutate: func(r *fakeRepo, _ *options) {
				r.git["status --porcelain"] = "?? docs/releases/0.22.0.md\n?? docs/releases/0.22.0.en.md"
			},
			want: "",
		},
		{
			name: "other untracked file blocks",
			mutate: func(r *fakeRepo, _ *options) {
				r.git["status --porcelain"] = "?? docs/releases/0.22.0.md\n?? scratch.txt"
			},
			want: "worktree is not clean",
		},
		{
			name: "missing notes",
			mutate: func(r *fakeRepo, _ *options) {
				delete(r.files, "docs/releases/0.22.0.md")
			},
			want: "is missing",
		},
		{
			name: "empty notes",
			mutate: func(r *fakeRepo, _ *options) {
				r.files["docs/releases/0.22.0.md"] = "   \n\t\n"
			},
			want: "is empty",
		},
		{
			name: "version not newer",
			mutate: func(r *fakeRepo, o *options) {
				o.version = "0.21.1"
				r.git["status --porcelain"] = "?? docs/releases/0.21.1.md"
			},
			want: "not newer than the last release",
		},
		{
			name: "manifest and update version mismatch",
			mutate: func(r *fakeRepo, _ *options) {
				r.files[updateFile] = "package update\n\nconst Current = \"0.20.0\"\n"
			},
			want: "make them agree first",
		},
		{
			name: "ci failed",
			mutate: func(r *fakeRepo, _ *options) {
				r.gh["run list --workflow "+ciWorkflow+" --commit "+headSHA+" --limit 1 --json status,conclusion,url"] =
					`[{"status":"completed","conclusion":"failure","url":"https://example.test/run/2"}]`
			},
			want: `concluded "failure"`,
		},
		{
			name: "ci pending blocks by default",
			mutate: func(r *fakeRepo, _ *options) {
				r.gh["run list --workflow "+ciWorkflow+" --commit "+headSHA+" --limit 1 --json status,conclusion,url"] =
					`[{"status":"in_progress","conclusion":"","url":"https://example.test/run/3"}]`
			},
			want: "is in_progress",
		},
		{
			name: "ci pending allowed with flag",
			mutate: func(r *fakeRepo, o *options) {
				o.allowCIPending = true
				r.gh["run list --workflow "+ciWorkflow+" --commit "+headSHA+" --limit 1 --json status,conclusion,url"] =
					`[{"status":"in_progress","conclusion":"","url":"https://example.test/run/3"}]`
			},
			want: "",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			repo := newFakeRepo()
			repo.standard(stableReleases, greenRuns)
			opts := options{version: "0.22.0"}
			tc.mutate(repo, &opts)
			var out bytes.Buffer
			err := prepare(repo.deps(), opts, &out)
			if tc.want == "" {
				if err != nil {
					t.Fatalf("unexpected error: %v", err)
				}
				return
			}
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("err = %v, want substring %q", err, tc.want)
			}
		})
	}
}

func TestPrepareDryRunDoesNotWrite(t *testing.T) {
	repo := newFakeRepo()
	repo.standard(stableReleases, greenRuns)
	var out bytes.Buffer
	if err := prepare(repo.deps(), options{version: "0.22.0", dryRun: true}, &out); err != nil {
		t.Fatal(err)
	}
	if len(repo.writes) != 0 {
		t.Fatalf("dry run wrote files: %+v", repo.writes)
	}
	if !strings.Contains(out.String(), "dry run") {
		t.Fatalf("expected dry run notice in output:\n%s", out.String())
	}
}
