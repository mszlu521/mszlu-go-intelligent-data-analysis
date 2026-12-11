package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"reflect"
	"strings"
)

type Label struct {
	ID       string          `json:"id"`
	Token    string          `json:"token"`
	Question string          `json:"question"`
	Expected json.RawMessage `json:"expected"`
}
type Dataset struct {
	Name       string  `json:"name"`
	Version    int     `json:"version"`
	Provenance string  `json:"provenance"`
	Cases      []Label `json:"cases"`
}
type EvaluationCase struct {
	ID       string          `json:"id"`
	Pass     bool            `json:"pass"`
	Expected json.RawMessage `json:"expected"`
	Actual   json.RawMessage `json:"actual"`
}
type Report struct {
	Dataset  string           `json:"dataset"`
	SHA256   string           `json:"sha256"`
	Planner  string           `json:"planner"`
	Passed   int              `json:"passed"`
	Total    int              `json:"total"`
	Accuracy float64          `json:"execution_accuracy"`
	Cases    []EvaluationCase `json:"cases"`
}

func init() {
	evaluateCommand = func(s *Store, path string, live bool) error {
		planner, err := SelectPlanner(live)
		if err != nil {
			return err
		}
		raw, err := readLimitedFile(path, 512*1024)
		if err != nil {
			return err
		}
		report, err := Evaluate(context.Background(), NewService(s, planner), raw)
		if err != nil {
			return err
		}
		data, _ := json.MarshalIndent(report, "", "  ")
		fmt.Println(string(data))
		if report.Passed != report.Total {
			return problem("evaluation_failed", "部分案例未通过，保留全部分母")
		}
		return nil
	}
}
func readLimitedFile(path string, limit int64) ([]byte, error) {
	if err := regular(path); err != nil {
		return nil, err
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	b, err := io.ReadAll(io.LimitReader(f, limit+1))
	if err != nil || int64(len(b)) > limit {
		return nil, fmt.Errorf("file exceeds limit or cannot be read")
	}
	return b, nil
}
func exactObject(raw []byte, keys ...string) bool {
	var fields map[string]json.RawMessage
	if json.Unmarshal(raw, &fields) != nil || len(fields) != len(keys) {
		return false
	}
	for _, k := range keys {
		if _, ok := fields[k]; !ok {
			return false
		}
	}
	return true
}
func ParseDataset(raw []byte) (Dataset, error) {
	bad := problem("invalid_dataset", "评测集版本、样本或标签不符合契约")
	if len(raw) > 512*1024 || rejectDuplicateJSONKeys(raw) != nil || !exactObject(raw, "name", "version", "provenance", "cases") {
		return Dataset{}, bad
	}
	var d Dataset
	if json.Unmarshal(raw, &d) != nil {
		return Dataset{}, bad
	}
	if d.Version != 1 || strings.TrimSpace(d.Name) == "" || strings.TrimSpace(d.Provenance) == "" || len(d.Cases) == 0 || len(d.Cases) > 1000 {
		return Dataset{}, bad
	}
	var object map[string]json.RawMessage
	json.Unmarshal(raw, &object)
	var cases []json.RawMessage
	json.Unmarshal(object["cases"], &cases)
	ids := map[string]bool{}
	for i, c := range d.Cases {
		if !exactObject(cases[i], "id", "token", "question", "expected") || strings.TrimSpace(c.ID) == "" || ids[c.ID] || strings.TrimSpace(c.Token) == "" || !validQuestion(c.Question) {
			return Dataset{}, bad
		}
		ids[c.ID] = true
		var label map[string]json.RawMessage
		json.Unmarshal(c.Expected, &label)
		var status string
		json.Unmarshal(label["status"], &status)
		if status == "ok" {
			if !exactObject(c.Expected, "status", "rows", "unit") {
				return Dataset{}, bad
			}
			var unit string
			json.Unmarshal(label["unit"], &unit)
			if unit != "人民币分" && unit != "笔" {
				return Dataset{}, bad
			}
			var rows []json.RawMessage
			if json.Unmarshal(label["rows"], &rows) != nil || string(label["rows"]) == "null" {
				return Dataset{}, bad
			}
			for _, r := range rows {
				var row Row
				if !exactObject(r, "dimension", "value") || decodeStrictJSON(r, &row) != nil {
					return Dataset{}, bad
				}
			}
		} else {
			if status != "clarify" && status != "rejected" && status != "error" {
				return Dataset{}, bad
			}
			if !exactObject(c.Expected, "status", "code") {
				return Dataset{}, bad
			}
			var code string
			if json.Unmarshal(label["code"], &code) != nil || code == "" {
				return Dataset{}, bad
			}
		}
	}
	return d, nil
}
func Evaluate(ctx context.Context, s *Service, raw []byte) (Report, error) {
	d, err := ParseDataset(raw)
	if err != nil {
		return Report{}, err
	}
	digest := sha256.Sum256(raw)
	r := Report{Dataset: d.Name, SHA256: hex.EncodeToString(digest[:]), Planner: s.Planner.Name(), Total: len(d.Cases), Cases: []EvaluationCase{}}
	for _, c := range d.Cases {
		var observation map[string]any
		p, err := Authenticate(c.Token)
		var result Result
		if err == nil {
			result, err = s.Ask(ctx, p, c.Question)
		}
		if err != nil {
			observation = map[string]any{"status": "error", "code": errorCode(err)}
		} else if result.Status == "ok" {
			observation = map[string]any{"status": "ok", "rows": result.Rows, "unit": result.Unit}
		} else {
			observation = map[string]any{"status": result.Status, "code": result.Code}
		}
		actual, _ := json.Marshal(observation)
		// Decode as json.Number so large integer labels are not rounded through float64.
		canonical := func(b []byte) any {
			dec := json.NewDecoder(strings.NewReader(string(b)))
			dec.UseNumber()
			var v any
			dec.Decode(&v)
			return v
		}
		pass := reflect.DeepEqual(canonical(actual), canonical(c.Expected))
		if pass {
			r.Passed++
		}
		r.Cases = append(r.Cases, EvaluationCase{c.ID, pass, c.Expected, actual})
	}
	r.Accuracy = float64(r.Passed) / float64(r.Total)
	return r, nil
}
