package main

import (
	"context"
	"path/filepath"
	"testing"
	"time"
)

func TestIdentityAndTwoConcurrentQuerySlots(t *testing.T) {
	_, s := fixture(t)
	e := NewExecutor(s)
	p, _ := Authenticate("training-east-token")
	if p.Tenant != "alpha" {
		t.Fatal(p)
	}
	if _, err := Authenticate("training-east-token,bad"); errorCode(err) != "unauthorized" {
		t.Fatal(err)
	}
	e.slots <- struct{}{}
	e.slots <- struct{}{}
	defer func() { <-e.slots; <-e.slots }()
	if _, err := e.Execute(context.Background(), samplePlan(t), p); errorCode(err) != "query_busy" {
		t.Fatal(err)
	}
}
func TestContextCancelsActualSQLiteWork(t *testing.T) {
	_, s := fixture(t)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Millisecond)
	defer cancel()
	start := time.Now()
	var n int64
	err := pool(s.Sales).QueryRowContext(ctx, `WITH RECURSIVE n(x) AS (VALUES(1) UNION ALL SELECT x+1 FROM n WHERE x<1000000000) SELECT SUM(x) FROM n`).Scan(&n)
	if err == nil || ctx.Err() == nil || time.Since(start) > 3*time.Second {
		t.Fatal(n, err, ctx.Err(), time.Since(start))
	}
	p, _ := Authenticate("training-east-token")
	e := NewExecutor(s)
	c, cancelNow := context.WithCancel(context.Background())
	cancelNow()
	if _, err = e.Execute(c, samplePlan(t), p); errorCode(err) != "query_timeout" {
		t.Fatal(err)
	}
}
func TestMoneyOverflowFailsInsteadOfReturningWrappedValue(t *testing.T) {
	home, s := fixture(t)
	db, err := openDB(filepath.Join(home, "sales.sqlite3"), "rw")
	if err != nil {
		t.Fatal(err)
	}
	defer pool(db).Close()
	for _, id := range []string{"overflow1", "overflow2"} {
		if err := db.Exec("INSERT INTO orders VALUES(?,?,?,?,?,?)", "alpha", id, "2026-11-01", "华东", "paid", int64(9223372036854775807)).Error; err != nil {
			t.Fatal(err)
		}
	}
	p, _ := Authenticate("training-east-token")
	_, err = NewExecutor(s).Execute(context.Background(), samplePlan(t), p)
	if errorCode(err) != "query_failed" {
		t.Fatal(err)
	}
}

func TestTwoActualWaitingQueriesRejectThirdAndReleaseSlots(t *testing.T) {
	_, s := fixture(t)
	first, err := pool(s.Sales).Conn(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	defer first.Close()
	second, err := pool(s.Sales).Conn(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	defer second.Close()
	e := NewExecutor(s)
	who, _ := Authenticate("training-east-token")
	p := samplePlan(t)
	finished := make(chan error, 2)
	for i := 0; i < 2; i++ {
		go func() { _, err := e.Execute(context.Background(), p, who); finished <- err }()
	}
	deadline := time.Now().Add(time.Second)
	for len(e.slots) != 2 && time.Now().Before(deadline) {
		time.Sleep(time.Millisecond)
	}
	if len(e.slots) != 2 {
		t.Fatal("queries did not acquire both slots")
	}
	if _, err = e.Execute(context.Background(), p, who); errorCode(err) != "query_busy" {
		t.Fatal(err)
	}
	first.Close()
	second.Close()
	for i := 0; i < 2; i++ {
		select {
		case err = <-finished:
			if err != nil {
				t.Fatal(err)
			}
		case <-time.After(3 * time.Second):
			t.Fatal("query did not finish")
		}
	}
	if len(e.slots) != 0 {
		t.Fatal("slots leaked")
	}
}
