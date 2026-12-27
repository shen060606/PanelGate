// 调用 api.NewRouter()，让服务监听本地 8090 端口
package main

import (
	"log"

	"github.com/shen060606/panelgate/internal/api"
	"github.com/shen060606/panelgate/internal/config"
)

func main() {
	cfg, err := config.Load()
	if err != nil {
		log.Fatalf("load config: %v", err)
	}

	router := api.NewRouter()

	if err := router.Run(cfg.ListenAddr); err != nil {
		log.Fatal(err)
	}
}
