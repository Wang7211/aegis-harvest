package mpbft

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"sync"
)

// Journal persists promises before any votes may be emitted. It is deliberately
// independent of Fabric block persistence, so an adapter can reconcile both.
type Journal interface {
	Load() ([]byte, error)
	Save([]byte) error
}
type FileJournal struct {
	Path string
	mu   sync.Mutex
}
type journalRecord struct {
	Version int             `json:"version"`
	Data    json.RawMessage `json:"data"`
	Digest  string          `json:"digest"`
}

func (j *FileJournal) Load() ([]byte, error) {
	j.mu.Lock()
	defer j.mu.Unlock()
	raw, e := os.ReadFile(j.Path)
	if errors.Is(e, os.ErrNotExist) {
		return nil, nil
	}
	if e != nil {
		return nil, e
	}
	var r journalRecord
	if e = json.Unmarshal(raw, &r); e != nil {
		return nil, e
	}
	if r.Version != 1 || r.Digest != Digest(r.Data) {
		return nil, errors.New("journal checksum/version mismatch")
	}
	return r.Data, nil
}
func (j *FileJournal) Save(data []byte) error {
	if !json.Valid(data) {
		return errors.New("journal payload must be valid JSON")
	}
	var compact bytes.Buffer
	if err := json.Compact(&compact, data); err != nil {
		return err
	}
	data = compact.Bytes()
	j.mu.Lock()
	defer j.mu.Unlock()
	directory := filepath.Dir(j.Path)
	if e := os.MkdirAll(directory, 0700); e != nil {
		return e
	}
	raw, e := json.Marshal(journalRecord{1, data, Digest(data)})
	if e != nil {
		return e
	}
	f, e := os.CreateTemp(directory, ".mpbft-journal-*")
	if e != nil {
		return e
	}
	name := f.Name()
	defer os.Remove(name)
	if e = f.Chmod(0600); e == nil {
		_, e = f.Write(raw)
	}
	if e == nil {
		e = f.Sync()
	}
	closeErr := f.Close()
	if e != nil {
		return e
	}
	if closeErr != nil {
		return closeErr
	}
	if e = os.Rename(name, j.Path); e != nil {
		return fmt.Errorf("journal atomic replacement: %w", e)
	}
	// Directory fsync is required on Linux; on Windows opening/fsyncing a directory
	// is unsupported. Orderer deployment is Linux, while unit tests also run on Windows.
	if runtime.GOOS != "windows" {
		dir, err := os.Open(directory)
		if err != nil {
			return err
		}
		defer dir.Close()
		if err = dir.Sync(); err != nil {
			return err
		}
	}
	return nil
}
