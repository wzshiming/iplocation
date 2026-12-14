package iplocation

import (
	"os"
	"path/filepath"
	"sync"
)

// CacheDirEnv is the environment variable that overrides the default
// cache directory.
const CacheDirEnv = "IPLOCATION_CACHE_DIR"

var (
	cacheDirMut sync.Mutex
	cacheDir    string
)

// SetCacheDir sets the directory remote databases are cached in.
// It only affects databases that have not been used yet, so call it
// before the first lookup.
func SetCacheDir(dir string) {
	cacheDirMut.Lock()
	defer cacheDirMut.Unlock()
	cacheDir = dir
}

// CacheDir returns the directory remote databases are cached in:
// the one given to SetCacheDir, else $IPLOCATION_CACHE_DIR,
// else ~/.iplocation.
func CacheDir() (string, error) {
	cacheDirMut.Lock()
	defer cacheDirMut.Unlock()
	if cacheDir != "" {
		return cacheDir, nil
	}
	if dir := os.Getenv(CacheDirEnv); dir != "" {
		return dir, nil
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, ".iplocation"), nil
}
