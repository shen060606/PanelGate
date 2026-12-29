// 实现 chatCompletions，写出 HTTP 状态码和 JSON 响应
// 用新的聊天 Handler 读取 JSON、调用 Relay、写回结果
package api

import (
	"context"
	"errors"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/shen060606/panelgate/internal/gateway"
)

// func chatCompletions(c *gin.Context) {
// 	c.JSON(http.StatusNotImplemented, gin.H{
// 		"error": gin.H{
// 			"code":    "chat_not_implemented",
// 			"message": "Chat forwarding is not implemented yet",
// 		},
// 	})
// }

// newChatHandler 创建聊天处理函数。收到请求后，它解析并校验 JSON，再调用 Relay，最后写回模型回答或网关错误。
func newChatHandler(client *gateway.Client) gin.HandlerFunc {
	return func(c *gin.Context) {
		//限量读取, 用户的请求体
		c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 2*1024*1024)

		var input gateway.ChatRequest
		if err := c.ShouldBindJSON(&input); err != nil {
			// 按解析失败的原因返回 413(请求体过大) 或 400(请求格式错误)
			var tooLarge *http.MaxBytesError
			if errors.As(err, &tooLarge) {
				writeChatError(c, http.StatusRequestEntityTooLarge,
					"request_too_large", "The request body is too large")
				return
			}

			writeChatError(c, http.StatusBadRequest,
				"invalid_request", "The request body must be a valid chat JSON object")

			return
		}

		if input.Model == "" || len(input.Messages) == 0 {
			writeChatError(c, http.StatusBadRequest,
				"invalid_request", "model and messages are required")
			return
		}

		//如果是流式输出走这个 if，下面的代码不走了
		if input.Stream {
			writeChatStream(c, client, input)
			return
		}

		//这个 body 是模型返回的请求体
		body, err := gateway.Relay(c.Request.Context(), client, input)
		if err != nil {
			if errors.Is(err, context.Canceled) {
				return
			}

			var gatewayErr *gateway.GatewayError
			if errors.As(err, &gatewayErr) {
				writeChatError(c, gatewayErr.Status, gatewayErr.Code, gatewayErr.Message)
				return
			}

			writeChatError(c, http.StatusInternalServerError,
				"internal_error", "Could not complete the chat request")
			return
		}

		//模型返回的 body 就是 json 格式，使用 c.data 防止再套一层 json 格式
		c.Data(http.StatusOK, "application/json", body)
	}
}

// writeChatStream 把上游 SSE 事件逐条写给用户，并按响应是否已开始来处理断流。
// 调用 RelayStream，把 writeEvent 交给它
//
//	→ RelayStream 调 DoChat，向模型发出请求
//	→ 模型回第一条完整事件，RelayStream 调用 writeEvent(data)
//	→ 模型回第二条完整事件，RelayStream 再调用 writeEvent(data)
//	→ 模型回 [DONE]，RelayStream 写出结束标记，然后返回
func writeChatStream(c *gin.Context, client *gateway.Client, input gateway.ChatRequest) {
	var writeErr error

	// writeEvent 把一条数据包装成完整 SSE 事件，然后立即刷新。
	writeEvent := func(data string) error {
		// 收到一条完整事件后，才执行这里
		if !c.Writer.Written() {
			c.Header("Content-Type", "text/event-stream")
			c.Header("Cache-Control", "no-cache")
		}

		//给 json 格式前面加上 data:,然后后面的换行变成一行
		event := "data: " + strings.ReplaceAll(data, "\n", "\ndata: ") + "\n\n"
		//把已经拼好的字符串写入 HTTP 响应
		_, writeErr = c.Writer.WriteString(event)
		if writeErr == nil {
			//要求 Go 的 HTTP 服务器把当前缓冲里待发的内容往外推
			c.Writer.Flush()
		}
		return writeErr
	}

	//流式的 relay
	err := gateway.RelayStream(c.Request.Context(), client, input, writeEvent)
	if err == nil || writeErr != nil || c.Request.Context().Err() != nil {
		return
	}

	if !c.Writer.Written() {
		writeRelayError(c, err)
		return
	}

	_ = writeEvent(`{"error":{"code":"upstream_stream_interrupted","message":"The upstream stream was interrupted"}}`)
}

// writeRelayError 把转发错误写成 HTTP 状态码和 JSON，客户端取消时直接结束。
func writeRelayError(c *gin.Context, err error) {
	if errors.Is(err, context.Canceled) {
		return
	}

	var gatewayErr *gateway.GatewayError
	if errors.As(err, &gatewayErr) {
		writeChatError(c, gatewayErr.Status, gatewayErr.Code, gatewayErr.Message)
		return
	}

	writeChatError(c, http.StatusInternalServerError,
		"internal_error", "Could not complete the chat request")
}

// writeChatError 把 HTTP 状态码、业务错误码和错误说明写成统一的 JSON 错误响应。然后第二个函数
func writeChatError(c *gin.Context, status int, code, message string) {
	c.JSON(status, gin.H{
		"error": gin.H{
			"code":    code,
			"message": message,
		},
	})
}
