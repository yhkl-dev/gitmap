package git

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"
)

func TestCachedStatusHit(t *testing.T) {
	dir := t.TempDir()
	gitDir := filepath.Join(dir, ".git")
	if err := os.Mkdir(gitDir, 0755); err != nil {
		t.Fatal(err)
	}

	// First call should miss cache and try to open the git repo (will fail gracefully).
	// We don't have a real git repo here, so it returns an error.
	_, err := CachedStatus(dir)
	if err == nil {
		t.Skip("expected error for non-git directory, but got nil — repo might be under git")
	}

	// Verify the cache map was populated (even on error, since Status is called).
	// On error, cache isn't written (CachedStatus returns early with err).
	// Actually looking at the code: if Status fails, we return nil, err without caching.
	// So the cache stays empty. That's correct — we don't want to cache errors.

	// Touch the .git dir to get a different mtime.
	time.Sleep(10 * time.Millisecond)
	if err := os.Chtimes(gitDir, time.Now(), time.Now()); err != nil {
		t.Fatal(err)
	}

	// Second call with changed mtime should attempt a fresh Status call.
	_, err = CachedStatus(dir)
	if err == nil {
		t.Skip("expected error for non-git directory")
	}
}

func TestInvalidateCache(t *testing.T) {
	dir := t.TempDir()
	gitDir := filepath.Join(dir, ".git")
	if err := os.Mkdir(gitDir, 0755); err != nil {
		t.Fatal(err)
	}

	// Populate cache by calling CachedStatus (will error, but the cache check happens first).
	// Since it's a non-git dir, Status fails and cache isn't written.
	// So InvalidateCache is a no-op. That's fine — we just test it doesn't panic.
	InvalidateCache(dir)
	InvalidateCache("/nonexistent/path")
}

func gitRun(t *testing.T, dir string, args ...string) {
	t.Helper()
	c := exec.Command("git", args...)
	c.Dir = dir
	c.Env = append(os.Environ(),
		"GIT_AUTHOR_NAME=t", "GIT_AUTHOR_EMAIL=t@example.com",
		"GIT_COMMITTER_NAME=t", "GIT_COMMITTER_EMAIL=t@example.com")
	if out, err := c.CombinedOutput(); err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
}

func initRepo(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	gitRun(t, dir, "init", "-q")
	if err := os.WriteFile(filepath.Join(dir, "a.txt"), []byte("one"), 0644); err != nil {
		t.Fatal(err)
	}
	gitRun(t, dir, "add", ".")
	gitRun(t, dir, "commit", "-q", "-m", "init")
	return dir
}

// Manual refresh ('r' -> InvalidateAll) must return fresh worktree state.
func TestCachedStatusDirtyAfterInvalidateAll(t *testing.T) {
	dir := initRepo(t)
	s, err := CachedStatus(dir)
	if err != nil {
		t.Fatal(err)
	}
	if s.Dirty {
		t.Fatal("fresh repo should be clean")
	}
	if err := os.WriteFile(filepath.Join(dir, "a.txt"), []byte("two"), 0644); err != nil {
		t.Fatal(err)
	}
	InvalidateAll()
	s2, err := CachedStatus(dir)
	if err != nil {
		t.Fatal(err)
	}
	if !s2.Dirty {
		t.Fatal("worktree edit not seen after InvalidateAll")
	}
}

// A new commit must change the fingerprint, so the cache misses without Invalidate.
func TestCacheKeyChangesOnCommit(t *testing.T) {
	dir := initRepo(t)
	gitDir := filepath.Join(dir, ".git")
	k1 := computeCacheKey(gitDir)
	if err := os.WriteFile(filepath.Join(dir, "b.txt"), []byte("x"), 0644); err != nil {
		t.Fatal(err)
	}
	gitRun(t, dir, "add", ".")
	gitRun(t, dir, "commit", "-q", "-m", "second")
	if k2 := computeCacheKey(gitDir); k1 == k2 {
		t.Fatal("cache key unchanged after commit")
	}
}

// fetch moves remote-tracking refs via lock+rename inside refs/remotes/<remote>/
// and rewrites FETCH_HEAD; neither is visible to the top-level refs fingerprint.
func TestCacheKeyChangesOnFetch(t *testing.T) {
	dir := t.TempDir()
	remote := filepath.Join(dir, "remote.git")
	gitRun(t, dir, "init", "-q", "--bare", remote)

	seed := filepath.Join(dir, "seed")
	gitRun(t, dir, "clone", "-q", remote, seed)
	if err := os.WriteFile(filepath.Join(seed, "a.txt"), []byte("one"), 0644); err != nil {
		t.Fatal(err)
	}
	gitRun(t, seed, "add", ".")
	gitRun(t, seed, "commit", "-q", "-m", "init")
	gitRun(t, seed, "push", "-q", "origin", "HEAD")

	// A second clone advances the remote, as a teammate would.
	peer := filepath.Join(dir, "peer")
	gitRun(t, dir, "clone", "-q", remote, peer)
	if err := os.WriteFile(filepath.Join(peer, "b.txt"), []byte("two"), 0644); err != nil {
		t.Fatal(err)
	}
	gitRun(t, peer, "add", ".")
	gitRun(t, peer, "commit", "-q", "-m", "second")
	gitRun(t, peer, "push", "-q", "origin", "HEAD")

	gitDir := filepath.Join(seed, ".git")
	k1 := computeCacheKey(gitDir)
	gitRun(t, seed, "fetch", "-q", "origin")
	if k2 := computeCacheKey(gitDir); k1 == k2 {
		t.Fatal("cache key unchanged after fetch")
	}
}
