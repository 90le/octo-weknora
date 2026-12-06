package localfolder

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/Tencent/WeKnora/internal/types"
	"github.com/stretchr/testify/require"
)

// TestMain removes the production settle pause for the whole package: the
// decision logic is what these tests cover, and every test fixture is written
// "now", so the real three-second wait would only make the suite slow. The
// pause itself is still taken (and counted by swapSettlePause).
func TestMain(m *testing.M) {
	stabilitySettleDelay = func(ctx context.Context) error { return ctx.Err() }
	os.Exit(m.Run())
}

// swapSettlePause replaces the production pause and returns a counter of how
// many times a pause was requested. Tests decide what happens during the pause.
func swapSettlePause(t *testing.T, during func()) *int {
	t.Helper()
	calls := 0
	original := stabilitySettleDelay
	stabilitySettleDelay = func(context.Context) error {
		calls++
		if during != nil {
			during()
		}
		return nil
	}
	t.Cleanup(func() { stabilitySettleDelay = original })
	return &calls
}

// ageFiles moves fixture modification times outside the recently-written window
// so the pre-pass ignores them.
func ageFiles(t *testing.T, files ...string) {
	t.Helper()
	old := time.Now().Add(-recentWriteWindow - time.Hour)
	for _, name := range files {
		require.NoError(t, os.Chtimes(name, old, old))
	}
}

func openRootForTest(t *testing.T, root string) *os.Root {
	t.Helper()
	handle, err := os.OpenRoot(root)
	require.NoError(t, err)
	t.Cleanup(func() { _ = handle.Close() })
	return handle
}

// A file that grows during the pause is still being written: the pass must not
// read it.
func TestStabilityPassSkipsFileStillBeingWritten(t *testing.T) {
	ctx, root, cfg, _ := localFixture(t)
	cfg.Settings["mode"] = "documents"
	target := filepath.Join(root, "report.docx")
	require.NoError(t, os.WriteFile(target, []byte("partial"), 0o600))
	handle := openRootForTest(t, root)

	first, err := recentlyWrittenCandidates(ctx, handle, "", cfg, time.Now())
	require.NoError(t, err)
	require.Contains(t, first, "report.docx")

	// Grow the file exactly during the pause, where a real copy would be writing.
	calls := swapSettlePause(t, func() {
		file, openErr := os.OpenFile(target, os.O_APPEND|os.O_WRONLY, 0o600)
		require.NoError(t, openErr)
		_, writeErr := file.WriteString("-more-bytes")
		require.NoError(t, writeErr)
		require.NoError(t, file.Close())
	})
	unstable, err := unstableRecentlyWrittenFiles(ctx, handle, first, stabilitySettleDelay)
	require.NoError(t, err)
	require.True(t, unstable["report.docx"], "a file that grew during the pause is not stable")
	require.Equal(t, 1, *calls, "the whole pass must pause once, not once per file")
}

// A recently written file whose writer already finished is read this pass.
func TestStabilityPassKeepsFileThatStoppedChanging(t *testing.T) {
	ctx, root, cfg, _ := localFixture(t)
	cfg.Settings["mode"] = "documents"
	target := filepath.Join(root, "finished.pdf")
	require.NoError(t, os.WriteFile(target, []byte("complete"), 0o600))
	handle := openRootForTest(t, root)

	first, err := recentlyWrittenCandidates(ctx, handle, "", cfg, time.Now())
	require.NoError(t, err)
	require.Contains(t, first, "finished.pdf")

	swapSettlePause(t, nil)
	unstable, err := unstableRecentlyWrittenFiles(ctx, handle, first, stabilitySettleDelay)
	require.NoError(t, err)
	require.False(t, unstable["finished.pdf"], "an unchanged file must be read this pass")
}

// Files modified long before the walk cost nothing: no candidate, no pause.
func TestStabilityPassIgnoresOldFilesWithoutWaiting(t *testing.T) {
	ctx, root, cfg, _ := localFixture(t)
	cfg.Settings["mode"] = "documents"
	target := filepath.Join(root, "archive.pdf")
	require.NoError(t, os.WriteFile(target, []byte("old"), 0o600))
	ageFiles(t, target)
	handle := openRootForTest(t, root)

	first, err := recentlyWrittenCandidates(ctx, handle, "", cfg, time.Now())
	require.NoError(t, err)
	require.Empty(t, first, "a file modified long before the walk is not a stability candidate")

	calls := swapSettlePause(t, nil)
	unstable, err := unstableRecentlyWrittenFiles(ctx, handle, first, stabilitySettleDelay)
	require.NoError(t, err)
	require.Empty(t, unstable)
	require.Zero(t, *calls, "an empty candidate set must not wait at all")
}

// A file removed during the pause must not be read this pass.
func TestStabilityPassTreatsVanishedFileAsUnstable(t *testing.T) {
	ctx, root, cfg, _ := localFixture(t)
	cfg.Settings["mode"] = "documents"
	target := filepath.Join(root, "vanishing.pdf")
	require.NoError(t, os.WriteFile(target, []byte("here"), 0o600))
	handle := openRootForTest(t, root)

	first, err := recentlyWrittenCandidates(ctx, handle, "", cfg, time.Now())
	require.NoError(t, err)
	require.Contains(t, first, "vanishing.pdf")

	swapSettlePause(t, func() { require.NoError(t, os.Remove(target)) })
	unstable, err := unstableRecentlyWrittenFiles(ctx, handle, first, stabilitySettleDelay)
	require.NoError(t, err)
	require.True(t, unstable["vanishing.pdf"], "a file removed during the pause must not be read")
}

// A size change with an unchanged mtime still means the writer was active.
func TestStabilityPassCountsSizeChangeAsUnstable(t *testing.T) {
	ctx, root, cfg, _ := localFixture(t)
	cfg.Settings["mode"] = "documents"
	target := filepath.Join(root, "growing.pdf")
	require.NoError(t, os.WriteFile(target, []byte("12345678"), 0o600))
	handle := openRootForTest(t, root)

	first, err := recentlyWrittenCandidates(ctx, handle, "", cfg, time.Now())
	require.NoError(t, err)
	require.Contains(t, first, "growing.pdf")

	info, err := os.Stat(target)
	require.NoError(t, err)
	require.NoError(t, os.WriteFile(target, []byte("1234567890"), 0o600))
	require.NoError(t, os.Chtimes(target, info.ModTime(), info.ModTime()))

	unstable, err := unstableRecentlyWrittenFiles(ctx, handle, first, func(context.Context) error { return nil })
	require.NoError(t, err)
	require.True(t, unstable["growing.pdf"], "a size change means the writer was still active")
}

func TestSameFileVersionComparesSizeAndModTime(t *testing.T) {
	now := time.Now()
	base := recentlyWrittenSample{size: 10, modTime: now}
	require.True(t, sameFileVersion(base, recentlyWrittenSample{size: 10, modTime: now}))
	require.False(t, sameFileVersion(base, recentlyWrittenSample{size: 11, modTime: now}))
	require.False(t, sameFileVersion(base, recentlyWrittenSample{size: 10, modTime: now.Add(time.Second)}))
}

// Cancellation during the pause stops the pass instead of reading stale files.
func TestStabilityPassHonoursContextCancellation(t *testing.T) {
	ctx, root, cfg, _ := localFixture(t)
	cfg.Settings["mode"] = "documents"
	target := filepath.Join(root, "cancel.pdf")
	require.NoError(t, os.WriteFile(target, []byte("data"), 0o600))
	handle := openRootForTest(t, root)

	first, err := recentlyWrittenCandidates(ctx, handle, "", cfg, time.Now())
	require.NoError(t, err)
	require.Contains(t, first, "cancel.pdf")

	cancelled, cancel := context.WithCancel(context.Background())
	cancel()
	_, err = unstableRecentlyWrittenFiles(cancelled, handle, first, func(ctx context.Context) error {
		return sleepWithContext(ctx, time.Hour)
	})
	require.ErrorIs(t, err, context.Canceled)
}

// The pre-pass must not become a way to read a path that became a symlink.
func TestStabilityPassRejectsSymlinkedComponent(t *testing.T) {
	ctx, root, cfg, _ := localFixture(t)
	cfg.Settings["mode"] = "documents"
	require.NoError(t, os.Mkdir(filepath.Join(root, "sub"), 0o700))
	require.NoError(t, os.WriteFile(filepath.Join(root, "sub", "doc.pdf"), []byte("data"), 0o600))
	handle := openRootForTest(t, root)

	first, err := recentlyWrittenCandidates(ctx, handle, "", cfg, time.Now())
	require.NoError(t, err)
	require.Contains(t, first, "sub/doc.pdf")

	// Replace the directory with a symlink while the pause is running.
	outside := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(outside, "doc.pdf"), []byte("other"), 0o600))
	swapSettlePause(t, func() {
		require.NoError(t, os.RemoveAll(filepath.Join(root, "sub")))
		if err := os.Symlink(outside, filepath.Join(root, "sub")); err != nil {
			t.Skip("symlinks unavailable")
		}
	})
	unstable, err := unstableRecentlyWrittenFiles(ctx, handle, first, stabilitySettleDelay)
	require.NoError(t, err)
	require.True(t, unstable["sub/doc.pdf"], "a symlinked component must be treated as unstable")
}

// A folder of old files must not grow a pause in the full document scan.
func TestDocumentStreamPausesAtMostOncePerPass(t *testing.T) {
	ctx, root, cfg, connector := localFixture(t)
	cfg.Settings["mode"] = "documents"
	for _, name := range []string{"a.pdf", "b.pdf", "c.pdf"} {
		require.NoError(t, os.WriteFile(filepath.Join(root, name), []byte("data-"+name), 0o600))
	}

	calls := swapSettlePause(t, nil)
	_, err := connector.FetchStream(ctx, cfg, nil, &localStreamRecorder{})
	require.NoError(t, err)
	require.Equal(t, 1, *calls, "three recently written files must share one settle pause")
}

// A configured subdirectory must keep candidate keys identical to the paths the
// document pass reports; otherwise the stability gate silently matches nothing.
func TestDocumentStreamStabilityUsesTheSamePathsAsTheWalkInSubdirectory(t *testing.T) {
	ctx, root, cfg, connector := localFixture(t)
	cfg.Settings["mode"] = "documents"
	cfg.Settings["directory"] = "docs"
	require.NoError(t, os.Mkdir(filepath.Join(root, "docs"), 0o700))
	target := filepath.Join(root, "docs", "guide.docx")
	require.NoError(t, os.WriteFile(target, []byte("partial"), 0o600))

	swapSettlePause(t, func() {
		file, openErr := os.OpenFile(target, os.O_APPEND|os.O_WRONLY, 0o600)
		require.NoError(t, openErr)
		_, writeErr := file.WriteString("-still-copying")
		require.NoError(t, writeErr)
		require.NoError(t, file.Close())
	})
	h := &localStreamRecorder{}
	cursor, err := connector.FetchStream(ctx, cfg, nil, h)
	require.NoError(t, err)
	requireNoIngestedItem(t, h.items, "docs/guide.docx")
	require.True(t, containsState(h.states, "docs/guide.docx", "failed", "local_changed"),
		"the skipped subdirectory file must be recorded with its reason")
	require.NotContains(t, cursor.ConnectorCursor["files"].(map[string]string), "docs/guide.docx")
}

// A file that changed during the pause is reported as failed and retried next
// pass rather than uploaded half-finished.
func TestDocumentStreamSkipsFileUnstableAcrossThePause(t *testing.T) {
	ctx, root, cfg, connector := localFixture(t)
	cfg.Settings["mode"] = "documents"
	target := filepath.Join(root, "copying.docx")
	require.NoError(t, os.WriteFile(target, []byte("partial"), 0o600))

	// Only the first pass sees a live writer; the retry pass must find the file
	// stable, otherwise the pause itself would keep it out forever.
	writes := 0
	swapSettlePause(t, func() {
		if writes > 0 {
			return
		}
		writes++
		file, openErr := os.OpenFile(target, os.O_APPEND|os.O_WRONLY, 0o600)
		require.NoError(t, openErr)
		_, writeErr := file.WriteString("-still-copying")
		require.NoError(t, writeErr)
		require.NoError(t, file.Close())
	})
	h := &localStreamRecorder{}
	cursor, err := connector.FetchStream(ctx, cfg, nil, h)
	require.NoError(t, err)

	requireNoIngestedItem(t, h.items, "copying.docx")
	require.True(t, containsState(h.states, "copying.docx", "failed", "local_changed"),
		"the skipped file must be recorded with its reason")
	require.NotContains(t, cursor.ConnectorCursor["files"].(map[string]string), "copying.docx")

	// Next pass, with the copy finished and stable, ingests it.
	second := &localStreamRecorder{}
	_, err = connector.FetchStream(ctx, cfg, cursor, second)
	require.NoError(t, err)
	require.Len(t, second.items, 1)
	require.Equal(t, "copying.docx", second.items[0].Title)
	require.Empty(t, second.items[0].Metadata["error"], "the finished file must ingest cleanly")
}

func containsState(states []types.LocalSourceFileState, p, status, reason string) bool {
	for _, state := range states {
		if state.Path == p && state.Status == status && state.Reason == reason {
			return true
		}
	}
	return false
}

// requireNoIngestedItem asserts the path never reached the knowledge pipeline
// as content. A skipped file still emits a recorded failure item (so the user
// sees why it was skipped); an ingested item carries no error metadata.
func requireNoIngestedItem(t *testing.T, items []types.FetchedItem, title string) {
	t.Helper()
	for _, item := range items {
		if item.Title == title && item.Metadata["error"] == "" {
			t.Fatalf("%s was ingested instead of skipped: %+v", title, item)
		}
	}
}

// A watched folder may live on a filesystem with finer time resolution than the
// database keeps (a WSL v9fs mount reports nanoseconds). Comparing the raw
// times would never match the value read back, so the fast path would read and
// hash every file in every round.
func TestSameModTimeComparesAtStoredPrecision(t *testing.T) {
	base := time.Date(2026, 12, 6, 15, 30, 12, 123456000, time.UTC)
	nanos := base.Add(789 * time.Nanosecond)
	require.True(t, sameModTime(base, nanos), "sub-microsecond digits must not count as a change")
	require.Equal(t, base, storedModTime(nanos), "storage keeps microseconds")

	later := base.Add(2 * time.Microsecond)
	require.False(t, sameModTime(base, later), "a real microsecond change must still count")
	require.False(t, sameModTime(base, base.Add(time.Second)), "a second apart must differ")
}

// The unchanged path must round-trip the stored value: what the sweep writes
// has to compare equal to the same file on the next pass.
func TestUnchangedObservationRoundTripsThroughStoragePrecision(t *testing.T) {
	now := time.Now()
	fileTime := now.Add(999 * time.Nanosecond)
	stored := storedModTime(fileTime)
	require.True(t, sameModTime(stored, fileTime),
		"a stored observation must match the same file on the next pass")
}
