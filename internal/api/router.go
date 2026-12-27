// 创建 Gin Engine，把 POST /v1/chat/completions 绑定到 chatCompletions
package api

import "github.com/gin-gonic/gin"

func NewRouter() *gin.Engine {
	router := gin.Default()
	router.POST("/v1/chat/completions", chatCompletions)
	return router
}
