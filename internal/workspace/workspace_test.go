package workspace

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

func TestRegistryLocalLifecycleAndDefaultCompat(t *testing.T) {
	baseDir := t.TempDir()
	reg, err := OpenRegistry(baseDir)
	if err != nil {
		t.Fatal(err)
	}
	if got := reg.Active(); !got.Default || got.Path != baseDir {
		t.Fatalf("expected default workspace at %s, got %+v", baseDir, got)
	}

	ws, err := reg.CreateLocal("Team API", "")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(ws.Path); err != nil {
		t.Fatalf("workspace dir not created: %v", err)
	}
	if _, err := reg.Switch(ws.ID); err != nil {
		t.Fatal(err)
	}
	if reg.Active().ID != ws.ID {
		t.Fatal("active workspace did not switch")
	}

	reloaded, err := OpenRegistry(baseDir)
	if err != nil {
		t.Fatal(err)
	}
	if reloaded.Active().ID != ws.ID || len(reloaded.List()) != 2 {
		t.Fatalf("reloaded registry mismatch: active=%s count=%d", reloaded.Active().ID, len(reloaded.List()))
	}

	if err := reloaded.Delete(DefaultID, false); !errors.Is(err, ErrDeleteDefault) {
		t.Fatalf("expected ErrDeleteDefault, got %v", err)
	}
	if err := reloaded.Delete(ws.ID, true); err != nil {
		t.Fatal(err)
	}
	if reloaded.Active().ID != DefaultID {
		t.Fatal("deleting active workspace did not fall back to default")
	}
}

func TestGitWorkspaceInitClonePushPullAndConflict(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git binary not installed")
	}
	t.Setenv("GIT_AUTHOR_NAME", "Reva Test")
	t.Setenv("GIT_AUTHOR_EMAIL", "test@reva.local")
	t.Setenv("GIT_COMMITTER_NAME", "Reva Test")
	t.Setenv("GIT_COMMITTER_EMAIL", "test@reva.local")
	ctx := context.Background()

	// Create a local bare remote repository (no network).
	remoteDir := filepath.Join(t.TempDir(), "remote.git")
	if err := os.MkdirAll(remoteDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if _, err := runGit(ctx, remoteDir, GitCredentials{}, "init", "--bare"); err != nil {
		t.Fatal(err)
	}

	// Workspace A: init, commit, push to bare remote.
	dirA := filepath.Join(t.TempDir(), "ws-a")
	if err := GitInit(ctx, dirA); err != nil {
		t.Fatal(err)
	}
	if _, err := runGit(ctx, dirA, GitCredentials{}, "checkout", "-b", "main"); err != nil {
		t.Fatal(err)
	}
	if _, err := runGit(ctx, dirA, GitCredentials{}, "remote", "add", "origin", remoteDir); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dirA, "collection.json"), []byte(`{"name":"v1"}`+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	st, err := GitStatusInfo(ctx, dirA)
	if err != nil {
		t.Fatal(err)
	}
	if !st.IsRepo || st.Clean || len(st.Untracked) != 1 {
		t.Fatalf("unexpected status before commit: %+v", st)
	}
	hash, err := GitCommit(ctx, dirA, "initial commit", "Reva Test", "test@reva.local")
	if err != nil || hash == "" {
		t.Fatalf("GitCommit failed: hash=%q err=%v", hash, err)
	}
	if err := GitPush(ctx, dirA, "origin", "main", GitCredentials{}); err != nil {
		t.Fatal(err)
	}

	// Workspace B: clone from bare remote.
	dirB := filepath.Join(t.TempDir(), "ws-b")
	if err := GitClone(ctx, remoteDir, dirB, "main", GitCredentials{}); err != nil {
		t.Fatal(err)
	}
	stB, err := GitStatusInfo(ctx, dirB)
	if err != nil {
		t.Fatal(err)
	}
	if !stB.IsRepo || !stB.Clean || stB.Branch != "main" {
		t.Fatalf("unexpected cloned status: %+v", stB)
	}

	// Create conflicting edits on both A and B to test conflict detection & resolution.
	if err := os.WriteFile(filepath.Join(dirA, "collection.json"), []byte(`{"name":"from-A"}`+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := GitCommit(ctx, dirA, "update from A", "Reva Test", "test@reva.local"); err != nil {
		t.Fatal(err)
	}
	if err := GitPush(ctx, dirA, "origin", "main", GitCredentials{}); err != nil {
		t.Fatal(err)
	}

	if err := os.WriteFile(filepath.Join(dirB, "collection.json"), []byte(`{"name":"from-B"}`+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := GitCommit(ctx, dirB, "update from B", "Reva Test", "test@reva.local"); err != nil {
		t.Fatal(err)
	}

	pullRes, err := GitPull(ctx, dirB, "origin", "main", GitCredentials{})
	if !errors.Is(err, ErrMergeConflict) {
		t.Fatalf("expected ErrMergeConflict, got err=%v res=%+v", err, pullRes)
	}
	if len(pullRes.Conflicts) != 1 || pullRes.Conflicts[0] != "collection.json" {
		t.Fatalf("unexpected conflicts: %+v", pullRes.Conflicts)
	}

	if err := GitResolveConflict(ctx, dirB, "collection.json", "theirs"); err != nil {
		t.Fatal(err)
	}
	if _, err := GitCommit(ctx, dirB, "resolve conflict", "Reva Test", "test@reva.local"); err != nil {
		t.Fatal(err)
	}
	stResolved, err := GitStatusInfo(ctx, dirB)
	if err != nil {
		t.Fatal(err)
	}
	if !stResolved.Clean || len(stResolved.Conflicted) != 0 {
		t.Fatalf("expected clean repo after resolution, got %+v", stResolved)
	}
}
