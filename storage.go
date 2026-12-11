package main

import (
	"database/sql"
	"errors"
	"github.com/gofrs/flock"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
	_ "modernc.org/sqlite"
	"net/url"
	"os"
	"path/filepath"
	"strings"
)

const version = "knowdata-go-v1\n"

type Store struct {
	Sales, Audit *gorm.DB
	lock         *flock.Flock
}

func fileURI(path, mode string) string {
	absolute, _ := filepath.Abs(path)
	u := url.URL{Scheme: "file", Path: filepath.ToSlash(absolute)}
	if !strings.HasPrefix(u.Path, "/") {
		u.Path = "/" + u.Path
	}
	q := url.Values{"mode": {mode}, "_pragma": {"foreign_keys(1)", "busy_timeout(1000)"}}
	if mode == "ro" {
		q.Add("_pragma", "query_only(1)")
	} else {
		q.Add("_pragma", "synchronous(FULL)")
	}
	u.RawQuery = q.Encode()
	return u.String()
}
func openDB(path, mode string) (*gorm.DB, error) {
	db, err := gorm.Open(sqlite.Dialector{DriverName: "sqlite", DSN: fileURI(path, mode)}, &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
	if err != nil {
		return nil, err
	}
	pool, err := db.DB()
	if err != nil {
		return nil, err
	}
	pool.SetMaxOpenConns(2)
	pool.SetMaxIdleConns(2)
	return db, nil
}
func pool(db *gorm.DB) *sql.DB { p, _ := db.DB(); return p }
func regular(path string) error {
	s, err := os.Lstat(path)
	if err != nil {
		return err
	}
	if !s.Mode().IsRegular() {
		return errors.New("expected regular file")
	}
	return nil
}
func OpenStore(home string) (*Store, error) {
	if err := validateHome(home); err != nil {
		return nil, err
	}
	lock := flock.New(filepath.Join(home, ".access.lock"))
	ok, err := lock.TryRLock()
	if err != nil || !ok {
		return nil, errors.New("data directory is in offline maintenance")
	}
	s := &Store{lock: lock}
	s.Sales, err = openDB(filepath.Join(home, "sales.sqlite3"), "ro")
	if err == nil {
		s.Audit, err = openDB(filepath.Join(home, "audit.sqlite3"), "rw")
	}
	if err == nil {
		var n int
		err = s.Sales.Raw("SELECT COUNT(*) FROM orders").Scan(&n).Error
		if err == nil {
			err = s.Audit.Raw("SELECT COUNT(*) FROM events").Scan(&n).Error
		}
	}
	if err != nil {
		s.Close()
		return nil, errors.New("cannot open existing course databases")
	}
	return s, nil
}
func validateHome(home string) error {
	s, err := os.Lstat(home)
	if err != nil || !s.IsDir() || s.Mode()&os.ModeSymlink != 0 {
		return errors.New("expected course directory")
	}
	for _, name := range []string{"sales.sqlite3", "audit.sqlite3", "knowdata.version"} {
		if err := regular(filepath.Join(home, name)); err != nil {
			return err
		}
	}
	if _, err := os.Lstat(filepath.Join(home, ".access.lock")); !os.IsNotExist(err) {
		if err := regular(filepath.Join(home, ".access.lock")); err != nil {
			return err
		}
	}
	b, err := os.ReadFile(filepath.Join(home, "knowdata.version"))
	if err != nil || string(b) != version {
		return errors.New("course database version mismatch")
	}
	return nil
}
func (s *Store) Close() {
	if s.Sales != nil {
		pool(s.Sales).Close()
	}
	if s.Audit != nil {
		pool(s.Audit).Close()
	}
	if s.lock != nil {
		s.lock.Unlock()
		s.lock.Close()
	}
}

func Initialize(home string) (err error) {
	if err = os.Mkdir(home, 0700); err != nil {
		return errors.New("initialization requires a new directory")
	}
	// A failed initialization stays visible; it is never reused or overwritten.
	sales, err := openDB(filepath.Join(home, "sales.sqlite3"), "rwc")
	if err != nil {
		return err
	}
	defer pool(sales).Close()
	ddl := []string{
		`CREATE TABLE orders(tenant TEXT NOT NULL,id TEXT NOT NULL,business_date TEXT NOT NULL,region TEXT NOT NULL,status TEXT NOT NULL CHECK(status IN ('paid','completed','cancelled')),amount_cents INTEGER NOT NULL CHECK(typeof(amount_cents)='integer' AND amount_cents>=0),PRIMARY KEY(tenant,id))`,
		`CREATE TABLE refunds(tenant TEXT NOT NULL,id TEXT NOT NULL,order_id TEXT NOT NULL,status TEXT NOT NULL CHECK(status IN ('succeeded','pending')),amount_cents INTEGER NOT NULL CHECK(typeof(amount_cents)='integer' AND amount_cents>=0),PRIMARY KEY(tenant,id),FOREIGN KEY(tenant,order_id) REFERENCES orders(tenant,id))`,
		`CREATE INDEX orders_scope ON orders(tenant,region,business_date)`,
		`CREATE INDEX refunds_order ON refunds(tenant,order_id,status)`,
	}
	err = sales.Transaction(func(tx *gorm.DB) error {
		for _, q := range ddl {
			if err := tx.Exec(q).Error; err != nil {
				return err
			}
		}
		orders := [][]any{{"alpha", "A1", "2026-11-01", "华东", "paid", 10000}, {"alpha", "A2", "2026-11-02", "华东", "completed", 20000}, {"alpha", "A3", "2026-11-02", "华南", "paid", 30000}, {"alpha", "A4", "2026-11-03", "华东", "cancelled", 99999}, {"beta", "A1", "2026-11-01", "华东", "paid", 900000}}
		refunds := [][]any{{"alpha", "R1", "A1", "succeeded", 1000}, {"alpha", "R2", "A1", "succeeded", 500}, {"alpha", "R3", "A3", "succeeded", 2000}, {"alpha", "R4", "A2", "pending", 8000}, {"beta", "R1", "A1", "succeeded", 50000}}
		for _, row := range orders {
			if err := tx.Exec("INSERT INTO orders VALUES(?,?,?,?,?,?)", row...).Error; err != nil {
				return err
			}
		}
		for _, row := range refunds {
			if err := tx.Exec("INSERT INTO refunds VALUES(?,?,?,?,?)", row...).Error; err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return err
	}
	audit, err := openDB(filepath.Join(home, "audit.sqlite3"), "rwc")
	if err != nil {
		return err
	}
	defer pool(audit).Close()
	if err = audit.Exec(`CREATE TABLE events(request_id TEXT PRIMARY KEY,username TEXT NOT NULL,tenant TEXT NOT NULL,question_hash TEXT NOT NULL,outcome TEXT NOT NULL,plan_json TEXT NOT NULL,created_at TEXT NOT NULL)`).Error; err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(home, "knowdata.version"), []byte(version), 0600)
}
