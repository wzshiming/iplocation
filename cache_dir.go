package iplocation

import (
	"os"
	"path/filepath"
)

// DefaultCacheDir returns the directory remote databases are cached in
// when no WithCachePath is given: ~/.iplocation.
func DefaultCacheDir() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, ".iplocation"), nil
}
