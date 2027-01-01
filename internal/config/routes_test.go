package config

import "testing"

// TestLoadRoutesKeepsCandidateOrder 验证示例配置中的主备顺序以及各自的凭证。
func TestLoadRoutesKeepsCandidateOrder(t *testing.T) {
	t.Setenv("PRIMARY_API_KEY", "test-primary-key")
	t.Setenv("BACKUP_API_KEY", "test-backup-key")

	routes, err := LoadRoutes("../../configs/routes.example.json")
	if err != nil {
		t.Fatal(err)
	}

	targets := routes["deepseek-chat"]
	if len(targets) != 2 {
		t.Fatalf("got %d upstreams, want 2", len(targets))
	}
	if targets[0].Name != "primary" || targets[1].Name != "backup" {
		t.Fatal("expected primary first and backup second")
	}
	if targets[0].APIKey != "test-primary-key" || targets[1].APIKey != "test-backup-key" {
		t.Fatal("upstream credentials did not match their configuration")
	}
}
