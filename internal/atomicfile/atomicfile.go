// Package atomicfile replaces files so a reader sees the old content or the
// new one, and removes the temporary files that leftover crashes may leave.
package atomicfile

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// StaleAge is how old a temporary file must be before it is certainly not a
// write in progress.
const StaleAge = 24 * time.Hour

const (
	tempPrefix = ".osmo-save-"
	tempSuffix = ".tmp"
)

// Hooks are the steps tests fail; a nil field is the real one.
type Hooks struct {
	Sync   func(*os.File) error
	Rename func(oldpath, newpath string) error
}

// Write replaces path with data through a temporary file in the same folder,
// which must exist. The temporary file is removed on every exit, including a
// panic, unless the rename put it in place.
func Write(path string, data []byte, perm os.FileMode, h Hooks) (err error) {
	f, err := os.CreateTemp(filepath.Dir(path), tempPrefix+"*"+tempSuffix)
	if err != nil {
		return fmt.Errorf("create temp file for %s: %w", path, err)
	}
	tmp := f.Name()
	renamed := false
	defer func() {
		if !renamed {
			f.Close()
			os.Remove(tmp)
		}
	}()
	if _, err = f.Write(data); err != nil {
		return fmt.Errorf("write %s: %w", tmp, err)
	}
	sync := (*os.File).Sync
	if h.Sync != nil {
		sync = h.Sync
	}
	if err = sync(f); err != nil {
		return fmt.Errorf("sync %s: %w", tmp, err)
	}
	if err = f.Close(); err != nil {
		return fmt.Errorf("close %s: %w", tmp, err)
	}
	if err = os.Chmod(tmp, perm); err != nil {
		return fmt.Errorf("chmod %s: %w", tmp, err)
	}
	rename := os.Rename
	if h.Rename != nil {
		rename = h.Rename
	}
	if err = rename(tmp, path); err != nil {
		return fmt.Errorf("replace %s: %w", path, err)
	}
	renamed = true
	return nil
}

// SweepStale removes the temporary files Write left in dir that are older
// than maxAge, and returns how many. It removes only regular files with both
// the prefix and the suffix Write gives, so nothing else in dir is at risk.
func SweepStale(dir string, now time.Time, maxAge time.Duration) (removed int, err error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		if os.IsNotExist(err) {
			return 0, nil
		}
		return 0, fmt.Errorf("sweep %s: %w", dir, err)
	}
	for _, e := range entries {
		name := e.Name()
		if !e.Type().IsRegular() || !strings.HasPrefix(name, tempPrefix) || !strings.HasSuffix(name, tempSuffix) {
			continue
		}
		info, ierr := e.Info()
		if ierr != nil || now.Sub(info.ModTime()) < maxAge {
			continue
		}
		if rerr := os.Remove(filepath.Join(dir, name)); rerr == nil {
			removed++
		} else if err == nil {
			err = fmt.Errorf("sweep %s: %w", dir, rerr)
		}
	}
	return removed, err
}
