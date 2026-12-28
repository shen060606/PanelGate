// 构造并发送上游 HTTP 请求
// 保存上游地址、模型名和供应商 Key，把聊天请求变成一个真正的 HTTP POST
package gateway

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"time"
)

type Client struct {
	endpoint   string
	apiKey     string
	model      string
	httpClient *http.Client
}

// NewClient 根据上游地址、供应商 Key 和真实模型名创建客户端，并配置 HTTP 超时和重定向行为。
func NewClient(endpoint, apiKey, model string) *Client {
	return &Client{
		endpoint: endpoint,
		apiKey:   apiKey,
		model:    model,
		httpClient: &http.Client{
			Timeout: 50 * time.Second,
			//控制遇到重定向时的行为
			CheckRedirect: func(_ *http.Request, _ []*http.Request) error {
				return http.ErrUseLastResponse
			},
		},
	}
}

// DoChat 将请求中的模型名替换为真实模型名，带上供应商 Key 发送 POST 请求，并返回原始 HTTP 响应。调用方负责关闭响应体。
func (c *Client) DoChat(ctx context.Context, input ChatRequest) (*http.Response, error) {
	input.Model = c.model

	body, err := json.Marshal(input)
	if err != nil {
		return nil, fmt.Errorf("encode chat request: %w", err)
	}

	req, err := http.NewRequestWithContext(
		ctx,
		http.MethodPost,
		c.endpoint,
		bytes.NewReader(body),
	)
	if err != nil {
		return nil, fmt.Errorf("build upstream request: %w", err)
	}

	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+c.apiKey)

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("send upstream request: %w", err)
	}

	return resp, nil
}
