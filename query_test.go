package main

import (
	"context"
	"testing"
)

func TestRefundGrainAndTenantCollision(t *testing.T) {
	_, s := fixture(t)
	e := NewExecutor(s)
	p := samplePlan(t)
	checks := []struct {
		who   Principal
		value int64
	}{{Principal{"east", "alpha", []string{"华东"}}, 28500}, {Principal{"all", "alpha", []string{"华东", "华南"}}, 56500}, {Principal{"beta", "beta", []string{"华东"}}, 850000}}
	for _, c := range checks {
		r, err := e.Execute(context.Background(), p, c.who)
		if err != nil || len(r.Rows) != 1 || r.Rows[0].Value != c.value {
			t.Fatal(r, err)
		}
	}
	var wrong int64
	if err := s.Sales.Raw(`SELECT SUM(o.amount_cents-r.amount_cents) FROM orders o JOIN refunds r ON r.tenant=o.tenant AND r.order_id=o.id WHERE o.tenant='alpha' AND o.id='A1' AND r.status='succeeded'`).Scan(&wrong).Error; err != nil || wrong != 18500 {
		t.Fatal(wrong, err)
	}
	p.End = "2026-11-02"
	r, err := e.Execute(context.Background(), p, checks[0].who)
	if err != nil || r.Rows[0].Value != 8500 {
		t.Fatal(r, err)
	}
}
func TestQueryEmptyGroupingTruncationAndAuthorization(t *testing.T) {
	_, s := fixture(t)
	e := NewExecutor(s)
	p := samplePlan(t)
	who := Principal{"all", "alpha", []string{"华东", "华南"}}
	p.GroupBy = "region"
	p.Limit = 1
	r, err := e.Execute(context.Background(), p, who)
	if err != nil || !r.Truncated || len(r.Rows) != 1 || r.Rows[0].Dimension != "华东" {
		t.Fatal(r, err)
	}
	south := "华南"
	p.Region = &south
	if _, err = e.Execute(context.Background(), p, Principal{"east", "alpha", []string{"华东"}}); errorCode(err) != "forbidden" {
		t.Fatal(err)
	}
	p.Region = nil
	p.Start = "2026-10-01"
	p.End = "2026-10-02"
	r, err = e.Execute(context.Background(), p, who)
	if err != nil || r.Rows == nil || len(r.Rows) != 0 {
		t.Fatal(r, err)
	}
	p.GroupBy = "none"
	r, err = e.Execute(context.Background(), p, who)
	if err != nil || len(r.Rows) != 1 || r.Rows[0].Value != 0 {
		t.Fatal(r, err)
	}
}
