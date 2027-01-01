// 定义配置结构，读取环境变量，补默认值，检查必填项和上游地址
package config

import (
	"fmt"
	"net/url"
	"os"
	"strings"

	"github.com/goccy/go-yaml"
)

type Config struct {
	ListenAddr     string `yaml:"listen_addr"`
	GatewayAPIKey  string `yaml:"-"`            //用户调用网关的 key
	UpstreamURL    string `yaml:"upstream_url"` //baseurl
	UpstreamAPIKey string `yaml:"-"`            //模型厂商 key
	UpstreamModel  string `yaml:"upstream_model"`
	RoutesFile     string `yaml:"routes_file"` //路由表文件路径
}

func Load() (Config, error) {
	return load("config.yaml")
}

func load(path string) (Config, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return Config{}, fmt.Errorf("read config file: %w", err)
	}

	var cfg Config
	if err := yaml.Unmarshal(data, &cfg); err != nil {
		return Config{}, fmt.Errorf("parse config file: %w", err)
	}

	cfg.ListenAddr = setting("LISTEN_ADDR", cfg.ListenAddr, "127.0.0.1:8090")
	cfg.UpstreamURL = setting("UPSTREAM_URL", cfg.UpstreamURL, "https://api.deepseek.com/chat/completions")
	cfg.UpstreamModel = setting("UPSTREAM_MODEL", cfg.UpstreamModel, "deepseek-flash")
	cfg.RoutesFile = setting("ROUTES_FILE", cfg.RoutesFile, "")
	cfg.GatewayAPIKey = strings.TrimSpace(os.Getenv("GATEWAY_API_KEY"))
	cfg.UpstreamAPIKey = strings.TrimSpace(os.Getenv("UPSTREAM_API_KEY"))

	if cfg.GatewayAPIKey == "" {
		return Config{}, fmt.Errorf("GATEWAY_API_KEY is required")
	}

	if cfg.RoutesFile != "" {
		return cfg, nil
	}

	if cfg.UpstreamAPIKey == "" {
		return Config{}, fmt.Errorf("UPSTREAM_API_KEY is required")
	}

	//对 url 进行拆分,scheme协议，hsotname域名，还有后面的路径以及其他
	endpoint, err := url.Parse(cfg.UpstreamURL)
	if err != nil || endpoint.Hostname() == "" ||
		(endpoint.Scheme != "http" && endpoint.Scheme != "https") ||
		endpoint.User != nil || endpoint.Fragment != "" {
		return Config{}, fmt.Errorf("UPSTREAM_URL must be an absolute HTTP or HTTPS URL without credentials or a fragment")
	}

	cfg.GatewayAPIKey = strings.TrimSpace(os.Getenv("GATEWAY_API_KEY"))

	cfg.UpstreamAPIKey = strings.TrimSpace(os.Getenv("UPSTREAM_API_KEY"))

	return cfg, nil
}

// func envOrDefault(name, fallback string) string {
// 	value := strings.TrimSpace(os.Getenv(name))
// 	if value == "" {
// 		return fallback
// 	}
// 	return value
// }

func setting(envName, fileValue, fallback string) string {
	if value := strings.TrimSpace(os.Getenv(envName)); value != "" {
		return value
	}
	if value := strings.TrimSpace(fileValue); value != "" {
		return value
	}
	return fallback
}
