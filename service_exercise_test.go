package main

import (
	"context"
	"testing"
)

type wrongMetricForLesson struct{}

func (wrongMetricForLesson) Name() string { return "lesson-wrong-metric" }
func (wrongMetricForLesson) Plan(context.Context, string) (Plan, error) {
	p, err := ParsePlan([]byte(validPlan))
	p.Metric = "gross_sales"
	return p, err
}
func TestLegalPlanCanAnswerWrongBusinessQuestion(t *testing.T) {
	_, store := fixture(t)
	who, _ := Authenticate("training-east-token")
	got, err := NewService(store, wrongMetricForLesson{}).Ask(context.Background(), who, "2026-11-01到2026-11-04净销售额")
	if err != nil || len(got.Rows) != 1 || got.Rows[0].Value != 30000 {
		t.Fatal(got, err)
	}
}
