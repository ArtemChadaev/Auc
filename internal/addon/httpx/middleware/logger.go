package middleware

import (
	"context"
	"log/slog"
	"net/http"
	"sync/atomic"
	"time"

	"github.com/justinas/alice"
)

type statusWriter struct {
	http.ResponseWriter
	status      int
	wroteHeader bool
}

func (w *statusWriter) WriteHeader(status int) {
	if !w.wroteHeader {
		w.status = status
		w.wroteHeader = true
		w.ResponseWriter.WriteHeader(status)
	}
}

func (w *statusWriter) Write(b []byte) (int, error) {
	if !w.wroteHeader {
		w.WriteHeader(http.StatusOK)
	}
	return w.ResponseWriter.Write(b)
}

func (w *statusWriter) Unwrap() http.ResponseWriter {
	return w.ResponseWriter
}

type Stats struct {
	Total, Code1xx, Code2xx, Code3xx, Code4xx, Code5xx atomic.Int64
}

// Logger считает и выводит в приходящий stats количество запросов по кодам
func Logger(stats *Stats) alice.Constructor {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			sw := &statusWriter{ResponseWriter: w, status: http.StatusOK}
			next.ServeHTTP(sw, r)

			stats.Total.Add(1)
			switch {
			case sw.status >= 500:
				stats.Code5xx.Add(1)
			case sw.status >= 400:
				stats.Code4xx.Add(1)
			case sw.status >= 300:
				stats.Code3xx.Add(1)
			case sw.status >= 200:
				stats.Code2xx.Add(1)
			default:
				stats.Code1xx.Add(1)
			}
		})
	}
}

// ReportResetStats считает и выводит раз в duration количество запросов и их ответов.
// total может быть не равен количеству всех кодов, что в этом случае и не важно
func ReportResetStats(ctx context.Context, stats *Stats, duration time.Duration) {
	report := func() {
		total := stats.Total.Swap(0)
		code1xx := stats.Code1xx.Swap(0)
		code2xx := stats.Code2xx.Swap(0)
		code3xx := stats.Code3xx.Swap(0)
		code4xx := stats.Code4xx.Swap(0)
		code5xx := stats.Code5xx.Swap(0)

		errPct := float64(code5xx) / float64(total) * 100
		var level slog.Level
		switch {
		case errPct < 5:
			level = slog.LevelInfo
		case errPct < 20:
			level = slog.LevelWarn
		default:
			level = slog.LevelError
		}
		slog.Log(ctx, level, "middleware", slog.Int64("total", total), slog.Int64("code1xx", code1xx), slog.Int64("code2xx", code2xx), slog.Int64("code3xx", code3xx), slog.Int64("code4xx", code4xx), slog.Int64("code5xx", code5xx), slog.Float64("errPct", errPct))
		return
	}

	ticker := time.NewTicker(duration)
	for {
		select {
		case <-ctx.Done():
			ticker.Stop()
			report()
			return
		case <-ticker.C:
			report()
		}
	}
}
