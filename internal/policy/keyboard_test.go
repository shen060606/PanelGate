package policy

import (
	"testing"

	"github.com/shen060606/panelgate/internal/gateway"
)

// TestContainsBlockedKeywordAllowsCleanMessage 验证普通用户消息不会命中。
func TestContainsBlockedKeywordAllowsCleanMessage(t *testing.T) {
	messages := []gateway.Message{
		{Role: "user", Content: "请介绍一下 Go"},
	}

	if ContainsBlockedKeyword(messages) {
		t.Fatal("普通消息不应该命中关键词")
	}
}

// TestContainsBlockedKeywordChecksHistory 验证最后一条问题正常时，仍会检查前面的历史消息。
func TestContainsBlockedKeywordChecksHistory(t *testing.T) {
	messages := []gateway.Message{
		{Role: "assistant", Content: "上一轮提到了屏蔽关键词一。"},
		{Role: "user", Content: "请继续解释"},
	}

	if !ContainsBlockedKeyword(messages) {
		t.Fatal("历史消息包含关键词，应该命中")
	}
}
