package main

import (
	"context"
	"os"
	"path/filepath"
	"testing"
)

func TestSnapshotRequiresStopThenRestoresOldAndNewEvents(t *testing.T) {
	home, s := fixture(t)
	service := NewService(s, Baseline{})
	east, _ := Authenticate("training-east-token")
	r, err := service.Ask(context.Background(), east, "2026-11-01到2026-11-04净销售额")
	if err != nil {
		t.Fatal(err)
	}
	backup := filepath.Join(t.TempDir(), "snapshot")
	if Snapshot(home, backup) == nil {
		t.Fatal("running store allowed snapshot")
	}
	s.Close()
	before, _ := digestFile(filepath.Join(home, "audit.sqlite3"))
	if err = Snapshot(home, backup); err != nil {
		t.Fatal(err)
	}
	restored := filepath.Join(t.TempDir(), "restored")
	if err = Restore(backup, restored); err != nil {
		t.Fatal(err)
	}
	copy, err := OpenStore(restored)
	if err != nil {
		t.Fatal(err)
	}
	defer copy.Close()
	other := NewService(copy, Baseline{})
	if _, err = other.Event(context.Background(), east, r.RequestID); err != nil {
		t.Fatal(err)
	}
	if _, err = other.Ask(context.Background(), east, "2026-11-01到2026-11-04净销售额"); err != nil {
		t.Fatal(err)
	}
	after, _ := digestFile(filepath.Join(home, "audit.sqlite3"))
	if before != after {
		t.Fatal("original changed")
	}
	if Restore(backup, restored) == nil {
		t.Fatal("restore overwrote existing target")
	}
}
func TestSnapshotTamperRejectedBeforeTargetExists(t *testing.T) {
	home, s := fixture(t)
	s.Close()
	backup := filepath.Join(t.TempDir(), "snapshot")
	if err := Snapshot(home, backup); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(backup, "sales.sqlite3"), []byte("tampered"), 0600); err != nil {
		t.Fatal(err)
	}
	target := filepath.Join(t.TempDir(), "target")
	if Restore(backup, target) == nil {
		t.Fatal("tamper accepted")
	}
	if _, err := os.Stat(target); !os.IsNotExist(err) {
		t.Fatal("target created on invalid backup")
	}
}
