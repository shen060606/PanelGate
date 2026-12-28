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
