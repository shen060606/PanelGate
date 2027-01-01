// 遍历聊天消息，判断有没有命中关键词
package policy

import (
	"strings"

	"github.com/shen060606/panelgate/internal/gateway"
)

const blockedKeyword = "屏蔽关键词一"

// ContainsBlockedKeyword 检查任意一条聊天消息的正文是否包含屏蔽关键词。
func ContainsBlockedKeyword(messages []gateway.Message) bool {
	for _, message := range messages {
		if strings.Contains(message.Content, blockedKeyword) {
			return true
		}
	}

	return false
}
