package logger

import (
	"bytes"
	"compress/gzip"
	"errors"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
	"time"
)

func testStore(t *testing.T, config FileConfig) (*FileStore, string) {
	t.Helper()
	dir := t.TempDir()
	config.Dir = dir
	store, err := NewFileStore(config)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store.Close() })
	return store, dir
}

func fileNames(t *testing.T, dir string) []string {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	names := make([]string, 0, len(entries))
	for _, entry := range entries {
		if !entry.IsDir() {
			names = append(names, entry.Name())
		}
	}
	sort.Strings(names)
	return names
}

func writeNamedFile(t *testing.T, dir, name string, content []byte) string {
	t.Helper()
	path := filepath.Join(dir, name)
	if err := os.WriteFile(path, content, 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestNewFileStoreDoesNotCreateLogFile(t *testing.T) {
	store, dir := testStore(t, FileConfig{})
	if names := fileNames(t, dir); len(names) != 0 {
		t.Fatalf("NewFileStore created files: %v", names)
	}
	if got := store.CurrentPath(); got != "" {
		t.Fatalf("CurrentPath before first write = %q", got)
	}
}

func TestWriteSeparatesFallbackFile(t *testing.T) {
	store, dir := testStore(t, FileConfig{})
	if err := store.Write([]byte("main\n"), false); err != nil {
		t.Fatal(err)
	}
	mainPath := store.CurrentPath()
	if mainPath == "" || !strings.HasPrefix(filepath.Base(mainPath), "newapi-") {
		t.Fatalf("unexpected current path: %q", mainPath)
	}
	if err := store.Write([]byte("fallback\n"), true); err != nil {
		t.Fatal(err)
	}
	if got := store.CurrentPath(); got != mainPath {
		t.Fatalf("fallback write changed current path from %q to %q", mainPath, got)
	}

	names := fileNames(t, dir)
	if len(names) != 2 {
		t.Fatalf("files after main and fallback writes = %v", names)
	}
	for _, name := range names {
		content, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil {
			t.Fatal(err)
		}
		if strings.HasPrefix(name, "newapi-fallback-") && string(content) != "fallback\n" {
			t.Fatalf("fallback content = %q", content)
		}
		if strings.HasPrefix(name, "newapi-") && !strings.HasPrefix(name, "newapi-fallback-") && string(content) != "main\n" {
			t.Fatalf("main content = %q", content)
		}
	}
}

func TestWriteRotatesAtSize(t *testing.T) {
	store, dir := testStore(t, FileConfig{MaxSizeMB: 1})
	first := bytes.Repeat([]byte("a"), 1<<20)
	if err := store.Write(first, false); err != nil {
		t.Fatal(err)
	}
	if err := store.Write([]byte("second\n"), false); err != nil {
		t.Fatal(err)
	}
	if got := len(fileNames(t, dir)); got != 2 {
		t.Fatalf("file count after size rotation = %d", got)
	}
	foundFirst, foundSecond := false, false
	for _, name := range fileNames(t, dir) {
		content, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil {
			t.Fatal(err)
		}
		foundFirst = foundFirst || bytes.Equal(content, first)
		foundSecond = foundSecond || string(content) == "second\n"
	}
	if !foundFirst || !foundSecond {
		t.Fatalf("size rotation contents: first=%v second=%v", foundFirst, foundSecond)
	}
}

func TestWriteRotatesAcrossDays(t *testing.T) {
	store, dir := testStore(t, FileConfig{})
	yesterday := time.Now().AddDate(0, 0, -1).Truncate(time.Second)
	store.mu.Lock()
	err := store.rotate(&store.main, "newapi-", yesterday)
	store.mu.Unlock()
	if err != nil {
		t.Fatal(err)
	}
	if err := store.Write([]byte("today\n"), false); err != nil {
		t.Fatal(err)
	}
	if got := len(fileNames(t, dir)); got != 2 {
		t.Fatalf("file count after day rotation = %d", got)
	}
	if current, err := os.ReadFile(store.CurrentPath()); err != nil || string(current) != "today\n" {
		t.Fatalf("current file content = %q, err=%v", current, err)
	}
}

func TestRotationUsesSequenceWithoutOverwriting(t *testing.T) {
	store, dir := testStore(t, FileConfig{})
	stamp := time.Now().Truncate(time.Second)
	store.mu.Lock()
	err := store.rotate(&store.main, "newapi-", stamp)
	if err == nil {
		err = store.rotate(&store.main, "newapi-", stamp)
	}
	store.mu.Unlock()
	if err != nil {
		t.Fatal(err)
	}
	names := fileNames(t, dir)
	if len(names) != 2 || !strings.Contains(names[0], ".log") || !strings.Contains(names[1], ".log") {
		t.Fatalf("same-second rotation files = %v", names)
	}
	if !strings.Contains(strings.Join(names, "\n"), "-1.log") {
		t.Fatalf("same-second rotation did not create sequence file: %v", names)
	}
}

func TestCompressedRotationKeepsOnlyArchiveAndActiveFile(t *testing.T) {
	store, dir := testStore(t, FileConfig{Compress: true})
	if err := store.Write([]byte("first\n"), false); err != nil {
		t.Fatal(err)
	}
	store.mu.Lock()
	stamp := store.main.created
	err := store.rotate(&store.main, "newapi-", stamp)
	store.mu.Unlock()
	if err != nil {
		t.Fatal(err)
	}
	if err := store.Write([]byte("second\n"), false); err != nil {
		t.Fatal(err)
	}
	if err := store.Close(); err != nil {
		t.Fatal(err)
	}

	names := fileNames(t, dir)
	if len(names) != 2 {
		t.Fatalf("compressed rotation files = %v", names)
	}
	var archive, active string
	for _, name := range names {
		if strings.HasSuffix(name, ".gz") {
			archive = name
		} else {
			active = name
		}
	}
	if archive == "" || active == "" {
		t.Fatalf("expected one archive and one active file: %v", names)
	}
	file, err := os.Open(filepath.Join(dir, archive))
	if err != nil {
		t.Fatal(err)
	}
	reader, err := gzip.NewReader(file)
	if err != nil {
		file.Close()
		t.Fatal(err)
	}
	content, readErr := io.ReadAll(reader)
	closeErr := errors.Join(reader.Close(), file.Close())
	if readErr != nil || closeErr != nil || string(content) != "first\n" {
		t.Fatalf("archive content = %q, read=%v close=%v", content, readErr, closeErr)
	}
	if current, err := os.ReadFile(filepath.Join(dir, active)); err != nil || string(current) != "second\n" {
		t.Fatalf("active content = %q, err=%v", current, err)
	}
}

func TestListSortsByFilenameTimestampAndSequence(t *testing.T) {
	store, dir := testStore(t, FileConfig{})
	names := []string{
		"newapi-20250101120000.log",
		"newapi-20250101120000-2.log",
		"newapi-20250101120000-10.log",
		"newapi-20250101115959.log",
		"oneapi-20250101.log",
		"oneapi-20250101130000.log",
		"unrelated.log",
	}
	for _, name := range names {
		writeNamedFile(t, dir, name, []byte(name))
	}
	if err := os.Symlink(filepath.Join(dir, "unrelated.log"), filepath.Join(dir, "newapi-20260101120000.log")); err != nil {
		t.Fatal(err)
	}
	for i, name := range names {
		path := filepath.Join(dir, name)
		if err := os.Chtimes(path, time.Now().Add(time.Duration(i-10)*time.Hour), time.Now().Add(time.Duration(i-10)*time.Hour)); err != nil {
			t.Fatal(err)
		}
	}

	files, err := store.List()
	if err != nil {
		t.Fatal(err)
	}
	want := []struct {
		name   string
		legacy bool
	}{
		{"oneapi-20250101130000.log", true},
		{"newapi-20250101120000-10.log", false},
		{"newapi-20250101120000-2.log", false},
		{"newapi-20250101120000.log", false},
		{"newapi-20250101115959.log", false},
		{"oneapi-20250101.log", true},
	}
	if len(files) != len(want) {
		t.Fatalf("listed files = %+v", files)
	}
	for i, expected := range want {
		if files[i].Name != expected.name || files[i].Legacy != expected.legacy {
			t.Fatalf("files[%d] = %+v, want %+v", i, files[i], expected)
		}
	}
}

func TestCleanupByCountIgnoresLegacyFiles(t *testing.T) {
	store, dir := testStore(t, FileConfig{})
	contents := map[string]string{
		"newapi-20250101000000.log": "a",
		"newapi-20250102000000.log": "bb",
		"newapi-20250103000000.log": "ccc",
		"newapi-20250104000000.log": "dddd",
		"oneapi-20240101.log":       "legacy",
	}
	var expectedFreed int64
	for name, content := range contents {
		writeNamedFile(t, dir, name, []byte(content))
	}
	for _, name := range []string{"newapi-20250101000000.log", "newapi-20250102000000.log"} {
		expectedFreed += int64(len(contents[name]))
	}
	deleted, freed, failed, err := store.Cleanup("by_count", 2)
	if err != nil || deleted != 2 || freed != expectedFreed || len(failed) != 0 {
		t.Fatalf("cleanup result = deleted %d, freed %d, failed %v, err %v", deleted, freed, failed, err)
	}
	if _, err := os.Stat(filepath.Join(dir, "oneapi-20240101.log")); err != nil {
		t.Fatalf("legacy file was removed: %v", err)
	}
	files, err := store.List()
	if err != nil {
		t.Fatal(err)
	}
	if len(files) != 3 || files[0].Legacy || files[1].Legacy || !files[2].Legacy {
		t.Fatalf("remaining files = %+v", files)
	}
}

func TestCleanupByDaysUsesModTimeAndProtectsActiveFile(t *testing.T) {
	store, dir := testStore(t, FileConfig{})
	oldPath := writeNamedFile(t, dir, "newapi-20250101000000.log", []byte("old"))
	legacyPath := writeNamedFile(t, dir, "oneapi-20250101.log", []byte("legacy"))
	old := time.Now().AddDate(0, 0, -3)
	if err := os.Chtimes(oldPath, old, old); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(legacyPath, old, old); err != nil {
		t.Fatal(err)
	}
	if err := store.Write([]byte("active\n"), false); err != nil {
		t.Fatal(err)
	}
	activePath := store.CurrentPath()
	if err := os.Chtimes(activePath, old, old); err != nil {
		t.Fatal(err)
	}

	deleted, _, failed, err := store.Cleanup("by_days", 1)
	if err != nil || deleted != 1 || len(failed) != 0 {
		t.Fatalf("cleanup result = deleted %d, failed %v, err %v", deleted, failed, err)
	}
	if _, err := os.Stat(activePath); err != nil {
		t.Fatalf("active file was removed: %v", err)
	}
	if _, err := os.Stat(legacyPath); err != nil {
		t.Fatalf("legacy file was removed: %v", err)
	}
}

func TestCleanupSkipsFileBeingArchived(t *testing.T) {
	store, dir := testStore(t, FileConfig{})
	busyPath := writeNamedFile(t, dir, "newapi-20250101000000.log", []byte("busy"))
	writeNamedFile(t, dir, "newapi-20250102000000.log", []byte("keep"))
	logFileOps.Lock()
	logFileOps.busy[busyPath] = true
	logFileOps.Unlock()
	t.Cleanup(func() {
		logFileOps.Lock()
		delete(logFileOps.busy, busyPath)
		logFileOps.Unlock()
	})

	deleted, _, failed, err := store.Cleanup("by_count", 1)
	if err != nil || deleted != 0 || len(failed) != 0 {
		t.Fatalf("cleanup busy result = deleted %d, failed %v, err %v", deleted, failed, err)
	}
	if _, err := os.Stat(busyPath); err != nil {
		t.Fatalf("busy file was removed: %v", err)
	}
}
