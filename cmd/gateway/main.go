// 调用 api.NewRouter()，让服务监听本地 8090 端口
// 把配置里的 GatewayAPIKey 传给路由
package main

import (
	"log"
	"log/slog"
	"os"

	"github.com/gin-gonic/gin"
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
	router, err := buildRouter(cfg)
	if err != nil {
		log.Fatalf("build routes: %v", err)
	}

	if err := router.Run(cfg.ListenAddr); err != nil {
		log.Fatal(err)
	}
}

// buildRouter 根据启动配置装配单上游路由，或从 JSON 加载模型路由表。
func buildRouter(cfg config.Config) (*gin.Engine, error) {
	if cfg.RoutesFile == "" {
		client := gateway.NewClient(cfg.UpstreamURL, cfg.UpstreamAPIKey, cfg.UpstreamModel)
		return api.NewRouter(cfg.GatewayAPIKey, client), nil
	}

	groups, err := config.LoadRoutes(cfg.RoutesFile)
	if err != nil {
		return nil, err
	}

	routes := make(gateway.Routes, len(groups))
	for logicalModel, candidates := range groups {
		for _, candidate := range candidates {
			client := gateway.NewClient(candidate.URL, candidate.APIKey, candidate.Model)
			routes[logicalModel] = append(routes[logicalModel], gateway.RouteTarget{
				Name:   candidate.Name,
				Client: client,
			})
		}
	}

	slog.Info("model_routes_loaded",
		"module", "routing",
		"model_count", len(routes),
	)

	return api.NewRouterWithRoutes(cfg.GatewayAPIKey, routes), nil
}
