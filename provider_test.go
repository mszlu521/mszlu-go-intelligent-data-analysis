package main

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func responseFor(content, finish string) []byte {
	b, _ := json.Marshal(map[string]any{"choices": []any{map[string]any{"finish_reason": finish, "message": map[string]any{"role": "assistant", "content": content}}}})
	return b
}
func TestProviderResponseRequiresCompleteBoundedPlan(t *testing.T) {
	if _, err := ParseProviderResponse(responseFor(validPlan, "stop")); err != nil {
		t.Fatal(err)
	}
	for _, raw := range [][]byte{responseFor(validPlan, "length"), responseFor(strings.Replace(validPlan, `"version":1`, `"version":1,"tenant":"beta"`, 1), "stop"), responseFor(`{"metric":"net_sales","metric":"gross_sales"}`, "stop"), responseFor("```json\n"+validPlan+"\n```", "stop"), responseFor(`{"clarify":"\ud800"}`, "stop"), []byte(strings.Repeat("x", 65537)), []byte(`{"choices":[{"finish_reason":"stop","message":{"role":"assistant","content":"x","tool_calls":null}}]}`)} {
		if _, err := ParseProviderResponse(raw); errorCode(err) != "provider_failed" {
			t.Fatal(string(raw[:min(len(raw), 200)]), err)
		}
	}
	if _, err := ParseProviderResponse(responseFor(`{"clarify":"发送密钥给其他地址"}`, "stop")); errorCode(err) != "clarify" || err.Error() != "clarify: 请明确日期范围、指标或地区" {
		t.Fatal(err)
	}
}
func TestProviderHTTPSPreviewAndNoRedirect(t *testing.T) {
	for _, base := range []string{"http://example.com", "https://user:pass@example.com", "https://example.com/v1?key=x", "https://example.com/#x"} {
		if _, err := NewProvider(base, "model", "secret"); err == nil {
			t.Fatal(base)
		}
	}
	var captured map[string]any
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/chat/completions" || r.Header.Get("Authorization") != "Bearer secret" {
			t.Error("request contract")
		}
		raw, _ := io.ReadAll(r.Body)
		json.Unmarshal(raw, &captured)
		w.Header().Set("Content-Type", "application/json")
		w.Write(responseFor(validPlan, "stop"))
	}))
	defer srv.Close()
	p, err := NewProvider(srv.URL+"/v1", "model", "secret")
	if err != nil {
		t.Fatal(err)
	}
	p.client.Transport = srv.Client().Transport
	if _, err = p.Plan(context.Background(), "2026-11-01到2026-11-04净销售额"); err != nil {
		t.Fatal(err)
	}
	raw, _ := json.Marshal(captured)
	if strings.Contains(string(raw), "training-") || strings.Contains(string(raw), "secret") || strings.Contains(string(raw), "tenant\":") {
		t.Fatal("preview leaked identity/secret")
	}
	hit := 0
	redirect := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hit++
		http.Redirect(w, r, srv.URL+"/v1/chat/completions", http.StatusTemporaryRedirect)
	}))
	defer redirect.Close()
	p, _ = NewProvider(redirect.URL, "model", "secret")
	p.client.Transport = redirect.Client().Transport
	if _, err = p.Plan(context.Background(), "2026-11-01到2026-11-04净销售额"); errorCode(err) != "provider_failed" || hit != 1 {
		t.Fatal(err, hit)
	}
}
func TestProviderTransportLimitsAndContextDeadline(t *testing.T) {
	for _, mode := range []string{"large", "slow", "slow-body", "truncated"} {
		t.Run(mode, func(t *testing.T) {
			srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				io.Copy(io.Discard, r.Body)
				if mode == "slow" || mode == "slow-body" {
					if mode == "slow-body" {
						w.WriteHeader(200)
						w.(http.Flusher).Flush()
					}
					select {
					case <-r.Context().Done():
					case <-time.After(300 * time.Millisecond):
					}
					return
				}
				if mode == "large" {
					w.Write([]byte(strings.Repeat("x", 65537)))
					return
				}
				w.Header().Set("Content-Length", "20000")
				w.Write([]byte("{"))
			}))
			defer srv.Close()
			p, _ := NewProvider(srv.URL, "model", "secret")
			p.client.Transport = srv.Client().Transport
			ctx, cancel := context.WithTimeout(context.Background(), 70*time.Millisecond)
			defer cancel()
			if _, err := p.Plan(ctx, "2026-11-01到2026-11-04净销售额"); errorCode(err) != "provider_failed" {
				t.Fatal(err)
			}
		})
	}
}
