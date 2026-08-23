package httpx

import (
	"net/http"
	"time"

	"log/slog"

	"hwj-gowork-108/internal/apperr"
	"hwj-gowork-108/internal/domain"
)

// Middleware 请求日志 + panic 恢复 + 请求 ID。
func Middleware(log *slog.Logger, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		reqID := r.Header.Get("X-Request-Id")
		if reqID == "" {
			reqID = domain.NewID()
		}
		w.Header().Set("X-Request-Id", reqID)
		rw := &statusWriter{ResponseWriter: w, status: 200}
		defer func() {
			if rec := recover(); rec != nil {
				log.Error("panic 恢复", "request_id", reqID, "panic", rec, "path", r.URL.Path)
				Error(w, apperr.New(http.StatusInternalServerError, "internal_error", "内部错误"))
			}
		}()
		next.ServeHTTP(rw, r)
		log.Info("请求完成",
			"request_id", reqID, "method", r.Method, "path", r.URL.Path,
			"status", rw.status, "cost_ms", time.Since(start).Milliseconds())
	})
}

type statusWriter struct {
	http.ResponseWriter
	status int
}

func (w *statusWriter) WriteHeader(code int) {
	w.status = code
	w.ResponseWriter.WriteHeader(code)
}
