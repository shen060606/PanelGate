// 创建 Gin Engine，把 POST /v1/chat/completions 绑定到 chatCompletions
// 把两个中间件放在聊天 Handler 前面
package api

import "github.com/gin-gonic/gin"

func NewRouter(gatewayAPIKey string) *gin.Engine {
	router := gin.Default()

	// router.POST("/v1/chat/completions", chatCompletions)
	router.POST(
		"/v1/chat/completions",
		addRequestID,
		requireGatewayKey(gatewayAPIKey),
		chatCompletions,
	)

	return router
}
