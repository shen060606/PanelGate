// 新增两个中间件，分别生成请求 ID 和检查网关 Key
package api

import (
	"crypto/rand"
	"crypto/subtle"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
)

func addRequestID(c *gin.Context) {
	c.Header("X-Request-ID", rand.Text())
	c.Next()
}

func requireGatewayKey(expectedKey string) gin.HandlerFunc {
	return func(c *gin.Context) {
		//strings.Fields 会把 Bearer local-gateway-key 拆成两部分
		fields := strings.Fields(c.GetHeader("Authorization"))

		//EqualFold 忽略大小写,
		// 第二个比较函数：第二段的 Key 和启动时传进来的正确 Key 不一致。这个比较函数返回 1 表示相同
		if len(fields) != 2 ||
			!strings.EqualFold(fields[0], "Bearer") ||
			subtle.ConstantTimeCompare([]byte(fields[1]), []byte(expectedKey)) != 1 {

			c.Header("WWW-Authenticate", "Bearer")
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{
				"error": gin.H{
					"code":    "invalid_api_key",
					"message": "A valid gateway API key is required",
				},
			})
			return
		}

		c.Next()
	}
}
