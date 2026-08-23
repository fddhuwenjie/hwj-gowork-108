package httpx

import (
	"context"
	"net/http"
	"strings"

	"hwj-gowork-108/internal/apperr"
)

// pathParamsKey 路径参数上下文键。
type pathParamsKey struct{}

// route 单条路由：方法 + 分段模式（{name} 为路径参数）。
type route struct {
	method   string
	segments []string
	handler  http.HandlerFunc
}

// Router 轻量路由器：支持 /api/v1/resources/{id} 形式的路径参数捕获，
// 兼容 go1.21 语言版本（不依赖 go1.22 的 ServeMux 模式与 r.PathValue）。
type Router struct {
	routes []route
}

// NewRouter 创建路由器。
func NewRouter() *Router { return &Router{} }

// Handle 注册路由；pattern 形如 "/api/v1/cages/{id}/clear"。
func (rt *Router) Handle(method, pattern string, h http.HandlerFunc) {
	rt.routes = append(rt.routes, route{method: method, segments: splitPath(pattern), handler: h})
}

func splitPath(p string) []string {
	parts := strings.Split(strings.Trim(p, "/"), "/")
	out := parts[:0]
	for _, seg := range parts {
		if seg != "" {
			out = append(out, seg)
		}
	}
	return out
}

// ServeHTTP 匹配路由并注入路径参数后分发。
func (rt *Router) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	pathSegs := splitPath(r.URL.Path)
	for _, rt0 := range rt.routes {
		if rt0.method != r.Method || len(rt0.segments) != len(pathSegs) {
			continue
		}
		params := map[string]string{}
		matched := true
		for i, seg := range rt0.segments {
			if strings.HasPrefix(seg, "{") && strings.HasSuffix(seg, "}") {
				params[seg[1:len(seg)-1]] = pathSegs[i]
				continue
			}
			if seg != pathSegs[i] {
				matched = false
				break
			}
		}
		if matched {
			ctx := context.WithValue(r.Context(), pathParamsKey{}, params)
			rt0.handler(w, r.WithContext(ctx))
			return
		}
	}
	Error(w, apperr.NotFound("路由"))
}
