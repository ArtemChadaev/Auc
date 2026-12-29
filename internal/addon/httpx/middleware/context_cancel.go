package middleware

import (
	"context"
	"net"
	"net/http"
	"time"

	"github.com/ArtemChadaev/Auction/internal/addon/cfg"
	"github.com/justinas/alice"
)

func Timeout(t time.Duration) alice.Constructor {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			ctx, cancel := context.WithTimeout(r.Context(), t)
			defer cancel()
			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}
}

// WithContext TODO: Дополнить при авторизации данными
func WithContext(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ctx := r.Context()
		if ip, _, err := net.SplitHostPort(r.RemoteAddr); err == nil {
			ctx = context.WithValue(ctx, cfg.CtxKeyIP, ip)
		}
		ctx = context.WithValue(ctx, cfg.CtxKeyPath, r.Method+" "+r.URL.Path)

		r = r.WithContext(ctx)

		next.ServeHTTP(w, r)
	})
}
