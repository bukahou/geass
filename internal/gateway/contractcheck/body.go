package contractcheck

import (
	"bytes"
	"io"
	"net/http"
)

// recordedBody 记下校验时读过的请求体, 之后原样还给处理函数。只有契约里声明了请求体的接口才会被读。
//
// 大小上限仍由外层的 MaxBytesReader 执行: 这里读的就是它。
type recordedBody struct {
	source io.ReadCloser
	read   bytes.Buffer
	err    error  // 读到头或读失败时的错误
	onDone func() // 第一次读到头或读失败时调一次
}

func (b *recordedBody) Read(p []byte) (int, error) {
	n, err := b.source.Read(p)
	b.read.Write(p[:n])
	if err != nil && b.err == nil {
		b.err = err
		b.onDone()
	}
	return n, err
}

// Close 什么也不关: 原来的请求体归处理函数与 net/http 管。
func (b *recordedBody) Close() error { return nil }

// replay 返回处理函数该读的请求体: 没读过就是原来那个; 读过的先放一遍, 再给出当时遇到的同一个错误
// (读完是 EOF, 超过上限或连接中断是那个错误)。
func (b *recordedBody) replay() io.ReadCloser {
	if b.err == nil && b.read.Len() == 0 {
		return b.source
	}
	return replayedBody{Reader: io.MultiReader(bytes.NewReader(b.read.Bytes()), restOf{b}), Closer: b.source}
}

type replayedBody struct {
	io.Reader
	io.Closer
}

// restOf 读过的部分放完之后接着读: 当时读到了错误就给出它, 否则继续读原来的请求体。
type restOf struct{ *recordedBody }

func (r restOf) Read(p []byte) (int, error) {
	if r.err != nil {
		return 0, r.err
	}
	return r.source.Read(p)
}

// statusRecorder 记下处理函数回的状态码。
type statusRecorder struct {
	http.ResponseWriter
	status int
	wrote  bool
}

func (w *statusRecorder) WriteHeader(status int) {
	if !w.wrote && (status >= http.StatusOK || status == http.StatusSwitchingProtocols) {
		w.status, w.wrote = status, true
	}
	w.ResponseWriter.WriteHeader(status)
}

func (w *statusRecorder) Write(p []byte) (int, error) {
	w.wrote = true
	return w.ResponseWriter.Write(p)
}

// Unwrap 让 http.ResponseController 找得到被包住的 ResponseWriter。
func (w *statusRecorder) Unwrap() http.ResponseWriter { return w.ResponseWriter }
