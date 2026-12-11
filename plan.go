package main

import (
	"context"
	"encoding/json"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"
)

type Plan struct {
	Version int     `json:"version"`
	Metric  string  `json:"metric"`
	GroupBy string  `json:"group_by"`
	Start   string  `json:"start"`
	End     string  `json:"end"`
	Region  *string `json:"region"`
	Limit   int     `json:"limit"`
}
type Planner interface {
	Plan(context.Context, string) (Plan, error)
	Name() string
}
type Baseline struct{}

func (Baseline) Name() string { return "fixed-grammar-baseline" }

var grammar = regexp.MustCompile(`^(\d{4}-\d{2}-\d{2})到(\d{4}-\d{2}-\d{2})(按地区|按天)?(华东|华南|华北)?(净销售额|支付金额|支付订单数)$`)

func validQuestion(q string) bool {
	return utf8.ValidString(q) && strings.TrimSpace(q) != "" && utf8.RuneCountInString(q) <= 500
}
func (Baseline) Plan(_ context.Context, q string) (Plan, error) {
	if !validQuestion(q) {
		return Plan{}, problem("invalid_request", "问题应为1到500个有效字符")
	}
	m := grammar.FindStringSubmatch(q)
	if m == nil {
		return Plan{}, problem("clarify", "请明确日期范围、指标或地区")
	}
	p := Plan{Version: 1, Metric: map[string]string{"净销售额": "net_sales", "支付金额": "gross_sales", "支付订单数": "order_count"}[m[5]], GroupBy: "none", Start: m[1], End: m[2], Limit: 50}
	if m[3] == "按地区" {
		p.GroupBy = "region"
	}
	if m[3] == "按天" {
		p.GroupBy = "day"
	}
	if m[4] != "" {
		p.Region = &m[4]
	}
	if Validate(p) != nil {
		return Plan{}, problem("clarify", "请明确日期范围、指标或地区")
	}
	return p, nil
}
func Validate(p Plan) error {
	bad := problem("invalid_plan", "计划字段、日期或范围不符合约定")
	if p.Version != 1 || p.Limit < 1 || p.Limit > 50 {
		return bad
	}
	if p.Metric != "net_sales" && p.Metric != "gross_sales" && p.Metric != "order_count" {
		return bad
	}
	if p.GroupBy != "none" && p.GroupBy != "day" && p.GroupBy != "region" {
		return bad
	}
	a, e1 := time.Parse("2006-01-02", p.Start)
	b, e2 := time.Parse("2006-01-02", p.End)
	if e1 != nil || e2 != nil || a.Format("2006-01-02") != p.Start || b.Format("2006-01-02") != p.End || b.Sub(a) < 24*time.Hour || b.Sub(a) > 31*24*time.Hour {
		return bad
	}
	if p.Region != nil && *p.Region != "华东" && *p.Region != "华南" && *p.Region != "华北" {
		return bad
	}
	return nil
}
func ParsePlan(raw []byte) (Plan, error) {
	bad := problem("invalid_plan", "只接受七字段查询计划")
	if len(raw) > 8192 || rejectDuplicateJSONKeys(raw) != nil {
		return Plan{}, bad
	}
	var fields map[string]json.RawMessage
	if json.Unmarshal(raw, &fields) != nil || len(fields) != 7 {
		return Plan{}, bad
	}
	for _, k := range []string{"version", "metric", "group_by", "start", "end", "region", "limit"} {
		v, ok := fields[k]
		if !ok || k != "region" && strings.TrimSpace(string(v)) == "null" {
			return Plan{}, bad
		}
	}
	var p Plan
	if json.Unmarshal(raw, &p) != nil {
		return Plan{}, bad
	}
	if err := Validate(p); err != nil {
		return Plan{}, err
	}
	return p, nil
}
