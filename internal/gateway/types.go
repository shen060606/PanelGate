// # 描述聊天请求,定义 ChatRequest 和 Message，让 Go 结构体能序列化成模型接口需要的 JSON
package gateway

type Message struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

type ChatRequest struct {
	Model    string    `json:"model"`
	Messages []Message `json:"messages"`
	Stream   bool      `json:"stream"`
}
