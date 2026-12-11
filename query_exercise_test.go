package main

import (
	"context"
	"testing"
)

func TestEqualPriceOrdersAreNotDistinctAmounts(t *testing.T) {
	home, store := fixture(t)
	db, err := openDB(home+"/sales.sqlite3", "rw")
	if err != nil {
		t.Fatal(err)
	}
	defer pool(db).Close()
	if err = db.Exec("INSERT INTO orders VALUES(?,?,?,?,?,?)", "alpha", "A5", "2026-11-01", "华东", "paid", 10000).Error; err != nil {
		t.Fatal(err)
	}
	var wrong int64
	if err = db.Raw("SELECT SUM(DISTINCT amount_cents) FROM orders WHERE tenant=? AND region=? AND business_date>=? AND business_date<? AND status IN ('paid','completed')", "alpha", "华东", "2026-11-01", "2026-11-02").Scan(&wrong).Error; err != nil {
		t.Fatal(err)
	}
	p := samplePlan(t)
	p.End = "2026-11-02"
	who := Principal{"east-operator", "alpha", []string{"华东"}}
	got, err := NewExecutor(store).Execute(context.Background(), p, who)
	if err != nil || len(got.Rows) != 1 {
		t.Fatal(got, err)
	}
	if wrong != 10000 || got.Rows[0].Value != 18500 {
		t.Fatalf("distinct=%d correct=%d", wrong, got.Rows[0].Value)
	}
}
