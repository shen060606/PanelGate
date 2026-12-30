// 调用 api.NewRouter()，让服务监听本地 8090 端口
// 把配置里的 GatewayAPIKey 传给路由
package main

import (
	"log"
	"log/slog"
	"os"

	"github.com/shen060606/panelgate/internal/api"
	"github.com/shen060606/panelgate/internal/config"
	"github.com/shen060606/panelgate/internal/gateway"
)

// 生成请求 ID → 日志中间件记录开始时间 → c.Next()
//                                        ├─ 鉴权失败，写出 401
//                                        └─ 鉴权通过，处理普通请求或 SSE
//                                     ← 后续处理结束
//                                        读取状态码，计算耗时，写一条 JSON 日志

func main() {
	//一个 json 格式的日志处理器， 创建它， 设置为全局默认日志记录器
	slog.SetDefault(slog.New(slog.NewJSONHandler(os.Stdout, nil)))

	cfg, err := config.Load()
	if err != nil {
		log.Fatalf("load config: %v", err)
	}

	// router := api.NewRouter(cfg.GatewayAPIKey)
	client := gateway.NewClient(
		cfg.UpstreamURL,
		cfg.UpstreamAPIKey,
		cfg.UpstreamModel,
	)
	router := api.NewRouter(cfg.GatewayAPIKey, client)

	if err := router.Run(cfg.ListenAddr); err != nil {
		log.Fatal(err)
	}
}
