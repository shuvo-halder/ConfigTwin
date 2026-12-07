package storage

import (
	"os"
	"path/filepath"
	"regexp"
	"sync"
	"testing"
)

func TestOpenCreatesWritableDirectory(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "nested", "data")

	store, err := Open(dir)
	if err != nil {
		t.Fatalf("Open() error = %v", err)
	}
	if store == nil {
		t.Fatal("Open() returned nil store")
	}
	if _, err := os.Stat(dir); err != nil {
		t.Fatalf("data directory was not created: %v", err)
	}
	if err := store.Probe(); err != nil {
		t.Fatalf("Probe() error = %v", err)
	}
}

func TestOpenRejectsEmptyDirectory(t *testing.T) {
	if _, err := Open("  "); err == nil {
		t.Fatal("Open() with empty directory returned no error")
	}
}

func TestOpenFailsWhenParentIsAFile(t *testing.T) {
	parent := filepath.Join(t.TempDir(), "file")
	if err := os.WriteFile(parent, []byte("not a directory"), 0o600); err != nil {
		t.Fatal(err)
	}

	if _, err := Open(filepath.Join(parent, "data")); err == nil {
		t.Fatal("Open() with file parent returned no error")
	}
}

func TestProbeFailsWhenDirectoryIsRemoved(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "data")
	store, err := Open(dir)
	if err != nil {
		t.Fatalf("Open() error = %v", err)
	}
	if err := os.RemoveAll(dir); err != nil {
		t.Fatal(err)
	}
	if err := store.Probe(); err == nil {
		t.Fatal("Probe() on removed directory returned no error")
	}
}

func TestInstanceIDIsStableAndValid(t *testing.T) {
	dir := t.TempDir()

	first, err := Open(dir)
	if err != nil {
		t.Fatalf("Open() error = %v", err)
	}
	id, err := first.InstanceID()
	if err != nil {
		t.Fatalf("InstanceID() error = %v", err)
	}
	if !regexp.MustCompile(`^[0-9a-f]{32}$`).MatchString(id) {
		t.Fatalf("InstanceID() = %q, want 32 lowercase hex characters", id)
	}

	second, err := Open(dir)
	if err != nil {
		t.Fatalf("second Open() error = %v", err)
	}
	again, err := second.InstanceID()
	if err != nil {
		t.Fatalf("second InstanceID() error = %v", err)
	}
	if again != id {
		t.Fatalf("InstanceID() changed across reopen: %q != %q", again, id)
	}
}

func TestInstanceIDConcurrentCreation(t *testing.T) {
	store, err := Open(t.TempDir())
	if err != nil {
		t.Fatalf("Open() error = %v", err)
	}

	const workers = 8
	ids := make([]string, workers)
	errs := make([]error, workers)
	var wg sync.WaitGroup
	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func(index int) {
			defer wg.Done()
			ids[index], errs[index] = store.InstanceID()
		}(i)
	}
	wg.Wait()

	for i, err := range errs {
		if err != nil {
			t.Fatalf("worker %d: InstanceID() error = %v", i, err)
		}
	}
	for i := 1; i < workers; i++ {
		if ids[i] != ids[0] {
			t.Fatalf("concurrent InstanceID() values differ: %q != %q", ids[i], ids[0])
		}
	}
}

func TestInstanceIDRejectsCorruptFile(t *testing.T) {
	dir := t.TempDir()
	store, err := Open(dir)
	if err != nil {
		t.Fatalf("Open() error = %v", err)
	}
	if err := os.WriteFile(filepath.Join(dir, idFile), []byte("not-an-id"), 0o600); err != nil {
		t.Fatal(err)
	}

	if _, err := store.InstanceID(); err == nil {
		t.Fatal("InstanceID() with corrupt file returned no error")
	}
}
