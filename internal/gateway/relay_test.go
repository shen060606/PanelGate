package gateway

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestRelay(t *testing.T) {
	const goodBody = `{"choices":[{"message":{"content":"Hello"}}]}`

	tests := []struct {
		name           string
		upstreamStatus int
		upstreamBody   string
		wantStatus     int
		wantCode       string
	}{
		{"success", 200, goodBody, 0, ""},
		{"rate limited", 429, `{"error":"too many requests"}`, 429, "upstream_rate_limited"},
		{"upstream error", 500, `{"error":"server error"}`, 502, "upstream_bad_status"},
		{"invalid JSON", 200, `<html>error</html>`, 502, "invalid_upstream_response"},
		{"missing content", 200, `{"choices":[{"message":{}}]}`, 502, "invalid_upstream_response"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(tt.upstreamStatus)
				_, _ = io.WriteString(w, tt.upstreamBody)
			}))
			defer upstream.Close()

			client := NewClient(upstream.URL, "test-upstream-key", "mock-model")
			input := ChatRequest{
				Model:    "deepseek-chat",
				Messages: []Message{{Role: "user", Content: "Hello"}},
			}

			body, err := Relay(context.Background(), client, input)

			if tt.wantCode == "" {
				if err != nil {
					t.Fatal(err)
				}
				if string(body) != goodBody {
					t.Fatalf("body = %q, want %q", body, goodBody)
				}
				return
			}

			var gatewayErr *GatewayError
			if !errors.As(err, &gatewayErr) {
				t.Fatalf("expected GatewayError, got %v", err)
			}
			if gatewayErr.Status != tt.wantStatus || gatewayErr.Code != tt.wantCode {
				t.Fatalf("got %d %s, want %d %s",
					gatewayErr.Status, gatewayErr.Code, tt.wantStatus, tt.wantCode)
			}
		})
	}
}
