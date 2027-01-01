// 调用 DoChat()，判断响应是否可用，返回原始 JSON 或可识别的网关错误
//
//		DoChat 返回 Go 错误了吗？
//	  → 无错误，检查上游 HTTP 状态是不是 200
//	    → 是 200，再检查响应体是不是有效的聊天 JSON
package gateway

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"time"

	"github.com/shen060606/panelgate/internal/observability"
)

const maxResponseBytes = 2 * 1024 * 1024

type GatewayError struct {
	Status         int
	Code           string
	Message        string
	UpstreamStatus int
}

// Error 返回网关错误的说明，使 GatewayError 的指针可以作为 Go 的 error 使用。
func (e *GatewayError) Error() string {
	return e.Message
}

// Relay 调用上游模型，检查 HTTP 状态和普通聊天响应的 JSON 格式，成功时返回原始响应字节。
func Relay(ctx context.Context, client *Client, input ChatRequest) (_ []byte, relayErr error) {
	if input.Stream {
		return nil, &GatewayError{
			Status:  http.StatusBadRequest,
			Code:    "stream_not_supported",
			Message: "Streaming is not supported yet",
		}
	}

	start := time.Now()
	upstreamStatus := 0

	defer func() {
		logUpstreamAttempt(ctx, client.model, upstreamStatus, start, relayErr)
	}()

	resp, err := client.DoChat(ctx, input)
	if err != nil {
		return nil, upstreamIOError(err)
	}
	defer resp.Body.Close()

	upstreamStatus = resp.StatusCode

	if err := checkUpstreamStatus(resp.StatusCode); err != nil {
		return nil, err
	}

	//limitread 是有最大字符上线的读取，然后 readall 读到 body 这个 byte 切片里面
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxResponseBytes+1))
	if err != nil {
		return nil, upstreamIOError(err)
	}

	//使用 result 检查格式
	var result struct {
		Choices []struct {
			Message struct {
				Content *string `json:"content"`
			} `json:"message"`
		} `json:"choices"`
	}

	if len(body) > maxResponseBytes ||
		json.Unmarshal(body, &result) != nil ||
		len(result.Choices) == 0 ||
		result.Choices[0].Message.Content == nil {
		return nil, &GatewayError{
			Status:  http.StatusBadGateway,
			Code:    "invalid_upstream_response",
			Message: "The upstream model returned an invalid chat response",
		}
	}
	return body, nil
}

// upstreamIOError 根据底层错误区分主动取消、超时和其他上游读写失败，并返回相应错误。
func upstreamIOError(err error) error {
	if errors.Is(err, context.Canceled) {
		return err
	}
	if errors.Is(err, context.DeadlineExceeded) {
		return &GatewayError{
			Status:  http.StatusGatewayTimeout,
			Code:    "upstream_timeout",
			Message: "The upstream request timed out",
		}
	}
	return &GatewayError{
		Status:  http.StatusBadGateway,
		Code:    "upstream_request_failed",
		Message: "Could not complete the upstream request",
	}
}

// checkUpstreamStatus 判断模型返回的 HTTP 状态码是否成功，并把异常状态转换为网关错误。
func checkUpstreamStatus(statusCode int) error {
	switch statusCode {
	case http.StatusOK:
		return nil
	case http.StatusTooManyRequests:
		return &GatewayError{
			Status:         http.StatusTooManyRequests,
			Code:           "upstream_rate_limited",
			Message:        "The upstream model is rate limited",
			UpstreamStatus: statusCode,
		}
	default:
		return &GatewayError{
			Status:         http.StatusBadGateway,
			Code:           "upstream_bad_status",
			Message:        "The upstream model returned an unexpected status",
			UpstreamStatus: statusCode,
		}
	}
}

// logUpstreamAttempt 记录一次普通模型调用的实际模型、上游状态、耗时和结果。
func logUpstreamAttempt(
	ctx context.Context,
	model string,
	status int,
	start time.Time,
	err error,
	extra ...slog.Attr,
) {
	result := "success"
	errorCode := ""

	if err != nil {
		result = "failed"
		errorCode = "unknown_error"

		var gatewayErr *GatewayError
		switch {
		case errors.Is(err, context.Canceled):
			result = "canceled"
			errorCode = "client_canceled"
		case errors.As(err, &gatewayErr):
			errorCode = gatewayErr.Code
		}
	}

	// slog.InfoContext(ctx, "upstream_attempt_finished",
	// 	"request_id", observability.RequestID(ctx),
	// 	"upstream_model", model,
	// 	"upstream_status", status,
	// 	"result", result,
	// 	"error_code", errorCode,
	// 	"duration_ms", time.Since(start).Milliseconds(),
	// )
	fields := []slog.Attr{
		slog.String("request_id", observability.RequestID(ctx)),
		slog.String("upstream_model", model),
		slog.Int("upstream_status", status),
		slog.String("result", result),
		slog.String("error_code", errorCode),
		slog.Int64("duration_ms", time.Since(start).Milliseconds()),
	}
	fields = append(fields, extra...)

	slog.LogAttrs(ctx, slog.LevelInfo, "upstream_attempt_finished", fields...)

}
