// 验证默认值、端口覆盖、缺少 Key 和无效 URL
package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestLoad(t *testing.T) {
	path := writeTestConfig(t, "{}\n")

	t.Setenv("GATEWAY_API_KEY", "test-gateway-key")
	t.Setenv("UPSTREAM_API_KEY", "test-upstream-key")
	t.Setenv("LISTEN_ADDR", "")
	t.Setenv("UPSTREAM_URL", "")
	t.Setenv("UPSTREAM_MODEL", "")

	cfg, err := load(path) // 第一次，检查空值时是否使用默认端口 8090
	if err != nil {
		t.Fatal(err)
	}

	if cfg.ListenAddr != "127.0.0.1:8090" ||
		cfg.UpstreamURL != "https://api.deepseek.com/chat/completions" ||
		cfg.UpstreamModel != "deepseek-flash" {
		t.Error("unexpected default configuration")
	}

	t.Setenv("LISTEN_ADDR", "127.0.0.1:8091")
	cfg, err = load(path) // 第二次，检查设置了环境变量后是否改用 8091
	if err != nil {
		t.Fatal(err)
	}
	if cfg.ListenAddr != "127.0.0.1:8091" {
		t.Errorf("ListenAddr = %q, want 127.0.0.1:8091", cfg.ListenAddr)
	}
}

// 测非法配置
func TestLoadRejectsInvalidConfig(t *testing.T) {
	path := writeTestConfig(t, "{}\n")

	tests := []struct {
		name  string
		value string
	}{
		{name: "GATEWAY_API_KEY", value: ""},
		{name: "UPSTREAM_API_KEY", value: ""},
		{name: "UPSTREAM_URL", value: "/chat/completions"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Setenv("GATEWAY_API_KEY", "test-gateway-key")
			t.Setenv("UPSTREAM_API_KEY", "test-upstream-key")
			t.Setenv("UPSTREAM_URL", "https://example.com/chat/completions")
			t.Setenv(tt.name, tt.value)

			_, err := load(path)
			if err == nil || !strings.Contains(err.Error(), tt.name) {
				t.Fatalf("expected an error for %s, got %v", tt.name, err)
			}
		})
	}
}

func writeTestConfig(t *testing.T, content string) string {
	t.Helper() //	把当前函数标记为测试辅助函数

	//	创建一个临时目录并返回路径, 把临时目录和文件名拼成完整路径
	path := filepath.Join(t.TempDir(), "config.yaml")
	//把传进来的 YAML 文本写到那个路径
	if err := os.WriteFile(path, []byte(content), 0600); err != nil {
		t.Fatal(err)
	}
	return path
}
