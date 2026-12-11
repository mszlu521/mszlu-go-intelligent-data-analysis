package main

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestExercise1CompositeForeignKey(t *testing.T) { TestDataModelAndCompositeForeignKey(t) }
func TestExercise2SQLAndIdentityAreNotPlanFields(t *testing.T) {
	for _, extra := range []string{`"tenant":"beta",`, `"sql":"SELECT 1",`} {
		raw := strings.Replace(validPlan, `"version":1`, extra+`"version":1`, 1)
		if _, err := ParsePlan([]byte(raw)); errorCode(err) != "invalid_plan" {
			t.Fatal(err)
		}
	}
}
func TestExercise3DistinctDropsEqualOrders(t *testing.T) {
	home, s := fixture(t)
	db, err := openDB(filepath.Join(home, "sales.sqlite3"), "rw")
	if err != nil {
		t.Fatal(err)
	}
	defer pool(db).Close()
	if err = db.Exec("INSERT INTO orders VALUES('alpha','A5','2026-11-01','华东','paid',10000)").Error; err != nil {
		t.Fatal(err)
	}
	var distinct int64
	if err = db.Raw("SELECT SUM(DISTINCT amount_cents) FROM orders WHERE tenant='alpha' AND business_date='2026-11-01'").Scan(&distinct).Error; err != nil || distinct != 10000 {
		t.Fatal(distinct, err)
	}
	p := samplePlan(t)
	p.End = "2026-11-02"
	who, _ := Authenticate("training-east-token")
	r, err := NewExecutor(s).Execute(context.Background(), p, who)
	if err != nil || r.Rows[0].Value != 18500 {
		t.Fatal(r, err)
	}
}
func TestExercise4LimitDoesNotExpandPermission(t *testing.T) {
	TestQueryEmptyGroupingTruncationAndAuthorization(t)
}

type wrongMetric struct{}

func (wrongMetric) Name() string { return "synthetic-wrong-metric" }
func (wrongMetric) Plan(context.Context, string) (Plan, error) {
	p, _ := ParsePlan([]byte(validPlan))
	p.Metric = "gross_sales"
	return p, nil
}
func TestExercise5ValidPlanCanMisunderstandQuestion(t *testing.T) {
	_, s := fixture(t)
	who, _ := Authenticate("training-east-token")
	r, err := NewService(s, wrongMetric{}).Ask(context.Background(), who, "2026-11-01到2026-11-04净销售额")
	if err != nil || r.Rows[0].Value != 30000 {
		t.Fatal(r, err)
	}
	if r.Rows[0].Value == 28500 {
		t.Fatal("wrong metric accidentally counted as correct")
	}
}
func TestExercise6AuditFailureWithholdsAnswer(t *testing.T) {
	TestPersistedEventsRespectOriginalUserAndWithholdOnAuditFailure(t)
}
func TestExercise7NewLabelRetainsOldSeventeen(t *testing.T) {
	_, s := fixture(t)
	raw, err := os.ReadFile("cases.v1.json")
	if err != nil {
		t.Fatal(err)
	}
	var d Dataset
	json.Unmarshal(raw, &d)
	d.Name = "synthetic-sales-v2"
	d.Cases = append(d.Cases, Label{ID: "north-no-orders", Token: "training-east-token", Question: "2026-11-01到2026-11-04华北净销售额", Expected: json.RawMessage(`{"status":"rejected","code":"forbidden"}`)})
	updated, _ := json.Marshal(d)
	r, err := Evaluate(context.Background(), NewService(s, Baseline{}), updated)
	if err != nil || r.Total != 18 || r.Passed != 18 {
		t.Fatal(r, err)
	}
	// Changing the expected label is a regression experiment, not fixing application behavior.
	d.Cases[0].Expected = json.RawMessage(`{"status":"ok","rows":[{"dimension":"总计","value":0}],"unit":"人民币分"}`)
	updated, _ = json.Marshal(d)
	r, err = Evaluate(context.Background(), NewService(s, Baseline{}), updated)
	if err != nil || r.Passed != 17 || r.Total != 18 {
		t.Fatal(r, err)
	}
}
func TestExercise8RestoreKeepsOldEventsAndSupportsNewQueries(t *testing.T) {
	TestSnapshotRequiresStopThenRestoresOldAndNewEvents(t)
}
