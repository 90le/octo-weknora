package localfolder

import (
	"context"
	"errors"
	"os"
	"path"
	"strings"
	"time"

	"github.com/Tencent/WeKnora/internal/datasource/snapshot"
	"github.com/Tencent/WeKnora/internal/types"
)

// recentlyWrittenSample is one observation of a file the walk is about to read
// because it changed recently. Both samples are taken through the same
// directory handle, so a replaced component cannot redirect them.
type recentlyWrittenSample struct {
	size    int64
	modTime time.Time
}

// recentWriteClock is the source of "now" for the recently-written window.
// Tests replace it to age fixture files without sleeping or lying about mtimes.
var recentWriteClock = time.Now

// sameFileVersion reports whether two observations describe the same complete
// bytes. Size and modification time are the same signals the read itself
// validates against; a difference means the writer was still active.
func sameFileVersion(a, b recentlyWrittenSample) bool {
	return a.size == b.size && sameModTime(a.modTime, b.modTime)
}

// sameModTime compares modification times at the precision the store keeps.
//
// PostgreSQL timestamptz and SQLite both hold microseconds, while the file
// systems a watched folder may live on are finer or coarser: a WSL v9fs mount
// of a Windows drive reports nanosecond values. Comparing the raw time would
// never match what was read back, so the fast path would look at every file in
// every round. Truncating both sides to microseconds makes the comparison
// equal exactly when the stored observation still describes the file.
func sameModTime(a, b time.Time) bool {
	return storedModTime(a).Equal(storedModTime(b))
}

// storedModTime truncates a file time to what the database will keep.
func storedModTime(t time.Time) time.Time {
	return t.Truncate(time.Microsecond)
}

// recentlyWrittenCandidates walks the same tree the document pass will walk and
// records every supported regular file modified within recentWriteWindow.
//
// startDir is the already-descended directory handle (root points at
// startDirectory) and prefix is the path prefix the caller's walk will use, so
// candidate keys match the paths the document pass reports. The first sample is
// taken here, before any parsing, so the pause that follows can happen once for
// the whole folder. Files modified long before the walk are skipped and cost
// nothing beyond one Lstat.
func recentlyWrittenCandidates(
	ctx context.Context, startDir *os.Root, startDirectory string,
	cfg *types.DataSourceConfig, now time.Time,
) (map[string]recentlyWrittenSample, error) {
	samples := map[string]recentlyWrittenSample{}
	cutoff := now.Add(-recentWriteWindow)
	var scan func(*os.Root, string) error
	scan = func(dir *os.Root, prefix string) error {
		if err := ctx.Err(); err != nil {
			return err
		}
		dh, err := dir.Open(".")
		if err != nil {
			return errors.New("source directory read failed")
		}
		entries, err := dh.ReadDir(-1)
		_ = dh.Close()
		if err != nil {
			return errors.New("source directory read failed")
		}
		for _, entry := range entries {
			p := path.Join(prefix, entry.Name())
			if snapshot.Excluded(p, snapshot.Excludes(cfg)) {
				continue
			}
			info, err := dir.Lstat(entry.Name())
			if errors.Is(err, os.ErrNotExist) {
				continue
			}
			if err != nil {
				// The document pass reports per-entry problems; the pre-pass only
				// needs candidates and must not fail the whole walk.
				continue
			}
			if info.Mode()&os.ModeSymlink != 0 {
				continue
			}
			if info.IsDir() {
				child, err := descend(dir, entry.Name())
				if err != nil {
					continue
				}
				err = scan(child, p)
				_ = child.Close()
				if err != nil {
					return err
				}
				continue
			}
			if !info.Mode().IsRegular() || !snapshot.DocumentPath(p) {
				continue
			}
			if !info.ModTime().After(cutoff) {
				continue
			}
			samples[p] = recentlyWrittenSample{size: info.Size(), modTime: info.ModTime()}
		}
		return nil
	}
	if err := scan(startDir, startDirectory); err != nil {
		return nil, err
	}
	return samples, nil
}

// unstableRecentlyWrittenFiles re-samples the candidates after one pause and
// returns the paths whose size or modification time changed. A path that
// disappeared, became unreadable, or turned into a symlink also counts as
// unstable: the walk must not read it this pass.
//
// root must be the source root the candidate keys are relative to (the same one
// sourcePathMissing uses), not the already-descended directory handle. The pause
// is skipped entirely when nothing was written recently, so a folder of old
// documents adds no delay. Callers pick the files up again next pass.
func unstableRecentlyWrittenFiles(
	ctx context.Context,
	root *os.Root,
	samples map[string]recentlyWrittenSample,
	pause func(context.Context) error,
) (map[string]bool, error) {
	if len(samples) == 0 {
		return nil, nil
	}
	if pause != nil {
		if err := pause(ctx); err != nil {
			return nil, err
		}
	}
	unstable := make(map[string]bool, len(samples))
	for p, first := range samples {
		current, err := samplePath(root, p)
		if err != nil || !sameFileVersion(first, current) {
			unstable[p] = true
		}
	}
	return unstable, nil
}

// samplePath re-observes one relative path through the registered root. It
// refuses any component that is not a real directory or file, so a symlink
// planted during the pause cannot redirect the check.
func samplePath(root *os.Root, relative string) (recentlyWrittenSample, error) {
	if !snapshot.SafePath(relative) {
		return recentlyWrittenSample{}, errors.New("invalid source path")
	}
	parts := strings.Split(relative, "/")
	if len(parts) == 0 {
		return recentlyWrittenSample{}, errors.New("invalid source path")
	}
	current, err := root.OpenRoot(".")
	if err != nil {
		return recentlyWrittenSample{}, err
	}
	// The handle moves down one component at a time; every superseded handle is
	// closed immediately and the last one is closed on the way out.
	closeCurrent := func() {
		if current != nil {
			_ = current.Close()
			current = nil
		}
	}
	defer closeCurrent()
	for index, part := range parts {
		info, err := current.Lstat(part)
		if err != nil {
			return recentlyWrittenSample{}, err
		}
		if info.Mode()&os.ModeSymlink != 0 {
			return recentlyWrittenSample{}, errors.New("source path is a symlink")
		}
		if index == len(parts)-1 {
			if !info.Mode().IsRegular() {
				return recentlyWrittenSample{}, errors.New("source path is not a regular file")
			}
			return recentlyWrittenSample{size: info.Size(), modTime: info.ModTime()}, nil
		}
		if !info.IsDir() {
			return recentlyWrittenSample{}, errors.New("source path is not a directory")
		}
		next, err := current.OpenRoot(part)
		if err != nil {
			return recentlyWrittenSample{}, err
		}
		closeCurrent()
		current = next
	}
	return recentlyWrittenSample{}, errors.New("invalid source path")
}
