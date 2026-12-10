package internal

import (
	"context"
	"encoding/json"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// TestRunInitializesEmptyState verifies the first run after a configuration
// manager creates the state file before assigning its owner and mode.
func TestRunInitializesEmptyState(t *testing.T) {
	for _, tc := range []struct {
		mode string
		file string
	}{
		{ModeFolders, stateFileName},
		{ModeFreshness, freshnessStateFile},
	} {
		t.Run(tc.mode, func(t *testing.T) {
			now := time.Date(2026, 11, 5, 12, 0, 0, 0, time.UTC)
			srv := httptest.NewServer(newFakeFresh(now))
			defer srv.Close()
			cfg := freshConfig(t, srv.URL)
			cfg.Mode = tc.mode
			path := filepath.Join(cfg.StateDir, tc.file)
			if err := os.WriteFile(path, nil, 0o600); err != nil {
				t.Fatal(err)
			}
			result := Run(context.Background(), cfg, now)
			if result.Level != OK {
				t.Fatalf("first run: %v %q", result.Level, result.Line)
			}
			data, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			if !json.Valid(data) {
				t.Fatal("first run did not replace empty state with valid JSON")
			}
			info, err := os.Stat(path)
			if err != nil {
				t.Fatal(err)
			}
			if info.Mode().Perm() != 0o600 {
				t.Fatalf("state mode = %v, want 0600", info.Mode().Perm())
			}
		})
	}
}

func TestStateRoundTripAndTrack(t *testing.T) {
	dir := t.TempDir()
	t0 := time.Date(2026, 11, 2, 9, 0, 0, 0, time.UTC)

	st, err := LoadState(dir)
	if err != nil || len(st.FirstSeen) != 0 {
		t.Fatalf("missing file: %+v, %v", st, err)
	}
	st = st.Track([]string{"a", "b"}, t0)
	if err := st.Save(dir); err != nil {
		t.Fatal(err)
	}
	st, err = LoadState(dir)
	if err != nil {
		t.Fatal(err)
	}
	// a stays out of sync (keeps t0), b recovers (dropped), c is new.
	st = st.Track([]string{"a", "c"}, t0.Add(time.Hour))
	want := map[string]time.Time{"a": t0, "c": t0.Add(time.Hour)}
	if len(st.FirstSeen) != len(want) {
		t.Fatalf("FirstSeen = %v, want %v", st.FirstSeen, want)
	}
	for id, seen := range want {
		if !st.FirstSeen[id].Equal(seen) {
			t.Fatalf("FirstSeen[%s] = %v, want %v", id, st.FirstSeen[id], seen)
		}
	}
	entries, err := os.ReadDir(dir)
	if err != nil || len(entries) != 1 {
		t.Fatalf("state dir holds %v (%v), want only the state file", entries, err)
	}
}

func TestLoadStateCorruptIsEmpty(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, stateFileName), []byte("{not json"), 0o600); err != nil {
		t.Fatal(err)
	}
	st, err := LoadState(dir)
	if err != nil || st.FirstSeen == nil || len(st.FirstSeen) != 0 {
		t.Fatalf("corrupt file: %+v, %v", st, err)
	}
}

func TestSaveStateMissingDir(t *testing.T) {
	st := State{FirstSeen: map[string]time.Time{}}
	if err := st.Save(filepath.Join(t.TempDir(), "missing")); err == nil {
		t.Fatal("want error for a missing state directory")
	}
}

// recordingTempFile wraps the real temporary file and logs each operation
// so TestSaveSyncsBeforeRename can check their order.
type recordingTempFile struct {
	stateTempFile
	calls *[]string
}

func (f recordingTempFile) Write(p []byte) (int, error) {
	*f.calls = append(*f.calls, "write")
	return f.stateTempFile.Write(p)
}

func (f recordingTempFile) Sync() error {
	*f.calls = append(*f.calls, "sync")
	return f.stateTempFile.Sync()
}

func (f recordingTempFile) Close() error {
	*f.calls = append(*f.calls, "close")
	return f.stateTempFile.Close()
}

// TestSaveSyncsBeforeRename verifies the state reaches the disk before the
// rename publishes it: an unsynced file can be empty after an unclean stop,
// which reads as an empty state and resets freshness to a baseline OK.
func TestSaveSyncsBeforeRename(t *testing.T) {
	var calls []string
	origCreate, origRename := createStateTemp, renameState
	t.Cleanup(func() { createStateTemp, renameState = origCreate, origRename })
	createStateTemp = func(dir, pattern string) (stateTempFile, error) {
		f, err := origCreate(dir, pattern)
		if err != nil {
			return nil, err
		}
		return recordingTempFile{stateTempFile: f, calls: &calls}, nil
	}
	renameState = func(from, to string) error {
		calls = append(calls, "rename")
		return origRename(from, to)
	}

	if err := (State{FirstSeen: map[string]time.Time{}}).Save(t.TempDir()); err != nil {
		t.Fatal(err)
	}
	want := "write,sync,close,rename"
	if got := strings.Join(calls, ","); got != want {
		t.Fatalf("file operations = %s, want %s", got, want)
	}
}
