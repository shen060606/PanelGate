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
	"net/http"
)

const maxResponseBytes = 2 * 1024 * 1024

type GatewayError struct {
	Status  int
	Code    string
	Message string
}

func (e *GatewayError) Error() string {
	return e.Message
}

func Relay(ctx context.Context, client *Client, input ChatRequest) ([]byte, error) {
	if input.Stream {
		return nil, &GatewayError{
			Status:  http.StatusBadRequest,
			Code:    "stream_not_supported",
			Message: "Streaming is not supported yet",
		}
	}

	resp, err := client.DoChat(ctx, input)
	if err != nil {
		return nil, upstreamIOError(err)
	}
	defer resp.Body.Close()

	switch resp.StatusCode {
	case http.StatusOK:
		// 有成功状态之后，继续检查响应体。
	case http.StatusTooManyRequests:
		return nil, &GatewayError{
			Status:  http.StatusTooManyRequests,
			Code:    "upstream_rate_limited",
			Message: "The upstream model is rate limited",
		}
	default:
		return nil, &GatewayError{
			Status:  http.StatusBadGateway,
			Code:    "upstream_bad_status",
			Message: "The upstream model returned an unexpected status",
		}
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
