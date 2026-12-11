package main

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestHTTPRejectsMalformedRequestsAfterIdentity(t *testing.T) {
	_, s := fixture(t)
	router := Router(NewService(s, Baseline{}))
	cases := []struct {
		name, body, token, media string
		status                   int
	}{
		{"identity-first", "not-json", "bad", "text/plain", 401},
		{"case-alias", `{"Question":"abc"}`, "training-east-token", "application/json", 400},
		{"duplicate", `{"question":"a","question":"b"}`, "training-east-token", "application/json", 400},
		{"extra", `{"question":"a","tenant":"beta"}`, "training-east-token", "application/json", 400},
		{"null", `{"question":null}`, "training-east-token", "application/json", 400},
		{"trailing", `{"question":"a"}{}`, "training-east-token", "application/json", 400},
		{"unicode", `{"question":"\ud800"}`, "training-east-token", "application/json", 400},
		{"bad-utf8", string([]byte{'{', '"', 'q', 'u', 'e', 's', 't', 'i', 'o', 'n', '"', ':', '"', 255, '"', '}'}), "training-east-token", "application/json", 400},
		{"size", strings.Repeat("x", 8193), "training-east-token", "application/json", 400},
		{"media", `{"question":"a"}`, "training-east-token", "text/plain", 400},
	}
	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			req := httptest.NewRequest("POST", "/query", strings.NewReader(test.body))
			req.Header.Set("Authorization", "Bearer "+test.token)
			req.Header.Set("Content-Type", test.media)
			w := httptest.NewRecorder()
			router.ServeHTTP(w, req)
			if w.Code != test.status || strings.Contains(w.Body.String(), `"rows"`) {
				t.Fatal(w.Code, w.Body.String())
			}
		})
	}
	req := httptest.NewRequest("POST", "/query", strings.NewReader("{}"))
	req.Header.Add("Authorization", "Bearer training-east-token")
	req.Header.Add("Authorization", "Bearer training-beta-token")
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)
	if w.Code != 401 {
		t.Fatal(w.Code)
	}
}
func TestHTTPActualServerChineseResponseAndEvent(t *testing.T) {
	_, s := fixture(t)
	server := httptest.NewServer(Router(NewService(s, Baseline{})))
	defer server.Close()
	request := func(method, path, token string, raw []byte) (int, []byte) {
		t.Helper()
		req, _ := http.NewRequest(method, server.URL+path, bytes.NewReader(raw))
		req.Header.Set("Authorization", "Bearer "+token)
		req.Header.Set("Content-Type", "application/json; charset=utf-8")
		resp, err := server.Client().Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		body, _ := io.ReadAll(resp.Body)
		if resp.Header.Get("Cache-Control") != "no-store" {
			t.Fatal("response cached")
		}
		return resp.StatusCode, body
	}
	status, body := request("POST", "/query", "training-east-token", []byte(`{"question":"2026-11-01到2026-11-04净销售额"}`))
	var r Result
	json.Unmarshal(body, &r)
	if status != 200 || r.Rows[0].Value != 28500 || !bytes.Contains(body, []byte("总计")) || bytes.Contains(body, []byte("SELECT")) {
		t.Fatal(status, string(body))
	}
	if status, _ = request("GET", "/queries/"+r.RequestID, "training-east-token", nil); status != 200 {
		t.Fatal(status)
	}
	if status, _ = request("GET", "/queries/"+r.RequestID, "training-admin-token", nil); status != 404 {
		t.Fatal(status)
	}
}
