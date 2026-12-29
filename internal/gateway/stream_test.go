package gateway

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// TestSSEReaderNextData 验证读入位置被拆开时，仍能按空行读出完整事件。
func TestSSEReaderNextData(t *testing.T) {
	body := io.MultiReader(
		strings.NewReader(": keep-alive\r\n\r\nda"),
		strings.NewReader("ta: Hello\r\ndata: world\r\n\r\ndata: [DONE]\r\n\r\n"),
	)
	reader := newSSEReader(body)

	data, err := reader.nextData()
	if err != nil || data != "Hello\nworld" {
		t.Fatalf("first event = %q, error = %v", data, err)
	}

	data, err = reader.nextData()
	if err != nil || data != "[DONE]" {
		t.Fatalf("second event = %q, error = %v", data, err)
	}
}

// TestSSEReaderRejectsIncompleteEvent 验证上游在事件结束前断开时会报错。
func TestSSEReaderRejectsIncompleteEvent(t *testing.T) {
	reader := newSSEReader(strings.NewReader("data: half an answer\n"))

	_, err := reader.nextData()
	if !errors.Is(err, io.ErrUnexpectedEOF) {
		t.Fatalf("expected incomplete event error, got %v", err)
	}
}

// TestRelayStreamIdleTimeout 验证首块已经写出后，上游停住会触发流中空闲超时。
func TestRelayStreamIdleTimeout(t *testing.T) {
	const chunk = `{"choices":[{"delta":{"content":"Hello"}}]}`

	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		_, _ = io.WriteString(w, "data: "+chunk+"\n\n")
		w.(http.Flusher).Flush()

		<-r.Context().Done()
	}))
	defer upstream.Close()

	client := NewClient(upstream.URL, "test-upstream-key", "mock-model")
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()

	var received []string
	err := relayStream(ctx, client, ChatRequest{Stream: true},
		time.Second, 200*time.Millisecond, func(data string) error {
			received = append(received, data)
			return nil
		})

	if len(received) != 1 || received[0] != chunk {
		t.Fatalf("expected one chat event, got %q", received)
	}

	var gatewayErr *GatewayError
	if !errors.As(err, &gatewayErr) || gatewayErr.Code != "upstream_idle_timeout" {
		t.Fatalf("expected upstream_idle_timeout, got %v", err)
	}
}
