package git

import (
	"os"
	"sync"
	"time"
)

// fingerprint is stat info for one path that reflects repo state changes.
type fingerprint struct {
	mtime  int64 // UnixNano
	size   int64
	exists bool
}

func statFingerprint(p string) fingerprint {
	fi, err := os.Stat(p)
	if err != nil {
		return fingerprint{}
	}
	return fingerprint{mtime: fi.ModTime().UnixNano(), size: fi.Size(), exists: true}
}

// cacheKey combines the paths that change when index, refs or commits change.
type cacheKey [6]fingerprint

func computeCacheKey(gitDir string) cacheKey {
	return cacheKey{
		statFingerprint(gitDir + "/index"),
		statFingerprint(gitDir + "/HEAD"),
		statFingerprint(gitDir + "/packed-refs"),
		statFingerprint(gitDir + "/refs"),
		// Branch refs move via lock+rename inside refs/heads, which leaves
		// the refs directory itself untouched.
		statFingerprint(gitDir + "/refs/heads"),
		// fetch rewrites remote-tracking refs under refs/remotes/<remote>/
		// (name varies) and always rewrites FETCH_HEAD; FETCH_HEAD is the
		// one marker every fetch moves.
		statFingerprint(gitDir + "/FETCH_HEAD"),
	}
}

type cacheEntry struct {
	status RepoStatus
	key    cacheKey
	at     time.Time
}

// cacheTTL bounds how long a cached status may be served without re-checking.
// The key above can't see every worktree edit (editing a file doesn't touch
// .git by itself), so an entry also expires after this long.
const cacheTTL = 30 * time.Second

var (
	cacheMu  sync.Mutex
	cacheMap = map[string]cacheEntry{}
)

// CachedStatus returns a cached RepoStatus while the composite key is
// unchanged and the entry is younger than cacheTTL; otherwise recomputes.
func CachedStatus(path string) (*RepoStatus, error) {
	gitDir := path + "/.git"
	if _, err := os.Stat(gitDir); err != nil {
		return Status(path)
	}
	key := computeCacheKey(gitDir)

	cacheMu.Lock()
	entry, ok := cacheMap[path]
	if ok && entry.key == key && time.Since(entry.at) < cacheTTL {
		cacheMu.Unlock()
		s := entry.status
		return &s, nil
	}
	cacheMu.Unlock()

	s, err := Status(path)
	if err != nil {
		return nil, err
	}

	cacheMu.Lock()
	cacheMap[path] = cacheEntry{status: *s, key: key, at: time.Now()}
	cacheMu.Unlock()

	return s, nil
}

// InvalidateCache removes a path from the cache, forcing a fresh status
// check on the next call.
func InvalidateCache(path string) {
	cacheMu.Lock()
	delete(cacheMap, path)
	cacheMu.Unlock()
}

// InvalidateAll drops every cached entry (used by manual refresh 'r').
func InvalidateAll() {
	cacheMu.Lock()
	cacheMap = map[string]cacheEntry{}
	cacheMu.Unlock()
}
