package main

import (
	"context"
	"errors"
	"strings"
	"time"
)

type Row struct {
	Dimension string `json:"dimension"`
	Value     int64  `json:"value"`
}
type Result struct {
	Status     string `json:"status"`
	RequestID  string `json:"request_id,omitempty"`
	Plan       *Plan  `json:"plan,omitempty"`
	Rows       []Row  `json:"rows,omitempty"`
	Unit       string `json:"unit,omitempty"`
	Definition string `json:"definition,omitempty"`
	Truncated  bool   `json:"truncated"`
	Code       string `json:"code,omitempty"`
	Message    string `json:"message,omitempty"`
}
type Executor struct {
	Store   *Store
	slots   chan struct{}
	Timeout time.Duration
}

func NewExecutor(s *Store) *Executor {
	return &Executor{Store: s, slots: make(chan struct{}, 2), Timeout: 2 * time.Second}
}
func (e *Executor) Execute(ctx context.Context, p Plan, principal Principal) (Result, error) {
	if err := Validate(p); err != nil {
		return Result{}, err
	}
	regions, err := principal.regions(p.Region)
	if err != nil {
		return Result{}, err
	}
	select {
	case e.slots <- struct{}{}:
		defer func() { <-e.slots }()
	default:
		return Result{}, problem("query_busy", "当前查询并发已满，请稍后重试")
	}
	ctx, cancel := context.WithTimeout(ctx, e.Timeout)
	defer cancel()
	dimension := map[string]string{"none": "'总计'", "day": "o.business_date", "region": "o.region"}[p.GroupBy]
	value := map[string]string{"net_sales": "COALESCE(SUM(o.amount_cents-COALESCE(r.refunded,0)),0)", "gross_sales": "COALESCE(SUM(o.amount_cents),0)", "order_count": "COUNT(*)"}[p.Metric]
	grouping := ""
	if p.GroupBy != "none" {
		grouping = " GROUP BY " + dimension
	}
	marks := strings.TrimSuffix(strings.Repeat("?,", len(regions)), ",")
	query := `WITH refunded AS (SELECT tenant,order_id,SUM(amount_cents) AS refunded FROM refunds WHERE tenant=? AND status='succeeded' GROUP BY tenant,order_id)
SELECT ` + dimension + `,` + value + ` FROM orders o LEFT JOIN refunded r ON r.tenant=o.tenant AND r.order_id=o.id
WHERE o.tenant=? AND o.region IN (` + marks + `) AND o.business_date>=? AND o.business_date<? AND o.status IN ('paid','completed')` + grouping + ` ORDER BY 1 LIMIT ?`
	args := []any{principal.Tenant, principal.Tenant}
	for _, r := range regions {
		args = append(args, r)
	}
	args = append(args, p.Start, p.End, p.Limit+1)
	rows, err := pool(e.Store.Sales).QueryContext(ctx, query, args...)
	if err != nil {
		return Result{}, queryFailure(ctx, err)
	}
	defer rows.Close()
	output := []Row{}
	for rows.Next() {
		var r Row
		if err := rows.Scan(&r.Dimension, &r.Value); err != nil {
			return Result{}, queryFailure(ctx, err)
		}
		output = append(output, r)
	}
	if err := rows.Err(); err != nil {
		return Result{}, queryFailure(ctx, err)
	}
	truncated := len(output) > p.Limit
	if truncated {
		output = output[:p.Limit]
	}
	unit := "人民币分"
	if p.Metric == "order_count" {
		unit = "笔"
	}
	definition := map[string]string{"net_sales": "已支付或已完成订单原金额减成功退款，退款归原订单业务日，单位人民币分", "gross_sales": "已支付或已完成订单原金额，不减退款，单位人民币分", "order_count": "已支付或已完成订单条数，每个订单只计一次"}[p.Metric]
	return Result{Status: "ok", Plan: &p, Rows: output, Unit: unit, Definition: definition, Truncated: truncated}, nil
}
func queryFailure(ctx context.Context, err error) error {
	if ctx.Err() != nil || errors.Is(err, context.DeadlineExceeded) || errors.Is(err, context.Canceled) {
		return problem("query_timeout", "查询已取消或超出时间预算")
	}
	return problem("query_failed", "查询未完成，请检查数据源与金额范围")
}
