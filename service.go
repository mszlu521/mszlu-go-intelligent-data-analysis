package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"github.com/google/uuid"
	"time"
)

type Event struct {
	RequestID    string `json:"request_id" gorm:"column:request_id;primaryKey"`
	Username     string `json:"username"`
	Tenant       string `json:"tenant"`
	QuestionHash string `json:"question_hash"`
	Outcome      string `json:"outcome"`
	PlanJSON     string `json:"plan_json"`
	CreatedAt    string `json:"created_at"`
}

func (Event) TableName() string { return "events" }

type Service struct {
	Store    *Store
	Executor *Executor
	Planner  Planner
}

func NewService(s *Store, p Planner) *Service {
	return &Service{Store: s, Executor: NewExecutor(s), Planner: p}
}
func (s *Service) Ask(ctx context.Context, p Principal, q string) (Result, error) {
	if !p.valid() {
		return Result{}, problem("identity_config", "身份没有有效查询范围")
	}
	if !validQuestion(q) {
		return Result{}, problem("invalid_request", "问题应为1到500个有效字符")
	}
	plan, err := s.Planner.Plan(ctx, q)
	var result Result
	if err == nil {
		result, err = s.Executor.Execute(ctx, plan, p)
	}
	code := errorCode(err)
	if err != nil {
		status := "error"
		if code == "clarify" {
			status = "clarify"
		} else if code == "forbidden" {
			status = "rejected"
		}
		message := "请求未完成"
		if e, ok := err.(*QueryError); ok {
			message = e.Message
		}
		result = Result{Status: status, Code: code, Message: message}
	}
	id := uuid.NewString()
	digest := sha256.Sum256([]byte(q))
	planJSON := "null"
	if result.Plan != nil {
		raw, _ := json.Marshal(plan)
		planJSON = string(raw)
	}
	outcome := result.Status
	if result.Code != "" {
		outcome = result.Code
	}
	event := Event{id, p.User, p.Tenant, hex.EncodeToString(digest[:]), outcome, planJSON, time.Now().UTC().Format(time.RFC3339Nano)}
	// Caller cancellation cannot turn a computed answer into an unrecorded success.
	auditCtx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	if s.Store.Audit.WithContext(auditCtx).Create(&event).Error != nil {
		return Result{}, problem("audit_unavailable", "查询记录不可用，未返回业务结果")
	}
	result.RequestID = id
	return result, nil
}
func (s *Service) Event(ctx context.Context, p Principal, id string) (Event, error) {
	if !p.valid() {
		return Event{}, problem("unauthorized", "身份无效")
	}
	if _, err := uuid.Parse(id); err != nil {
		return Event{}, problem("not_found", "未找到该查询记录")
	}
	var event Event
	tx := s.Store.Audit.WithContext(ctx).Where("request_id=? AND username=? AND tenant=?", id, p.User, p.Tenant).Limit(1).Find(&event)
	if tx.Error != nil {
		return Event{}, problem("audit_unavailable", "查询记录不可用")
	}
	if tx.RowsAffected != 1 {
		return Event{}, problem("not_found", "未找到该查询记录")
	}
	return event, nil
}

// Successful empty groups are []; failed requests must not include result rows.
func (r Result) MarshalJSON() ([]byte, error) {
	type plain Result
	if r.Status != "ok" {
		return json.Marshal(plain(r))
	}
	rows := r.Rows
	if rows == nil {
		rows = []Row{}
	}
	return json.Marshal(struct {
		plain
		Rows []Row `json:"rows"`
	}{plain(r), rows})
}
