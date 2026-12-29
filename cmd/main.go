package main

import (
	"context"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"sync/atomic"
	"syscall"
	"time"

	"github.com/ArtemChadaev/Auction/internal/addon/cfg"
	"github.com/ArtemChadaev/Auction/internal/addon/httpx/middleware"
	"github.com/ArtemChadaev/Auction/internal/addon/logger"
	"github.com/ArtemChadaev/Auction/internal/addon/storage"
	"github.com/ArtemChadaev/Auction/internal/auth"
	"github.com/ArtemChadaev/Auction/internal/user"
	"github.com/justinas/alice"
)

// @title Auction API
// @version 1.0
// @description REST API документация платформы аукциона Auction.
// @description Для всех эндпоинтов, требующих авторизации (BearerAuth), поддерживается заголовок Idempotency-Key для защиты от повторной обработки (идемпотентность).
//
// @securityDefinitions.apikey BearerAuth
// @in header
// @name Authorization
// @description Введите токен авторизации в формате: Bearer {token}
func main() {
	// config
	config, err := cfg.Init()
	if err != nil {
		slog.Error("main.config", "error", err)
		os.Exit(1)
		return
	}

	// logger
	logger.Init(config)

	// ctx
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	// db
	pool, err := storage.Init(ctx, config.PostgresDB)
	if err != nil {
		slog.Error("main.storage", "error", err)
		os.Exit(1)
		return
	}
	defer pool.Close()

	//stats счётчик и вывод количества запросов и их результат
	stats := middleware.Stats{
		Total:   atomic.Int64{},
		Code1xx: atomic.Int64{},
		Code2xx: atomic.Int64{},
		Code3xx: atomic.Int64{},
		Code4xx: atomic.Int64{},
		Code5xx: atomic.Int64{},
	}
	go middleware.ReportResetStats(ctx, &stats, 5*time.Minute)

	// manager
	dbManager := storage.NewManager(pool)
	tManager := auth.NewTokenManager(config.Auth.JwtSecret, config.Auth.ExpiredAccessToken)

	// http
	mux := http.NewServeMux()
	globalChain := alice.New(middleware.WithContext, middleware.MaxBodySize(5<<20), middleware.Timeout(10*time.Second), middleware.Logger(&stats))
	authChain := alice.New(middleware.Auth(cfg.User, tManager))
	//adminChain := alice.New(middleware.Auth(cfg.Admin, tManager))

	// user
	userRepo := user.NewRepo(dbManager)
	userService := user.NewService(userRepo)
	userHandler := user.NewHandler(userService)
	mux.Handle("/api/user/", http.StripPrefix("/api/user", userHandler.Router(authChain)))

	//auth
	authRepo := auth.NewRepo(dbManager)
	authService := auth.NewService(dbManager, authRepo, userRepo, tManager, config.Auth.ExpiredRefreshToken)
	go auth.ReportResetArgonDone(ctx, 24*time.Hour)
	if err = authService.CreateAdmin("Admin", config.AdminEmail, config.AdminPassword); err != nil {
		slog.Error("main.user", "error", err)
		os.Exit(1)
		return
	}
	authHandler := auth.NewHandler(authService)
	mux.Handle("/api/auth/", http.StripPrefix("/api/auth", authHandler.Router(authChain)))

	srv := &http.Server{
		Addr:              ":8080",
		Handler:           globalChain.Then(mux),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       10 * time.Second,
		IdleTimeout:       60 * time.Second,
		WriteTimeout:      15 * time.Second,
	}

	go func() {
		//TODO: Не уверен
		if err = srv.ListenAndServe(); err != nil {
			// if !errors.Is(err, http.ErrServerClosed)
			slog.Error("main.server", "error", err)
			os.Exit(1)
			return
		}
	}()

	slog.Info("main start")
	<-ctx.Done()
	//TODO: плавное завершение работы
}
