package main

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"
)

type Provider struct {
	Endpoint, Model, Key string
	client               *http.Client
}

func (Provider) Name() string { return "live-model" }
func NewProvider(base, model, key string) (*Provider, error) {
	u, err := url.Parse(base)
	if err != nil || u.Scheme != "https" || u.Hostname() == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" || u.Opaque != "" || strings.TrimSpace(model) == "" || len(model) > 120 || strings.TrimSpace(key) == "" || len(key) > 4096 || strings.ContainsAny(key, "\r\n\t") {
		return nil, problem("provider_configuration", "配置HTTPS地址、模型名称和有效密钥")
	}
	u.Path = strings.TrimRight(u.Path, "/") + "/chat/completions"
	u.RawPath = ""
	transport := http.DefaultTransport.(*http.Transport).Clone()
	transport.Proxy = nil
	return &Provider{Endpoint: u.String(), Model: model, Key: key, client: &http.Client{Timeout: 15 * time.Second, Transport: transport, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}}, nil
}
func SelectPlanner(live bool) (Planner, error) {
	if !live {
		return Baseline{}, nil
	}
	return NewProvider(os.Getenv("MODEL_BASE_URL"), os.Getenv("MODEL_NAME"), os.Getenv("MODEL_API_KEY"))
}
func Preview(q, model string) (map[string]any, error) {
	if !validQuestion(q) || strings.TrimSpace(model) == "" || len(model) > 120 {
		return nil, problem("invalid_request", "问题或模型名称不符合约定")
	}
	return map[string]any{"model": model, "stream": false, "messages": []map[string]string{
		{"role": "system", "content": "只返回裸JSON计划或仅含clarify字符串的对象。计划恰好含version=1,metric,group_by,start,end,region,limit。metric为net_sales/gross_sales/order_count；group_by为none/day/region；region为null/华东/华南/华北；limit为1到50整数。日期YYYY-MM-DD，左闭右开，跨度1到31天。净销售额=paid/completed订单金额减succeeded退款，退款归原订单业务日；支付金额不减退款；支付订单数按订单计。金额单位人民币分。禁止SQL、身份、凭证或解释文字。"},
		{"role": "user", "content": q},
	}}, nil
}
func providerFailure() error {
	return problem("provider_failed", "模型请求失败或计划不符合约定，未执行查询")
}
func (p *Provider) Plan(ctx context.Context, q string) (Plan, error) {
	preview, err := Preview(q, p.Model)
	if err != nil {
		return Plan{}, err
	}
	body, _ := json.Marshal(preview)
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, p.Endpoint, bytes.NewReader(body))
	if err != nil {
		return Plan{}, providerFailure()
	}
	req.Header.Set("Authorization", "Bearer "+p.Key)
	req.Header.Set("Content-Type", "application/json; charset=utf-8")
	resp, err := p.client.Do(req)
	if err != nil {
		return Plan{}, providerFailure()
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return Plan{}, providerFailure()
	}
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 65537))
	if err != nil || len(raw) > 65536 {
		return Plan{}, providerFailure()
	}
	return ParseProviderResponse(raw)
}
func ParseProviderResponse(raw []byte) (Plan, error) {
	if len(raw) > 65536 || rejectDuplicateJSONKeys(raw) != nil {
		return Plan{}, providerFailure()
	}
	var root map[string]json.RawMessage
	if json.Unmarshal(raw, &root) != nil {
		return Plan{}, providerFailure()
	}
	var choices []map[string]json.RawMessage
	if json.Unmarshal(root["choices"], &choices) != nil || len(choices) != 1 {
		return Plan{}, providerFailure()
	}
	var finish string
	var message map[string]json.RawMessage
	if json.Unmarshal(choices[0]["finish_reason"], &finish) != nil || finish != "stop" || json.Unmarshal(choices[0]["message"], &message) != nil {
		return Plan{}, providerFailure()
	}
	for key := range message {
		if strings.EqualFold(key, "tool_calls") || strings.EqualFold(key, "function_call") {
			return Plan{}, providerFailure()
		}
	}
	var role, text string
	if json.Unmarshal(message["role"], &role) != nil || role != "assistant" || json.Unmarshal(message["content"], &text) != nil {
		return Plan{}, providerFailure()
	}
	content := []byte(text)
	if len(content) > 8192 || rejectDuplicateJSONKeys(content) != nil {
		return Plan{}, providerFailure()
	}
	var object map[string]json.RawMessage
	if json.Unmarshal(content, &object) == nil && len(object) == 1 {
		if v, ok := object["clarify"]; ok {
			var text string
			if json.Unmarshal(v, &text) == nil && strings.TrimSpace(text) != "" {
				return Plan{}, problem("clarify", "请明确日期范围、指标或地区")
			}
		}
	}
	plan, err := ParsePlan(content)
	if err != nil {
		return Plan{}, providerFailure()
	}
	return plan, nil
}
