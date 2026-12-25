package main

import (
	"context"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/ArtemChadaev/Auction/internal/addon/cfg"
	"github.com/ArtemChadaev/Auction/internal/addon/httpx/middleware"
	"github.com/ArtemChadaev/Auction/internal/addon/logger"
	"github.com/ArtemChadaev/Auction/internal/addon/storage"
	"github.com/ArtemChadaev/Auction/internal/auth"
	"github.com/ArtemChadaev/Auction/internal/user"
	"github.com/jackc/pgx/v5/pgxpool"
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
	// logger
	logger.Init()
	if err := cfg.Init(); err != nil {
		slog.Error("main.config", "error", err)
		os.Exit(1)
		return
	}

	// ctx
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	// db
	pool, err := pgxpool.New(ctx, "postgresql://"+cfg.Cfg.NameDB+":"+cfg.Cfg.PasswordDB+"@"+cfg.Cfg.HostDB+":"+cfg.Cfg.PortDB+"/db")
	if err != nil {
		slog.Error("main.db", "error", err)
		os.Exit(1)
		return
	}
	if err = pool.Ping(ctx); err != nil {
		slog.Error("main.db", "error", err)
		os.Exit(1)
		return
	}
	//TODO: норм ошибка
	defer pool.Close()

	// manager
	manager := storage.NewManager(pool)

	// http
	mux := http.NewServeMux()
	globalChain := alice.New(middleware.Logger, middleware.MaxBodySize(5<<20))
	authChain := alice.New() // TODO: пустой оставлю т.к. требуют, доделаю в ветке user

	// user
	userRepo := user.NewRepo(manager)
	userService := user.NewService(userRepo)
	userHandler := user.NewHandler(userService)
	mux.Handle("/api/user/", http.StripPrefix("/api/user", userHandler.Router(authChain)))

	//auth
	authRepo := auth.NewRepo(manager)
	authService := auth.NewService(manager, authRepo, userRepo)
	if err = authService.CreateAdmin("Admin", cfg.Cfg.AdminEmail, cfg.Cfg.AdminPassword); err != nil {
		slog.Error("main.user", "error", err)
		os.Exit(1)
		return
	}
	authHandler := auth.NewHandler(authService)
	mux.Handle("/api/auth/", http.StripPrefix("/api/auth", authHandler.Router(authChain)))

	srv := &http.Server{
		Addr:              ":8080",
		Handler:           globalChain.Then(mux),
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       10 * time.Second,
		WriteTimeout:      10 * time.Second, // TODO: При держании SSE для лота надо убрать или переделать
	}

	go func() {
		//TODO: Не уверен
		if err = srv.ListenAndServe(); err != nil {
			os.Exit(1)
			return
		}
	}()

	<-ctx.Done()
	//TODO: плавное завершение работы
}
