package api

import (
	"bufio"
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/shen060606/panelgate/internal/gateway"
)

// TestChatStreamPropagatesCancel 验证用户收到首条 SSE 后取消请求，上游也能观察到取消。
func TestChatStreamPropagatesCancel(t *testing.T) {
	const firstLine = "data: {\"choices\":[{\"delta\":{\"content\":\"Hello\"}}]}\n"
	upstreamCanceled := make(chan struct{})

	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		_, _ = io.WriteString(w, firstLine+"\n")
		w.(http.Flusher).Flush()

		select {
		case <-r.Context().Done():
			close(upstreamCanceled)
		case <-time.After(5 * time.Second):
			// 测试失败时也能退出，避免上游一直等待。
		}
	}))
	defer upstream.Close()

	client := gateway.NewClient(upstream.URL, "test-upstream-key", "mock-model")
	//newrouter 走一遍真正的流程
	server := httptest.NewServer(NewRouter("test-gateway-key", client))
	defer server.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	input := strings.NewReader(`{"model":"deepseek-chat","messages":[{"role":"user","content":"Hi"}],"stream":true}`)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, server.URL+"/v1/chat/completions", input)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer test-gateway-key")

	resp, err := server.Client().Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()

	line, err := bufio.NewReader(resp.Body).ReadString('\n')
	if err != nil || line != firstLine {
		t.Fatalf("first SSE line = %q, error = %v", line, err)
	}

	cancel()

	select {
	case <-upstreamCanceled:
		// 模拟上游已经观察到取消，测试通过。
	case <-time.After(time.Second):
		t.Fatal("the upstream did not observe cancellation within one second")
	}
}
