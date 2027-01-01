//	通过 NewRouter 创建一个真实的 Gin 路由，再给它送三个模拟请求
//
// 请求	预期状态	预期响应中的错误码
// 没带 Key	401	invalid_api_key
// 带错 Key	401	invalid_api_key
// 带对 Key	501	chat_not_implemented
package api

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/shen060606/panelgate/internal/gateway"
)

func TestChatCompletionsAuth(t *testing.T) {
	router := NewRouter("test-gateway-key", nil)
	seenIDs := make(map[string]bool)

	tests := []struct {
		name       string
		auth       string
		wantStatus int
		wantCode   string
	}{
		{"missing key", "", http.StatusUnauthorized, "invalid_api_key"},
		{"wrong key", "Bearer wrong-key", http.StatusUnauthorized, "invalid_api_key"},
		{"correct key", "Bearer test-gateway-key", http.StatusBadRequest, "invalid_request"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			//NewRequest(...) 构造一条 POST 请求。最后的 nil 表示没有请求体，这一节测鉴权，靠请求头就能测。
			req := httptest.NewRequest(http.MethodPost, "/v1/chat/completions", nil)
			if tt.auth != "" {
				req.Header.Set("Authorization", tt.auth)
			}
			//NewRecorder() 创建一个响应记录器。你可以把它想成一个等着接收结果的容器。
			rec := httptest.NewRecorder()

			//把请求交给 Gin。它会实际执行请求 ID 中间件、鉴权中间件，以及通过鉴权后才会运行的聊天 Handler
			router.ServeHTTP(rec, req)

			if rec.Code != tt.wantStatus {
				t.Fatalf("status = %d, want %d", rec.Code, tt.wantStatus)
			}

			id := rec.Header().Get("X-Request-ID")
			if id == "" || seenIDs[id] {
				t.Fatalf("missing or repeated request ID: %q", id)
			}
			seenIDs[id] = true

			var body struct {
				Error struct {
					Code string `json:"code"`
				} `json:"error"`
			}

			if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
				t.Fatal(err)
			}
			if body.Error.Code != tt.wantCode {
				t.Fatalf("error code = %q, want %q", body.Error.Code, tt.wantCode)
			}
		})
	}
}

func TestChatHandlerReturnsUpstreamJSON(t *testing.T) {
	const reply = `{"choices":[{"message":{"content":"Hello"}}]}`

	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, reply)
	}))
	defer upstream.Close()

	client := gateway.NewClient(upstream.URL, "test-upstream-key", "mock-model")

	router := gin.New()
	router.POST("/v1/chat/completions", newChatHandler(client))

	input := strings.NewReader(`{"model":"deepseek-chat","messages":[{"role":"user","content":"Hi"}]}`)
	req := httptest.NewRequest(http.MethodPost, "/v1/chat/completions", input)
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()

	router.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200; body = %s", rec.Code, rec.Body.String())
	}
	if rec.Body.String() != reply {
		t.Fatalf("body = %q, want %q", rec.Body.String(), reply)
	}
}

// TestChatBlocksKeywordBeforeUpstream 验证历史消息命中关键词时，网关拒绝请求且不会调用模型。
func TestChatBlocksKeywordBeforeUpstream(t *testing.T) {
	var calls atomic.Int64

	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		w.WriteHeader(http.StatusOK)
	}))
	defer upstream.Close()

	client := gateway.NewClient(upstream.URL, "test-upstream-key", "mock-model")
	router := NewRouter("test-gateway-key", client)

	body := strings.NewReader(`{
		"model": "deepseek-chat",
		"messages": [
			{"role": "assistant", "content": "上一轮提到了屏蔽关键词一。"},
			{"role": "user", "content": "请继续解释"}
		],
		"stream": true
	}`)

	req := httptest.NewRequest(http.MethodPost, "/v1/chat/completions", body)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer test-gateway-key")
	rec := httptest.NewRecorder()

	router.ServeHTTP(rec, req)

	if rec.Code != http.StatusForbidden ||
		!strings.Contains(rec.Body.String(), `"code":"input_blocked"`) {
		t.Errorf("expected 403 input_blocked, got %d %s", rec.Code, rec.Body.String())
	}
	if got := calls.Load(); got != 0 {
		t.Errorf("upstream calls = %d, want 0", got)
	}
}

// TestChatReturnsBackupReply 验证正式聊天接口在主模型返回 500 后返回备用模型的回答。
func TestChatReturnsBackupReply(t *testing.T) {
	const reply = `{"choices":[{"message":{"content":"Hello from backup"}}]}`

	var primaryCalls, backupCalls atomic.Int64

	primary := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		primaryCalls.Add(1)
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer primary.Close()

	backup := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		backupCalls.Add(1)
		_, _ = io.WriteString(w, reply)
	}))
	defer backup.Close()

	routes := gateway.Routes{
		"deepseek-chat": {
			{Name: "primary", Client: gateway.NewClient(primary.URL, "test-primary-key", "mock-primary")},
			{Name: "backup", Client: gateway.NewClient(backup.URL, "test-backup-key", "mock-backup")},
		},
	}
	router := NewRouterWithRoutes("test-gateway-key", routes)

	body := strings.NewReader(`{"model":"deepseek-chat","messages":[{"role":"user","content":"Hi"}],"stream":false}`)
	req := httptest.NewRequest(http.MethodPost, "/v1/chat/completions", body)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer test-gateway-key")
	rec := httptest.NewRecorder()

	router.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK || rec.Body.String() != reply {
		t.Errorf("expected 200 with backup reply, got %d %s", rec.Code, rec.Body.String())
	}
	if primaryCalls.Load() != 1 || backupCalls.Load() != 1 {
		t.Errorf("calls: primary=%d backup=%d, want 1 each",
			primaryCalls.Load(), backupCalls.Load())
	}
}

// TestChatStreamFallbackBoundary 验证首块前断流能切换，首块后断流不调用备用。
func TestChatStreamFallbackBoundary(t *testing.T) {
	const firstEvent = "data: {\"choices\":[{\"delta\":{\"content\":\"Primary\"}}]}\n\n"
	const backupStream = "data: {\"choices\":[{\"delta\":{\"content\":\"Backup\"}}]}\n\ndata: [DONE]\n\n"

	tests := []struct {
		name            string
		primaryBody     string
		wantBackupCalls int64
	}{
		{"before first event", "", 1},
		{"after first event", firstEvent, 0},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var backupCalls atomic.Int64

			primary := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "text/event-stream")
				_, _ = io.WriteString(w, tt.primaryBody)
			}))
			defer primary.Close()

			backup := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				backupCalls.Add(1)
				w.Header().Set("Content-Type", "text/event-stream")
				_, _ = io.WriteString(w, backupStream)
			}))
			defer backup.Close()

			routes := gateway.Routes{
				"deepseek-chat": {
					{Name: "primary", Client: gateway.NewClient(primary.URL, "test-primary-key", "mock-primary")},
					{Name: "backup", Client: gateway.NewClient(backup.URL, "test-backup-key", "mock-backup")},
				},
			}
			router := NewRouterWithRoutes("test-gateway-key", routes)

			input := strings.NewReader(`{"model":"deepseek-chat","messages":[{"role":"user","content":"Hi"}],"stream":true}`)
			req := httptest.NewRequest(http.MethodPost, "/v1/chat/completions", input)
			req.Header.Set("Content-Type", "application/json")
			req.Header.Set("Authorization", "Bearer test-gateway-key")
			rec := httptest.NewRecorder()

			router.ServeHTTP(rec, req)

			if got := backupCalls.Load(); got != tt.wantBackupCalls {
				t.Fatalf("backup calls = %d, want %d", got, tt.wantBackupCalls)
			}
			if rec.Code != http.StatusOK {
				t.Fatalf("status = %d, body = %s", rec.Code, rec.Body.String())
			}

			body := rec.Body.String()
			if tt.wantBackupCalls == 1 {
				if body != backupStream {
					t.Fatalf("expected complete backup stream, got %q", body)
				}
			} else if !strings.HasPrefix(body, firstEvent) ||
				!strings.Contains(body, "upstream_stream_interrupted") ||
				strings.Contains(body, "data: [DONE]") {
				t.Fatalf("expected primary event followed by a stream error, got %q", body)
			}
		})
	}
}
