package logger

import (
	"context"
	"fmt"
	"log/slog"
	"net"
	"os"
	"strings"

	"github.com/ArtemChadaev/Auction/internal/addon/cfg"
)

// ContextHandler Логи старта приложения и запуска Info, остальное debug
type ContextHandler struct {
	slog.Handler
}

// Handle Добавление данных в логирование при их наличии
func (h ContextHandler) Handle(ctx context.Context, r slog.Record) error {
	if email, ok := ctx.Value(cfg.CtxKeyEmail).(string); ok {
		r.AddAttrs(slog.String(string(cfg.CtxKeyEmail), email))
	}
	if ip, ok := ctx.Value(cfg.CtxKeyIP).(string); ok {
		r.AddAttrs(slog.String(string(cfg.CtxKeyIP), ip))
	}
	if uid, ok := ctx.Value(cfg.CtxKeyUID).(string); ok {
		r.AddAttrs(slog.String(string(cfg.CtxKeyUID), uid))
	}
	if path, ok := ctx.Value(cfg.CtxKeyPath).(string); ok {
		r.AddAttrs(slog.String(string(cfg.CtxKeyPath), path))
	}
	if path, ok := ctx.Value(cfg.CtxKeyRole).(string); ok {
		r.AddAttrs(slog.String(string(cfg.CtxKeyRole), path))
	}
	return h.Handler.Handle(ctx, r)
}

// Init логирования (перезапись slog), со скрытием конф. данных
func Init(config cfg.Config) {
	lvl := slog.LevelDebug
	if config.Deploy {
		lvl = slog.LevelInfo
	}
	opts := &slog.HandlerOptions{
		Level:     lvl,
		AddSource: true,
		ReplaceAttr: func(groups []string, a slog.Attr) slog.Attr {
			if a.Key == string(cfg.CtxKeyEmail) {
				parts := strings.Split(a.Value.String(), "@")
				if len(parts) != 2 {
					return slog.String(a.Key, "***")
				}
				runes := []rune(parts[0])
				return slog.String(a.Key, fmt.Sprintf("%c***%c@%s", runes[0], runes[len(runes)-1], parts[1]))
			}
			if a.Key == string(cfg.CtxKeyIP) {
				if ip := net.ParseIP(a.Value.String()).To4(); ip != nil {
					return slog.String(a.Key, ip.Mask(net.CIDRMask(24, 32)).String()+"/24")
				}
				return slog.String(a.Key, "0.0.0.0")
			}
			return a
		},
	}

	slog.SetDefault(slog.New(ContextHandler{Handler: slog.NewJSONHandler(os.Stdout, opts)}))
}
