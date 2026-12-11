package main

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
)

func TestPersistedEventsRespectOriginalUserAndWithholdOnAuditFailure(t *testing.T) {
	_, s := fixture(t)
	service := NewService(s, Baseline{})
	east, _ := Authenticate("training-east-token")
	admin, _ := Authenticate("training-admin-token")
	r, err := service.Ask(context.Background(), east, "2026-11-01到2026-11-04净销售额")
	if err != nil || r.Rows[0].Value != 28500 {
		t.Fatal(r, err)
	}
	event, err := service.Event(context.Background(), east, r.RequestID)
	if err != nil || event.Outcome != "ok" || len(event.QuestionHash) != 64 {
		t.Fatal(event, err)
	}
	if _, err = service.Event(context.Background(), admin, r.RequestID); errorCode(err) != "not_found" {
		t.Fatal(err)
	}
	if err = s.Audit.Exec("DROP TABLE events").Error; err != nil {
		t.Fatal(err)
	}
	r, err = service.Ask(context.Background(), east, "2026-11-01到2026-11-04净销售额")
	if errorCode(err) != "audit_unavailable" || r.Rows != nil {
		t.Fatal(r, err)
	}
}
func TestServiceClarificationAndFailureNeverExposeRows(t *testing.T) {
	_, s := fixture(t)
	service := NewService(s, Baseline{})
	east, _ := Authenticate("training-east-token")
	for _, q := range []string{"上周销售额", "2026-11-01到2026-11-04华南净销售额"} {
		r, err := service.Ask(context.Background(), east, q)
		if err != nil {
			t.Fatal(err)
		}
		raw, _ := json.Marshal(r)
		if strings.Contains(string(raw), `"rows"`) || r.RequestID == "" {
			t.Fatal(string(raw))
		}
	}
	r, err := service.Ask(context.Background(), east, "2026-10-01到2026-10-02按地区净销售额")
	if err != nil {
		t.Fatal(err)
	}
	raw, _ := json.Marshal(r)
	if !strings.Contains(string(raw), `"rows":[]`) {
		t.Fatal(string(raw))
	}
}
