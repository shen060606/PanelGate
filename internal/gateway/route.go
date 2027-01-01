// 定义运行时路由表，按逻辑模型名选主上游，并记录选择结果
// input.Model = "deepseek-chat"
//
//	→ routes["deepseek-chat"]
//	→ 得到有序候选 [primary, backup]
//	→ 取第 0 项的 Client
//	→ 普通 Relay 或流式 RelayStream
package gateway

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"time"

	"github.com/shen060606/panelgate/internal/observability"
)

type RouteTarget struct {
	Name   string
	Client *Client
}

type Routes map[string][]RouteTarget

// SelectPrimary 按逻辑模型名选出第一位候选，并记录网关实际选中的模型。
func (routes Routes) SelectPrimary(ctx context.Context, logicalModel string) (RouteTarget, error) {
	targets := routes[logicalModel]
	if len(targets) == 0 {
		return RouteTarget{}, &GatewayError{
			Status:  http.StatusBadRequest,
			Code:    "unknown_model",
			Message: "The requested model is not configured",
		}
	}

	target := targets[0]
	slog.InfoContext(ctx, "model_selected",
		"module", "routing",
		"request_id", observability.RequestID(ctx),
		"logical_model", logicalModel,
		"target", target.Name,
		"upstream_model", target.Client.model,
		"candidate_count", len(targets),
		"reason", "primary",
	)

	return target, nil
}

// RelayWithFallback 先调用主上游，遇到允许切换的故障时再调用备用一次。
func (routes Routes) RelayWithFallback(ctx context.Context, input ChatRequest) ([]byte, error) {
	primary, err := routes.SelectPrimary(ctx, input.Model)
	if err != nil {
		return nil, err
	}

	//设置调用的总时间，50 秒是主备共享的总预算，如果只有一个候选，直接用这个 Context 调主模型
	totalCtx, cancel := context.WithTimeout(ctx, 50*time.Second)
	defer cancel()

	targets := routes[input.Model]
	if len(targets) == 1 {
		return Relay(totalCtx, primary.Client, input)
	}

	//如果有两个候选，就给主模型单独设一个 25 秒上限
	primaryCtx, cancelPrimary := context.WithTimeout(totalCtx, 25*time.Second)
	body, err := Relay(primaryCtx, primary.Client, input)
	cancelPrimary()

	if err == nil {
		// 主模型成功，直接返回它的回答
		return body, nil
	}
	if totalCtx.Err() != nil {
		//	用户已取消，或总预算已用完，直接结束
		return nil, upstreamIOError(totalCtx.Err())
	}

	reason := fallbackReason(err)
	//	这种错误不允许切换，返回主模型的错误
	if reason == nil {
		return nil, err
	}

	backup := targets[1]
	logModelFallback(totalCtx, input.Model, primary, backup, reason)

	return Relay(totalCtx, backup.Client, input)
}

// RelayStreamWithFallback 先转发主上游的 SSE，只在尚未开始写响应时允许切换备用。
func (routes Routes) RelayStreamWithFallback(ctx context.Context, input ChatRequest, emit func(string) error) error {
	primary, err := routes.SelectPrimary(ctx, input.Model)
	if err != nil {
		return err
	}

	totalCtx, cancel := context.WithTimeout(ctx, 50*time.Second)
	defer cancel()

	writeStarted := false
	err = RelayStream(totalCtx, primary.Client, input, func(data string) error {
		// 先标记开始写，再调用 emit，避免写出部分字节后报错时误切备用。
		writeStarted = true
		return emit(data)
	})

	targets := routes[input.Model]
	if err == nil || writeStarted || len(targets) < 2 || totalCtx.Err() != nil {
		return err
	}

	reason := fallbackReason(err)
	if reason == nil {
		return err
	}

	backup := targets[1]
	logModelFallback(totalCtx, input.Model, primary, backup, reason)
	return RelayStream(totalCtx, backup.Client, input, emit)
}

// fallbackReason 返回允许触发主备切换的网关错误。
func fallbackReason(err error) *GatewayError {
	var gatewayErr *GatewayError
	if !errors.As(err, &gatewayErr) {
		return nil
	}

	status := gatewayErr.UpstreamStatus
	//429 或者是 500 以上服务器问题
	if status == http.StatusTooManyRequests || (status >= 500 && status < 600) {
		return gatewayErr
	}

	switch gatewayErr.Code {
	case "upstream_request_failed", "upstream_timeout", "invalid_upstream_response",
		"upstream_first_chunk_timeout", "invalid_upstream_stream", "upstream_stream_interrupted":
		return gatewayErr
	default:
		return nil
	}
}

// logModelFallback 记录同一逻辑模型从主节点切换到备用节点的原因。
func logModelFallback(ctx context.Context, model string, from, to RouteTarget, reason *GatewayError) {
	slog.InfoContext(ctx, "model_fallback",
		"module", "routing",
		"request_id", observability.RequestID(ctx),
		"logical_model", model,
		"from_target", from.Name,
		"to_target", to.Name,
		"reason", reason.Code,
		"upstream_status", reason.UpstreamStatus,
	)
}
