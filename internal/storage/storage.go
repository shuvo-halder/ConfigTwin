// Package storage owns the small amount of state that must survive restarts.
package storage

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

const (
	dirMode  = 0o750
	fileMode = 0o440
	idFile   = "instance-id"
	idBytes  = 16
)

var instanceIDPattern = regexp.MustCompile(`^[0-9a-f]{32}$`)

// Store is a directory-backed persistent store. Phase 00 only persists an
// instance identifier so deployment smoke tests can prove volume durability.
type Store struct {
	dir string
}

// Open creates the data directory when needed and verifies it is writable.
func Open(dir string) (*Store, error) {
	if strings.TrimSpace(dir) == "" {
		return nil, fmt.Errorf("storage: data directory must not be empty")
	}

	abs, err := filepath.Abs(dir)
	if err != nil {
		return nil, fmt.Errorf("storage: resolve data directory %q: %w", dir, err)
	}
	if err := os.MkdirAll(abs, dirMode); err != nil {
		return nil, fmt.Errorf("storage: create data directory %q: %w", abs, err)
	}

	store := &Store{dir: abs}
	if err := store.Probe(); err != nil {
		return nil, fmt.Errorf("storage: data directory %q is not writable: %w", abs, err)
	}
	return store, nil
}

// Probe verifies that the backing directory can still be written. It is safe
// to call concurrently and removes its temporary file before returning.
func (s *Store) Probe() error {
	file, err := os.CreateTemp(s.dir, ".probe-*")
	if err != nil {
		return err
	}
	name := file.Name()
	defer os.Remove(name)

	if _, err := file.Write([]byte("ok")); err != nil {
		file.Close()
		return err
	}
	if err := file.Sync(); err != nil {
		file.Close()
		return err
	}
	return file.Close()
}

// InstanceID returns the persistent identifier for this data directory,
// creating it atomically on first use.
func (s *Store) InstanceID() (string, error) {
	if id, err := s.readInstanceID(); err == nil {
		return id, nil
	} else if !errors.Is(err, fs.ErrNotExist) {
		return "", err
	}
	return s.createInstanceID()
}

func (s *Store) readInstanceID() (string, error) {
	data, err := os.ReadFile(filepath.Join(s.dir, idFile))
	if err != nil {
		return "", err
	}

	id := strings.TrimSpace(string(data))
	if !instanceIDPattern.MatchString(id) {
		return "", fmt.Errorf("storage: %s contains an invalid instance id", idFile)
	}
	return id, nil
}

func (s *Store) createInstanceID() (string, error) {
	raw := make([]byte, idBytes)
	if _, err := rand.Read(raw); err != nil {
		return "", fmt.Errorf("storage: generate instance id: %w", err)
	}
	id := hex.EncodeToString(raw)

	path := filepath.Join(s.dir, idFile)
	for attempt := 0; attempt < 3; attempt++ {
		file, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, fileMode)
		if errors.Is(err, fs.ErrExist) {
			// Another process won the race; read its value.
			return s.readInstanceID()
		}
		if err != nil {
			return "", fmt.Errorf("storage: create instance id: %w", err)
		}

		if _, err := file.WriteString(id + "\n"); err != nil {
			file.Close()
			os.Remove(path)
			return "", fmt.Errorf("storage: write instance id: %w", err)
		}
		if err := file.Sync(); err != nil {
			file.Close()
			os.Remove(path)
			return "", fmt.Errorf("storage: sync instance id: %w", err)
		}
		if err := file.Close(); err != nil {
			os.Remove(path)
			return "", fmt.Errorf("storage: close instance id: %w", err)
		}
		return id, nil
	}

	return "", fmt.Errorf("storage: could not create %s after repeated attempts", idFile)
}
