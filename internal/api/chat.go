// 实现 chatCompletions，写出 HTTP 状态码和 JSON 响应
package api

import (
	"net/http"

	"github.com/gin-gonic/gin"
)

func chatCompletions(c *gin.Context) {
	c.JSON(http.StatusNotImplemented, gin.H{
		"error": gin.H{
			"code":    "chat_not_implemented",
			"message": "Chat forwarding is not implemented yet",
		},
	})
}
