// 调用 api.NewRouter()，让服务监听本地 8090 端口
// 把配置里的 GatewayAPIKey 传给路由
package main

import (
	"log"

	"github.com/shen060606/panelgate/internal/api"
	"github.com/shen060606/panelgate/internal/config"
	"github.com/shen060606/panelgate/internal/gateway"
)

func main() {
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
