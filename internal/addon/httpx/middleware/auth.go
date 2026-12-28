package middleware

import (
	"context"
	"errors"
	"net/http"
	"strings"

	"github.com/ArtemChadaev/Auction/internal/addon/apperr"
	"github.com/ArtemChadaev/Auction/internal/addon/cfg"
	"github.com/ArtemChadaev/Auction/internal/addon/httpx"
	"github.com/ArtemChadaev/Auction/internal/auth"
	"github.com/justinas/alice"
)

func Auth(role cfg.Role, tManager *auth.TokenManager) alice.Constructor {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			ctx := r.Context()

			errAuth := httpx.Response{
				Code:  http.StatusUnauthorized,
				Error: "unauthorized",
			}
			authHeader := r.Header.Get("Authorization")
			if authHeader == "" {
				httpx.WriteResponse(w, errAuth)
				return
			}

			token, ok := strings.CutPrefix(authHeader, "Bearer ")
			if !ok || strings.TrimSpace(token) == "" {
				httpx.WriteResponse(w, errAuth)
				return
			}

			uID, userRole, err := tManager.VerifyAccessToken(token)
			if err != nil {
				if errors.Is(err, auth.ErrToken) {
					apperr.Log(ctx, "middleware", err)
				}
				httpx.WriteResponse(w, errAuth)
			}
			if role == cfg.Admin && role != userRole {
				httpx.WriteResponse(w, httpx.Response{Code: http.StatusForbidden, Error: "access denied"})
			}

			ctx = context.WithValue(ctx, cfg.CtxKeyRole, role)
			ctx = context.WithValue(ctx, cfg.CtxKeyUID, uID)
			r = r.WithContext(ctx)

			next.ServeHTTP(w, r)
		})
	}
}
