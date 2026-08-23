// Package httpx 提供 HTTP JSON 接口层：路由、统一错误、
// 稳定分页、请求日志与 panic 恢复。
package httpx

import (
	"encoding/json"
	"net/http"
	"strconv"

	"hwj-gowork-108/internal/apperr"
	"hwj-gowork-108/internal/domain"
)

// JSON 输出 JSON 响应。
func JSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

// Error 输出统一错误响应。
func Error(w http.ResponseWriter, err error) {
	ae := apperr.As(err)
	JSON(w, ae.Status, map[string]any{"error": ae})
}

// Decode 解析请求体（限制 1MB）。空体视为 {}。
func Decode(r *http.Request, v any) error {
	dec := json.NewDecoder(http.MaxBytesReader(wDiscard{}, r.Body, 1<<20))
	if err := dec.Decode(v); err != nil {
		if err.Error() == "EOF" {
			return nil
		}
		return apperr.BadRequest("请求体不是合法 JSON: " + err.Error())
	}
	return nil
}

// wDiscard 仅满足 MaxBytesReader 签名（错误已在 handler 层处理）。
type wDiscard struct{}

func (wDiscard) Header() http.Header         { return http.Header{} }
func (wDiscard) Write(b []byte) (int, error) { return len(b), nil }
func (wDiscard) WriteHeader(int)             {}

// PathID 读取路由捕获的路径参数（由 Router 注入请求上下文）。
func PathID(r *http.Request, name string) string {
	params, _ := r.Context().Value(pathParamsKey{}).(map[string]string)
	return params[name]
}

// ParsePage 解析稳定分页参数 limit/cursor。
func ParsePage(r *http.Request) (domain.Page, error) {
	q := r.URL.Query()
	return domain.NormalizePage(q.Get("limit"), q.Get("cursor"))
}

// QueryInt 解析可选整型查询参数（缺省返回 def）。
func QueryInt(r *http.Request, name string, def int) (int, error) {
	raw := r.URL.Query().Get(name)
	if raw == "" {
		return def, nil
	}
	n, err := strconv.Atoi(raw)
	if err != nil {
		return 0, apperr.BadRequest("查询参数 " + name + " 必须为整数")
	}
	return n, nil
}

// IdemKey 提取幂等键：请求头优先，其次 JSON 字段值。
func IdemKey(r *http.Request, bodyKey string) string {
	if k := r.Header.Get("Idempotency-Key"); k != "" {
		return k
	}
	return bodyKey
}
