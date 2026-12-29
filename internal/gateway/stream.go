// sse 流式输出
package gateway

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"net/http"
	"strings"
	"time"
)

const maxSSEEventBytes = 1024 * 1024

// 超时原因
var errFirstChunkTimeout = errors.New("upstream first chunk timeout")
var errStreamIdleTimeout = errors.New("upstream stream idle timeout")

type sseReader struct {
	scanner *bufio.Scanner
}

// newSSEReader 把上游响应流包装成按行读取的 SSE 解析器。body io.Reader是可以持续读取的来源
func newSSEReader(body io.Reader) *sseReader {
	scanner := bufio.NewScanner(body)                       //创建扫描器
	scanner.Buffer(make([]byte, 4096), maxSSEEventBytes+16) //设置扫描器的缓冲区
	return &sseReader{scanner: scanner}
}

// nextData 读取到下一个空行为止，返回一条完整事件的 data 内容。
func (r *sseReader) nextData() (string, error) {
	//用 strings.Builder 攒文字， WriteString 追加数据
	var data strings.Builder
	//hasData记录有没有读到 data 字段
	hasData := false

	for r.scanner.Scan() {
		line := r.scanner.Text() //取出刚读到的那一行

		if line == "" {
			if hasData { //说明当前事件攒好了，就返回
				return data.String(), nil
			}
			continue
		}

		field, value, _ := strings.Cut(line, ":") //按第一个冒号切开
		if field != "data" {
			continue
		}
		value = strings.TrimPrefix(value, " ") //去掉冒号后紧跟的一个空格

		if hasData {
			data.WriteByte('\n')
		}

		//追加这段以后会有多少字节
		if data.Len()+len(value) > maxSSEEventBytes {
			return "", fmt.Errorf("SSE event exceeds %d bytes", maxSSEEventBytes)
		}

		data.WriteString(value)
		hasData = true
	}

	if err := r.scanner.Err(); err != nil {
		return "", err
	}
	if hasData {
		return "", io.ErrUnexpectedEOF
	}
	return "", io.EOF
}

// readEventWithIdleTimeout 等待一条完整 SSE 事件，超时则取消上游请求。带超时的 nextdata
func readEventWithIdleTimeout(
	ctx context.Context,
	cancel context.CancelCauseFunc,
	reader *sseReader,
	idleTimeout time.Duration,
) (string, error) {
	timer := time.AfterFunc(idleTimeout, func() {
		cancel(errStreamIdleTimeout)
	})

	data, err := reader.nextData()

	if !timer.Stop() {
		cancel(errStreamIdleTimeout)
		return "", ctx.Err()
	}

	return data, err
}

// RelayStream 使用默认的首块等待时间与流中空闲时间，，逐条转发上游 SSE 事件。
func RelayStream(ctx context.Context, client *Client, input ChatRequest, emit func(string) error) error {
	return relayStream(ctx, client, input, 15*time.Second, 20*time.Second, emit)
}

// relayStream 请求上游模型，并把每条校验通过的 SSE 事件交给 emit。收到完整的 [DONE] 后正常结束。
// relayStream 允许指定首块等待时间。超时时取消上游请求，收到首块后停止计时。
func relayStream(
	ctx context.Context,
	client *Client,
	input ChatRequest,
	firstChunkTimeout time.Duration,
	idleTimeout time.Duration,
	emit func(string) error,
) error {
	//给上游请求用的子 Context
	streamCtx, cancel := context.WithCancelCause(ctx)
	defer cancel(nil)

	// 一个单独的计时器，计时开始后如果一直没收到首块，就带着超时原因取消上游。
	firstTimer := time.AfterFunc(firstChunkTimeout, func() {
		cancel(errFirstChunkTimeout)
	})
	defer firstTimer.Stop()

	resp, err := client.DoChat(streamCtx, input)
	if err != nil {
		return streamReadError(streamCtx, err)
	}
	defer resp.Body.Close()

	if err := checkUpstreamStatus(resp.StatusCode); err != nil {
		return err
	}

	//把这个值拆成媒体类型、附加参数、解析错误三个返回值
	contentType, _, err := mime.ParseMediaType(resp.Header.Get("Content-Type"))
	if err != nil || contentType != "text/event-stream" {
		return &GatewayError{
			Status:  http.StatusBadGateway,
			Code:    "invalid_upstream_stream",
			Message: "The upstream response is not an SSE stream",
		}
	}

	reader := newSSEReader(resp.Body)
	sentChunk := false

	for {
		var data string
		var err error

		if sentChunk {
			data, err = readEventWithIdleTimeout(streamCtx, cancel, reader, idleTimeout)
		} else {
			data, err = reader.nextData()
		}

		if err != nil {
			return streamReadError(streamCtx, err)
		}

		if data == "[DONE]" && sentChunk {
			return emit(data)
		}

		if !isChatChunk(data) {
			return &GatewayError{
				Status:  http.StatusBadGateway,
				Code:    "invalid_upstream_stream",
				Message: "The upstream returned an invalid chat event",
			}
		}

		if !sentChunk && !firstTimer.Stop() {
			// 计时器已经到期。如果它的回调还没来得及执行，这里也会记录同样的取消原因。
			cancel(errFirstChunkTimeout)
			return streamReadError(streamCtx, streamCtx.Err())
		}

		if err := emit(data); err != nil {
			return err
		}
		sentChunk = true
	}
}

// isChatChunk 检查一条 SSE 事件里是否有聊天增量对象。
func isChatChunk(data string) bool {
	var chunk struct {
		Choices []struct {
			Delta *struct {
				Content *string `json:"content"`
			} `json:"delta"`
		} `json:"choices"`
	}

	return json.Unmarshal([]byte(data), &chunk) == nil &&
		len(chunk.Choices) > 0 &&
		chunk.Choices[0].Delta != nil
}

// streamReadError 区分首块超时、提前断流和其他上游读写错误。
func streamReadError(ctx context.Context, err error) error {
	if errors.Is(context.Cause(ctx), errFirstChunkTimeout) {
		return &GatewayError{
			Status:  http.StatusGatewayTimeout,
			Code:    "upstream_first_chunk_timeout",
			Message: "The upstream did not send the first chat event in time",
		}
	}

	if errors.Is(context.Cause(ctx), errStreamIdleTimeout) {
		return &GatewayError{
			Status:  http.StatusGatewayTimeout,
			Code:    "upstream_idle_timeout",
			Message: "The upstream stopped sending chat events",
		}
	}

	if errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF) {
		return &GatewayError{
			Status:  http.StatusBadGateway,
			Code:    "upstream_stream_interrupted",
			Message: "The upstream stream ended before [DONE]",
		}
	}

	return upstreamIOError(err)
}
