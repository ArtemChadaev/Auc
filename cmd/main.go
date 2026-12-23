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
	"github.com/ArtemChadaev/Auction/internal/addon/valkey"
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

	// s3 global (items)
	//globalS3, err := storageS3.NewClient(ctx, storageS3.Config{
	//	Endpoint:  cfg.Cfg.Endpoint,
	//	Region:    cfg.Cfg.Region,
	//	AccessKey: cfg.Cfg.GlobalAccessKey,
	//	SecretKey: cfg.Cfg.GlobalSecretKey,
	//	Bucket:    cfg.Cfg.GlobalBucket,
	//})
	//if err != nil {
	//	slog.Error("main.s3.global", "error", err)
	//	return
	//}

	// s3 photos (user avatar, lot photos)
	//photosS3, err := storageS3.NewClient(ctx, storageS3.Config{
	//	Endpoint:  cfg.Cfg.Endpoint,
	//	Region:    cfg.Cfg.Region,
	//	AccessKey: cfg.Cfg.PhotosAucAccessKey,
	//	SecretKey: cfg.Cfg.PhotosSecretKey,
	//	Bucket:    cfg.Cfg.PhotosBucket,
	//})
	//if err != nil {
	//	slog.Error("main.s3.photos", "error", err)
	//	os.Exit(1)
	//	return
	//}

	// valkey
	vk, err := valkey.NewClient(ctx, valkey.Config{
		Host:     cfg.Cfg.HostValkey,
		Password: cfg.Cfg.PasswordValkey,
		Port:     cfg.Cfg.PortValkey,
	})
	if err != nil {
		slog.Error("main.valkey", "error", err)
		os.Exit(1)
		return
	}
	//TODO: норм ошибка
	defer func() {
		_ = vk.Close()
	}()

	// manager
	manager := storage.NewManager(pool)

	// http
	mux := http.NewServeMux()
	globalChain := alice.New(middleware.Logger, middleware.MaxBodySize(5<<20))
	authChain := alice.New(middleware.AuthAccessToken(vk, pool))
	// adminChain := alice.New(middleware.AuthAdmin(vk, pool))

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
	// item
	//itemHandler := item.NewHandler(item.NewService(pool, globalS3, item.NewRepo(pool), vk))
	//mux.Handle("/api/upload/", http.StripPrefix("/api/upload", itemHandler.RouterUpload(authChain)))
	//mux.Handle("/api/item/", http.StripPrefix("/api/item", itemHandler.RouterItem(authChain, adminChain)))

	// lot
	//lotService := lot.NewService(lot.NewRepo(pool), pool, photosS3, vk)
	//lotHandler := lot.NewHandler(lotService)
	//mux.Handle("/api/lot/", http.StripPrefix("/api/lot", lotHandler.RouterLot(authChain, adminChain)))
	//mux.Handle("/api/bid/", http.StripPrefix("/api/bid", lotHandler.RouterBid(authChain)))

	srv := &http.Server{
		Addr:              ":8080",
		Handler:           globalChain.Then(mux),
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       10 * time.Second,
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
