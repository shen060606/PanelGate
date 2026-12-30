// 新增两个中间件，分别生成请求 ID 和检查网关 Key
package api

import (
	"crypto/rand"
	"crypto/subtle"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/shen060606/panelgate/internal/observability"
)

// addRequestID 生成请求 ID，将它同时写入响应头和请求 Context。
func addRequestID(c *gin.Context) {
	id := rand.Text()
	c.Header("X-Request-ID", id)

	ctx := observability.WithRequestID(c.Request.Context(), id)
	c.Request = c.Request.WithContext(ctx)

	c.Next()
}

// requireGatewayKey 返回一个鉴权中间件，用传入的网关 Key 校验请求的 Authorization 头，校验失败时返回 401。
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

// logRequest 在请求处理结束后记录请求 ID、路由、HTTP 状态和耗时。
func logRequest(c *gin.Context) {
	start := time.Now()

	c.Next()

	//第二行开始类似于键值对
	slog.InfoContext(c.Request.Context(), "request_finished",
		"request_id", c.Writer.Header().Get("X-Request-ID"),
		"method", c.Request.Method,
		"route", c.FullPath(),
		"duration_ms", time.Since(start).Milliseconds(),
	)
}
