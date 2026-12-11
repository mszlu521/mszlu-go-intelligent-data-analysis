package main

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"github.com/gofrs/flock"
	"io"
	"os"
	"path/filepath"
)

var databaseFiles = []string{"sales.sqlite3", "audit.sqlite3", "knowdata.version"}

type SnapshotManifest struct {
	Version int               `json:"version"`
	Files   map[string]string `json:"files"`
}

func init() {
	snapshotCommand = func(home, backup string, restore bool) error {
		if restore {
			return Restore(backup, home)
		}
		return Snapshot(home, backup)
	}
}
func digestFile(path string) (string, error) {
	if err := regular(path); err != nil {
		return "", err
	}
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := sha256.New()
	n, err := io.Copy(h, io.LimitReader(f, 128*1024*1024+1))
	if err != nil || n > 128*1024*1024 {
		return "", errors.New("file exceeds snapshot limit")
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}
func copyFile(source, target string) error {
	if err := regular(source); err != nil {
		return err
	}
	from, err := os.Open(source)
	if err != nil {
		return err
	}
	defer from.Close()
	to, err := os.OpenFile(target, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return err
	}
	n, err := io.Copy(to, io.LimitReader(from, 128*1024*1024+1))
	if err == nil && n > 128*1024*1024 {
		err = errors.New("file exceeds snapshot limit")
	}
	if err == nil {
		err = to.Sync()
	}
	closed := to.Close()
	if err == nil {
		err = closed
	}
	return err
}
func Snapshot(home, target string) (err error) {
	if err = validateHome(home); err != nil {
		return err
	}
	lock := flock.New(filepath.Join(home, ".access.lock"))
	ok, err := lock.TryLock()
	if err != nil || !ok {
		return errors.New("stop every course process before snapshot")
	}
	defer lock.Close()
	defer lock.Unlock()
	// The lock coordinates course tools; external SQLite clients must also be stopped.
	for _, name := range []string{"sales.sqlite3-wal", "audit.sqlite3-wal", "sales.sqlite3-journal", "audit.sqlite3-journal"} {
		if _, e := os.Lstat(filepath.Join(home, name)); !os.IsNotExist(e) {
			return errors.New("database sidecar present: stop clients and recover before snapshot")
		}
	}
	if err = os.Mkdir(target, 0700); err != nil {
		return errors.New("snapshot target must not exist")
	}
	complete := false
	defer func() {
		if !complete {
			for _, name := range append(append([]string{}, databaseFiles...), "SHA256SUMS.json") {
				os.Remove(filepath.Join(target, name))
			}
			os.Remove(target)
		}
	}()
	m := SnapshotManifest{Version: 1, Files: map[string]string{}}
	for _, name := range databaseFiles {
		source := filepath.Join(home, name)
		sum, e := digestFile(source)
		if e != nil {
			return e
		}
		if err = copyFile(source, filepath.Join(target, name)); err != nil {
			return err
		}
		copied, e := digestFile(filepath.Join(target, name))
		if e != nil || copied != sum {
			return errors.New("snapshot digest mismatch")
		}
		m.Files[name] = sum
	}
	raw, _ := json.MarshalIndent(m, "", "  ")
	if err = os.WriteFile(filepath.Join(target, "SHA256SUMS.json"), raw, 0600); err != nil {
		return err
	}
	complete = true
	return nil
}
func Restore(source, target string) (err error) {
	s, err := os.Lstat(source)
	if err != nil || !s.IsDir() || s.Mode()&os.ModeSymlink != 0 {
		return errors.New("snapshot directory required")
	}
	raw, err := readSnapshotManifest(filepath.Join(source, "SHA256SUMS.json"))
	if err != nil {
		return err
	}
	var m SnapshotManifest
	if decodeSnapshotManifest(raw, &m) != nil || m.Version != 1 || len(m.Files) != 3 {
		return errors.New("invalid snapshot manifest")
	}
	for _, name := range databaseFiles {
		expected, ok := m.Files[name]
		if !ok || len(expected) != 64 {
			return errors.New("invalid snapshot files")
		}
		sum, e := digestFile(filepath.Join(source, name))
		if e != nil || sum != expected {
			return errors.New("snapshot has changed")
		}
	}
	mark, err := os.ReadFile(filepath.Join(source, "knowdata.version"))
	if err != nil || string(mark) != version {
		return errors.New("snapshot version mismatch")
	}
	if err = os.Mkdir(target, 0700); err != nil {
		return errors.New("restore target must not exist")
	}
	complete := false
	defer func() {
		if !complete {
			for _, name := range databaseFiles {
				os.Remove(filepath.Join(target, name))
			}
			os.Remove(target)
		}
	}()
	for _, name := range databaseFiles {
		if err = copyFile(filepath.Join(source, name), filepath.Join(target, name)); err != nil {
			return err
		}
		sum, e := digestFile(filepath.Join(target, name))
		if e != nil || sum != m.Files[name] {
			return errors.New("restore digest mismatch")
		}
	}
	complete = true
	return nil
}

// Manifest parsing has its own byte limit and exact top-level fields.
func readSnapshotManifest(path string) ([]byte, error) {
	if err := regular(path); err != nil {
		return nil, err
	}
	f, e := os.Open(path)
	if e != nil {
		return nil, e
	}
	defer f.Close()
	b, e := io.ReadAll(io.LimitReader(f, 8193))
	if e != nil || len(b) > 8192 {
		return nil, errors.New("invalid manifest size")
	}
	return b, nil
}
func decodeSnapshotManifest(raw []byte, m *SnapshotManifest) error {
	if rejectDuplicateJSONKeys(raw) != nil {
		return errors.New("invalid manifest JSON")
	}
	var object map[string]json.RawMessage
	if json.Unmarshal(raw, &object) != nil || len(object) != 2 || object["version"] == nil || object["files"] == nil {
		return errors.New("invalid manifest fields")
	}
	return json.Unmarshal(raw, m)
}
