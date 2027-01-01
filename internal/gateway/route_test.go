package gateway

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
)

// TestSelectPrimaryUsesFirstCandidate 验证有主备两个候选时，选择第一项。
func TestSelectPrimaryUsesFirstCandidate(t *testing.T) {
	primary := NewClient("http://127.0.0.1:9001/chat/completions", "test-primary-key", "mock-primary")
	backup := NewClient("http://127.0.0.1:9002/chat/completions", "test-backup-key", "mock-backup")

	routes := Routes{
		"deepseek-chat": {
			{Name: "primary", Client: primary},
			{Name: "backup", Client: backup},
		},
	}

	target, err := routes.SelectPrimary(context.Background(), "deepseek-chat")
	if err != nil {
		t.Fatal(err)
	}
	if target.Name != "primary" || target.Client != primary {
		t.Fatal("expected the first candidate to be selected")
	}
}

// TestRelayWithFallback 验证主上游 500 时切换一次，401 时不调用备用。
func TestRelayWithFallback(t *testing.T) {
	const backupReply = `{"choices":[{"message":{"content":"Hello from backup"}}]}`

	tests := []struct {
		primaryStatus   int
		wantBackupCalls int64
	}{
		{http.StatusInternalServerError, 1},
		{http.StatusUnauthorized, 0},
	}

	for _, tt := range tests {
		t.Run(http.StatusText(tt.primaryStatus), func(t *testing.T) {
			var backupCalls atomic.Int64

			primary := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.WriteHeader(tt.primaryStatus)
			}))
			defer primary.Close()

			backup := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				backupCalls.Add(1)
				_, _ = io.WriteString(w, backupReply)
			}))
			defer backup.Close()

			routes := Routes{
				"deepseek-chat": {
					{Name: "primary", Client: NewClient(primary.URL, "test-primary-key", "mock-primary")},
					{Name: "backup", Client: NewClient(backup.URL, "test-backup-key", "mock-backup")},
				},
			}

			input := ChatRequest{
				Model:    "deepseek-chat",
				Messages: []Message{{Role: "user", Content: "Hello"}},
			}
			body, err := routes.RelayWithFallback(context.Background(), input)

			if got := backupCalls.Load(); got != tt.wantBackupCalls {
				t.Fatalf("backup calls = %d, want %d", got, tt.wantBackupCalls)
			}

			if tt.wantBackupCalls == 1 {
				if err != nil || string(body) != backupReply {
					t.Fatalf("expected backup reply, got body=%q err=%v", body, err)
				}
			} else if err == nil {
				t.Fatal("expected the primary error to be returned")
			}
		})
	}
}
