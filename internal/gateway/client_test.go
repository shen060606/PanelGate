//	启动模拟上游，检查它实际收到的请求
//
// 用 httptest.NewServer 模拟模型服务，检查客户端发来的路径、请求头和 JSON
package gateway

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestDoChatSendsUpstreamRequest(t *testing.T) {
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/chat/completions" {
			t.Errorf("unexpected request: %s %s", r.Method, r.URL.Path)
		}
		if r.Header.Get("Content-Type") != "application/json" {
			t.Error("expected application/json")
		}
		if r.Header.Get("Authorization") != "Bearer test-upstream-key" {
			t.Error("expected the upstream API key")
		}

		var body ChatRequest
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Errorf("decode upstream request: %v", err)
			http.Error(w, "invalid JSON", http.StatusBadRequest)
			return
		}

		if body.Model != "mock-model" {
			t.Errorf("model = %q, want mock-model", body.Model)
		}
		if len(body.Messages) != 1 || body.Messages[0].Content != "Hello" {
			t.Errorf("unexpected messages: %+v", body.Messages)
		}

		w.WriteHeader(http.StatusOK)
	}))
	defer upstream.Close()

	client := NewClient(
		upstream.URL+"/chat/completions",
		"test-upstream-key",
		"mock-model",
	)

	input := ChatRequest{
		Model: "deepseek-chat",
		Messages: []Message{
			{Role: "user", Content: "Hello"},
		},
	}

	resp, err := client.DoChat(context.Background(), input)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want 200", resp.StatusCode)
	}
	if input.Model != "deepseek-chat" {
		t.Errorf("original model changed to %q", input.Model)
	}
}
