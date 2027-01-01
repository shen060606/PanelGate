// 创建 Gin Engine，把 POST /v1/chat/completions 绑定到 chatCompletions
// 把两个中间件放在聊天 Handler 前面
package api

import (
	"github.com/gin-gonic/gin"
	"github.com/shen060606/panelgate/internal/gateway"
)

// newRouter 注册两种启动方式共用的中间件和聊天接口。
func newRouter(gatewayAPIKey string, chatHandler gin.HandlerFunc) *gin.Engine {
	// router := gin.Default()
	router := gin.New()
	router.Use(addRequestID, logRequest, gin.Recovery()) //全局中间件

	// router.POST("/v1/chat/completions", chatCompletions)
	router.POST(
		"/v1/chat/completions",
		requireGatewayKey(gatewayAPIKey),
		chatHandler,
	)

	return router
}

// NewRouter 用现有单上游配置创建聊天路由。
func NewRouter(gatewayAPIKey string, client *gateway.Client) *gin.Engine {
	return newRouter(gatewayAPIKey, newChatHandler(client))
}

// NewRouterWithRoutes 用完整的模型路由表创建聊天路由。
func NewRouterWithRoutes(gatewayAPIKey string, routes gateway.Routes) *gin.Engine {
	return newRouter(gatewayAPIKey, newRoutedChatHandler(routes))
}

// addRequestID 生成 ID
// └─ 调用 c.Next()，开始执行后面的处理函数
//    └─ requireGatewayKey 检查通过
//       └─ 调用自己的 c.Next()
//          └─ 聊天 Handler
//             ├─ 调用 Relay，等待模型回复
//             ├─ Relay 拿到模型回复，返回 JSON
//             ├─ c.Data(...) 把 JSON 写给用户
//             └─ 聊天 Handler 执行结束
//       ← 鉴权中间件的 c.Next() 返回
// ← 请求 ID 中间件的 c.Next() 返回

// 临时的聊天占位处理函数，通过鉴权后返回 501。
// func chatCompletions(c *gin.Context) {
// 	writeChatError(c, http.StatusNotImplemented,
// 		"chat_not_implemented", "Chat forwarding is not implemented yet")
// }
