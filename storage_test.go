package main

import (
	"crypto/sha256"
	"os"
	"path/filepath"
	"testing"
)

func fixture(t *testing.T) (string, *Store) {
	t.Helper()
	home := filepath.Join(t.TempDir(), "data")
	if err := Initialize(home); err != nil {
		t.Fatal(err)
	}
	s, err := OpenStore(home)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(s.Close)
	return home, s
}
func TestDataModelAndCompositeForeignKey(t *testing.T) {
	home, s := fixture(t)
	var n int
	if err := s.Sales.Raw("SELECT COUNT(*) FROM orders").Scan(&n).Error; err != nil || n != 5 {
		t.Fatal(n, err)
	}
	if err := s.Sales.Exec("INSERT INTO orders VALUES('x','x','2026-11-01','华东','paid',1)").Error; err == nil {
		t.Fatal("business database was writable")
	}
	writable, err := openDB(filepath.Join(home, "sales.sqlite3"), "rw")
	if err != nil {
		t.Fatal(err)
	}
	defer pool(writable).Close()
	tx := writable.Begin()
	if tx.Error != nil {
		t.Fatal(tx.Error)
	}
	if err := tx.Exec("INSERT INTO refunds VALUES('beta','bad','A2','succeeded',1)").Error; err == nil {
		tx.Rollback()
		t.Fatal("cross-tenant foreign key accepted")
	}
	tx.Rollback()
	if err := writable.Raw("SELECT COUNT(*) FROM refunds").Scan(&n).Error; err != nil || n != 5 {
		t.Fatal(n, err)
	}
}
func TestInitializationNeverOverwritesExistingData(t *testing.T) {
	home, _ := fixture(t)
	before, _ := os.ReadFile(filepath.Join(home, "sales.sqlite3"))
	if Initialize(home) == nil {
		t.Fatal("overwrite accepted")
	}
	after, _ := os.ReadFile(filepath.Join(home, "sales.sqlite3"))
	if sha256.Sum256(before) != sha256.Sum256(after) {
		t.Fatal("source changed")
	}
	if _, err := OpenStore(filepath.Join(t.TempDir(), "missing")); err == nil {
		t.Fatal("missing store auto-created")
	}
}
