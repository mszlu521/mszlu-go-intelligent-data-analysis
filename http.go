package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/gin-gonic/gin"
	"io"
	"mime"
	"net"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"
)

func init() { serveCommand = Serve }
func statusFor(code string) int {
	switch code {
	case "unauthorized":
		return 401
	case "forbidden":
		return 403
	case "not_found":
		return 404
	case "query_busy":
		return 429
	case "query_timeout":
		return 504
	case "provider_failed":
		return 502
	case "audit_unavailable", "query_failed":
		return 503
	default:
		return 400
	}
}
func writeJSON(c *gin.Context, status int, v any) {
	b, err := json.Marshal(v)
	if err != nil {
		c.Status(500)
		return
	}
	c.Data(status, "application/json; charset=utf-8", b)
}
func reject(c *gin.Context, err error) {
	code := errorCode(err)
	message := "请求未完成"
	if e, ok := err.(*QueryError); ok {
		message = e.Message
	}
	writeJSON(c, statusFor(code), gin.H{"status": "error", "code": code, "message": message})
}
func Router(s *Service) *gin.Engine {
	gin.SetMode(gin.ReleaseMode)
	r := gin.New()
	r.Use(gin.Recovery(), func(c *gin.Context) {
		c.Header("Cache-Control", "no-store")
		c.Header("X-Content-Type-Options", "nosniff")
		c.Next()
	})
	r.GET("/healthz", func(c *gin.Context) { writeJSON(c, 200, gin.H{"status": "alive"}) })
	auth := func(c *gin.Context) {
		values := c.Request.Header.Values("Authorization")
		if len(values) != 1 || !strings.HasPrefix(values[0], "Bearer ") {
			reject(c, problem("unauthorized", "请使用唯一的有效教学身份"))
			c.Abort()
			return
		}
		p, err := Authenticate(strings.TrimPrefix(values[0], "Bearer "))
		if err != nil {
			reject(c, err)
			c.Abort()
			return
		}
		c.Set("principal", p)
		c.Next()
	}
	r.POST("/query", auth, func(c *gin.Context) {
		media, params, err := mime.ParseMediaType(c.GetHeader("Content-Type"))
		if err != nil || media != "application/json" || (params["charset"] != "" && !strings.EqualFold(params["charset"], "utf-8")) {
			reject(c, problem("invalid_request", "请求须为UTF-8 JSON"))
			return
		}
		if c.Request.ContentLength < 0 || c.Request.ContentLength > 8192 {
			reject(c, problem("invalid_request", "请求须有长度且不超过8192字节"))
			return
		}
		body, err := io.ReadAll(io.LimitReader(c.Request.Body, 8193))
		if err != nil || len(body) > 8192 {
			reject(c, problem("invalid_request", "请求体未完整读取或过大"))
			return
		}
		var input struct {
			Question string `json:"question"`
		}
		if decodeStrictJSON(body, &input) != nil || !validQuestion(input.Question) {
			reject(c, problem("invalid_request", "只接受一个有效question字段"))
			return
		}
		p := c.MustGet("principal").(Principal)
		result, err := s.Ask(c.Request.Context(), p, input.Question)
		if err != nil {
			reject(c, err)
			return
		}
		status := 200
		if result.Status == "rejected" || result.Status == "error" {
			status = statusFor(result.Code)
		}
		writeJSON(c, status, result)
	})
	r.GET("/queries/:id", auth, func(c *gin.Context) {
		event, err := s.Event(c.Request.Context(), c.MustGet("principal").(Principal), c.Param("id"))
		if err != nil {
			reject(c, err)
			return
		}
		writeJSON(c, 200, event)
	})
	return r
}
func Serve(s *Store, addr string, live bool) error {
	host, _, err := net.SplitHostPort(addr)
	if err != nil || net.ParseIP(host) == nil || !net.ParseIP(host).IsLoopback() {
		return errors.New("listener must use a loopback IP")
	}
	planner, err := SelectPlanner(live)
	if err != nil {
		return err
	}
	server := &http.Server{Addr: addr, Handler: Router(NewService(s, planner)), ReadHeaderTimeout: 3 * time.Second, ReadTimeout: 5 * time.Second, WriteTimeout: 25 * time.Second, IdleTimeout: 30 * time.Second, MaxHeaderBytes: 16 * 1024}
	listener, err := net.Listen("tcp", addr)
	if err != nil {
		return err
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	completed := make(chan error, 1)
	go func() { completed <- server.Serve(listener) }()
	fmt.Printf("listening %s planner=%s\n", listener.Addr(), planner.Name())
	select {
	case err = <-completed:
		if errors.Is(err, http.ErrServerClosed) {
			return nil
		}
		return errors.New("HTTP server stopped unexpectedly")
	case <-ctx.Done():
		shutdown, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if err = server.Shutdown(shutdown); err != nil {
			server.Close()
			return errors.New("HTTP shutdown deadline reached")
		}
		return nil
	}
}
