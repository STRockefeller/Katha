// Package storage persists versioned game checkpoints as local JSON files.
package storage

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"katha/internal/session"
)

const MaxSaveBytes = 32 << 20

var ErrConflict = errors.New("save already exists or was changed by another session")
var ErrLocked = errors.New("another save operation holds the lock")

type File struct{ Path string }

func (f File) Load() (session.Checkpoint, error) {
	var cp session.Checkpoint
	in, err := os.Open(f.Path)
	if err != nil {
		return cp, err
	}
	defer in.Close()
	data, err := io.ReadAll(io.LimitReader(in, MaxSaveBytes+1))
	if err != nil {
		return cp, err
	}
	if len(data) > MaxSaveBytes {
		return cp, fmt.Errorf("save exceeds %d bytes", MaxSaveBytes)
	}
	d := json.NewDecoder(bytes.NewReader(data))
	d.DisallowUnknownFields()
	if err = d.Decode(&cp); err != nil {
		return cp, fmt.Errorf("decode save: %w", err)
	}
	var extra any
	if err = d.Decode(&extra); err != io.EOF {
		return cp, fmt.Errorf("save must contain exactly one JSON document")
	}
	return cp, nil
}

func (f File) Save(cp session.Checkpoint) error {
	data, err := json.MarshalIndent(cp, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')
	if len(data) > MaxSaveBytes {
		return fmt.Errorf("save exceeds %d bytes", MaxSaveBytes)
	}
	return withLock(f.Path, func() error {
		previous, err := f.Load()
		if err == nil {
			// A retry after an uncertain result is idempotent, including after
			// replacement succeeded but the caller did not observe completion.
			old, _ := json.Marshal(previous)
			next, _ := json.Marshal(cp)
			if bytes.Equal(old, next) {
				return nil
			}
			if previous.GameID != cp.GameID || previous.State.Revision+1 != cp.State.Revision {
				return ErrConflict
			}
		} else if !errors.Is(err, os.ErrNotExist) {
			return err
		} else if cp.State.Revision != 0 {
			return fmt.Errorf("cannot replace a missing save with a noninitial checkpoint")
		}
		return replaceFile(f.Path, data)
	})
}

func withLock(path string, write func() error) error {
	if path == "" {
		return fmt.Errorf("output path is required")
	}
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		return err
	}
	lock, err := os.OpenFile(path+".lock", os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if errors.Is(err, os.ErrExist) {
		return fmt.Errorf("%w: %s.lock", ErrLocked, path)
	}
	if err != nil {
		return err
	}
	defer os.Remove(path + ".lock")
	_, writeErr := fmt.Fprintf(lock, "pid=%d\n", os.Getpid())
	closeErr := lock.Close()
	if writeErr != nil {
		return writeErr
	}
	if closeErr != nil {
		return closeErr
	}
	return write()
}

// replaceFile syncs the candidate before replacing the destination. The temp
// lives in the same directory. No fallback deletes/truncates the old save.
func replaceFile(path string, data []byte) error {
	tmp, err := os.CreateTemp(filepath.Dir(path), ".katha-*.tmp")
	if err != nil {
		return err
	}
	name := tmp.Name()
	defer os.Remove(name)
	if _, err = tmp.Write(data); err != nil {
		tmp.Close()
		return err
	}
	if err = tmp.Sync(); err != nil {
		tmp.Close()
		return err
	}
	if err = tmp.Close(); err != nil {
		return err
	}
	return os.Rename(name, path)
}

// Export does not overwrite unrelated content; repeating the same export is OK.
func Export(path, story string) error {
	return withLock(path, func() error {
		old, err := os.ReadFile(path)
		if err == nil {
			if string(old) == story {
				return nil
			}
			return ErrConflict
		}
		if !errors.Is(err, os.ErrNotExist) {
			return err
		}
		return replaceFile(path, []byte(story))
	})
}
