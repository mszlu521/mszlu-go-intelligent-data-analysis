package main

import (
	"context"
	"encoding/json"
	"os"
	"strings"
	"testing"
)

func TestSeventeenLabelsAndFailedDenominator(t *testing.T) {
	_, s := fixture(t)
	raw, err := os.ReadFile("cases.v1.json")
	if err != nil {
		t.Fatal(err)
	}
	service := NewService(s, Baseline{})
	r, err := Evaluate(context.Background(), service, raw)
	if err != nil || r.Passed != 17 || r.Total != 17 {
		b, _ := json.Marshal(r)
		t.Fatal(string(b), err)
	}
	wrong := []byte(strings.Replace(string(raw), "28500", "0", 1))
	r, err = Evaluate(context.Background(), service, wrong)
	if err != nil || r.Passed != 16 || r.Total != 17 || r.Cases[0].Pass {
		t.Fatal(r, err)
	}
}
func TestMalformedLabelsAreNotSuccessfulEvaluation(t *testing.T) {
	raw, _ := os.ReadFile("cases.v1.json")
	for _, b := range [][]byte{[]byte("null"), []byte(`{"name":"n","version":1,"provenance":"p","cases":[]}`), []byte(strings.Replace(string(raw), `"east-net"`, `"admin-net"`, 1)), []byte(strings.Replace(string(raw), `"value": 28500`, `"value": null`, 1)), []byte(strings.Replace(string(raw), `"value": 28500`, `"value": 1.5`, 1)), []byte(strings.Replace(string(raw), `"rows": [`, `"Rows": [`, 1)), append(raw, []byte("{}")...)} {
		if _, err := ParseDataset(b); errorCode(err) != "invalid_dataset" {
			t.Fatal(string(b[:min(len(b), 100)]), err)
		}
	}
}
