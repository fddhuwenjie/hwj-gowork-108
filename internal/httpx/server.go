package httpx

import (
	"context"
	"fmt"
	"net"
	"net/http"

	"log/slog"

	"hwj-gowork-108/internal/clock"
)

// Server HTTP 服务封装（健康检查 + 业务路由 + 中间件，支持优雅关闭）。
type Server struct {
	srv *http.Server
	log *slog.Logger
}

// NewServer 创建 HTTP 服务。api 为业务路由；ping 为数据库健康检查函数。
func NewServer(port int, api http.Handler, log *slog.Logger, c clock.Clock, ping func(ctx context.Context) error) *Server {
	root := NewRouter()
	root.Handle("GET", "/healthz", func(w http.ResponseWriter, r *http.Request) {
		if err := ping(r.Context()); err != nil {
			JSON(w, http.StatusServiceUnavailable, map[string]any{"status": "unavailable", "time_ms": c.Now().UnixMilli()})
			return
		}
		JSON(w, http.StatusOK, map[string]any{"status": "ok", "time_ms": c.Now().UnixMilli()})
	})
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/healthz" {
			root.ServeHTTP(w, r)
			return
		}
		api.ServeHTTP(w, r)
	})
	return &Server{
		srv: &http.Server{Addr: fmt.Sprintf(":%d", port), Handler: Middleware(log, handler)},
		log: log,
	}
}

// Handler 返回完整处理器（健康检查 + 业务路由 + 中间件），供测试或挂载。
func (s *Server) Handler() http.Handler { return s.srv.Handler }

// Start 启动监听（阻塞）；ErrServerClosed 视为正常关闭。
func (s *Server) Start() error {
	ln, err := net.Listen("tcp", s.srv.Addr)
	if err != nil {
		return err
	}
	s.log.Info("HTTP 服务启动", "addr", s.srv.Addr)
	if err := s.srv.Serve(ln); err != nil && err != http.ErrServerClosed {
		return err
	}
	return nil
}

// Shutdown 优雅关闭。
func (s *Server) Shutdown(ctx context.Context) error {
	s.log.Info("HTTP 服务关闭中")
	return s.srv.Shutdown(ctx)
}
