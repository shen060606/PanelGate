// 新增两个函数，把请求 ID 放进 Go 的 Context，以及从里面取出来
package observability

import (
	"context"
	"time"
)

type requestInfoKey struct{}

type requestInfo struct {
	id        string
	startedAt time.Time
}

// WithRequestID 把请求 ID 和入口时间保存到 Context，供下游日志使用。
func WithRequestID(ctx context.Context, id string) context.Context {
	info := requestInfo{
		id:        id,
		startedAt: time.Now(),
	}
	return context.WithValue(ctx, requestInfoKey{}, info)
}

// RequestID 取出请求 ID，未设置时返回空字符串。
func RequestID(ctx context.Context) string {
	info, _ := ctx.Value(requestInfoKey{}).(requestInfo)
	return info.id
}

// RequestStart 取出请求入口时间，未设置时返回时间零值。
func RequestStart(ctx context.Context) time.Time {
	info, _ := ctx.Value(requestInfoKey{}).(requestInfo)
	return info.startedAt
}
