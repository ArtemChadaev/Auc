package auth

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"log/slog"
	"time"
	"uuid"

	"github.com/ArtemChadaev/Auction/internal/addon/apperr"
	"github.com/ArtemChadaev/Auction/internal/addon/cfg"
	"github.com/ArtemChadaev/Auction/internal/addon/storage"
	"github.com/ArtemChadaev/Auction/internal/user"
)

type TxManager interface {
	WithinTransaction(ctx context.Context, fn func(ctx context.Context) error) (err error)
}

type UserRepo interface {
	// GetByEmail получение НЕУДАЛЁННОГО пользователя через email, по индексу
	GetByEmail(ctx context.Context, email string) (user.User, error)
	// Get получение Любого пользователя по id
	Get(ctx context.Context, uid uuid.UUID) (user.User, error)
	// Delete присвоение deleted_at = now() в таблицу users
	Delete(ctx context.Context, uid uuid.UUID) error
	// SetAdmin по uid меняет роль на admin
	SetAdmin(ctx context.Context, uid uuid.UUID) error
}

type Service struct {
	txManager TxManager
	repo      *Repo
	userRepo  UserRepo
	tManager  TokenManager
	config    cfg.AuthCfg
}

func NewService(txManager TxManager, repo *Repo, userRepo UserRepo, config cfg.AuthCfg) *Service {
	tManager := TokenManager{
		jwtSecret: config.JwtSecret,
		accessTTL: config.ExpiredAccessToken,
	}
	return &Service{
		txManager: txManager,
		repo:      repo,
		userRepo:  userRepo,
		tManager:  tManager,
		config:    config,
	}
}

func (s *Service) register(ctx context.Context, name, email, password string) (tokens, error) {
	var t tokens

	// создаём пароль
	pass, err := createPassword(ctx, password)
	if err != nil {
		return t, fmt.Errorf(`service.register: %w`, err)
	}

	// новый рандомный uuid
	uid := uuid.NewV7()

	// Регистрируем нового пользователя
	err = s.repo.register(ctx, uid, name, email, pass)
	if err != nil {
		return t, fmt.Errorf("service.register: %w", err)
	}

	// Создаём ему пару токенов
	t, err = s.tManager.createTokens(uid, "user")
	if err != nil {
		return t, fmt.Errorf("service.register: %w", err)
	}

	// Шифруем и заносим долгоживущий токен в бд
	sha := sha256.Sum256([]byte(t.refreshToken))
	if err = s.repo.createToken(ctx, uid, sha[:], s.config.ExpiredRefreshToken); err != nil {
		return t, fmt.Errorf("service.register: %w", err)
	}

	return t, nil
}

func (s *Service) login(ctx context.Context, email string, password string) (tokens, error) {
	var t tokens

	// Получаем активного пользователя по email
	u, err := s.userRepo.GetByEmail(ctx, email)
	if err != nil {
		return t, fmt.Errorf("service.login: %w", err)
	}

	// Проверяем пароль
	ok, err := verifyPassword(ctx, u.PasswordHash, password)
	if err != nil {
		return t, fmt.Errorf("service.login: %w", err)
	}
	if !ok {
		return t, fmt.Errorf("service.login: %w", errLogin)
	}

	// Создаём токены
	t, err = s.tManager.createTokens(u.ID, u.Role)
	if err != nil {
		return t, fmt.Errorf("service.login: %w", err)
	}

	// Скрываем refresh
	sha := sha256.Sum256([]byte(t.refreshToken))
	if err = s.repo.createToken(ctx, u.ID, sha[:], s.config.ExpiredRefreshToken); err != nil {
		return t, fmt.Errorf("service.login: %w", err)
	}

	return t, nil
}

func (s *Service) loginRefresh(ctx context.Context, refresh string) (tokens, error) {
	// Хешируем токен для проверки с БД
	sha := sha256.Sum256([]byte(refresh))

	// Находим действующий токен по нему
	userSession, err := s.repo.findToken(ctx, sha[:])
	if err != nil {
		if errors.Is(err, storage.ErrNotFound) {
			return tokens{}, fmt.Errorf("service.loginRefresh: %w", errSessionRevoked)
		}
		return tokens{}, fmt.Errorf("service.loginRefresh: %w", err)
	}

	// Получаем пользователя
	u, err := s.userRepo.Get(ctx, userSession.UserID)
	if err != nil {
		return tokens{}, fmt.Errorf("service.loginRefresh: %w", err)
	}
	if u.DeletedAt != nil {
		if err = s.repo.deleteAllSessions(ctx, userSession.UserID); err != nil {
			apperr.Log(ctx, "auth", err)
		}
		return tokens{}, fmt.Errorf("service.loginRefresh: %w", errUserDeleted)
	}

	// Если refreshToken закончится раньше чем через 7 дней
	if userSession.ExpiresAt.Before(time.Now().UTC().Add(7 * 24 * time.Hour)) {
		// То обноляем его на ExpiredRefreshToken дней
		if userSession, err = s.repo.updateToken(ctx, sha[:], s.config.ExpiredRefreshToken); err != nil {
			return tokens{}, fmt.Errorf("service.loginRefresh: %w", err)
		}
	}

	// Создаём новый accessToken
	accessToken, err := s.tManager.generateAccessToken(userSession.UserID, u.Role)
	if err != nil {
		return tokens{}, fmt.Errorf("service.loginRefresh: %w", err)
	}

	return tokens{
		accessToken:  accessToken,
		refreshToken: refresh,
	}, nil
}

func (s *Service) tokenResponds(ctx context.Context, refresh string) (session, error) {
	// Хешируем токен для проверки с БД
	sha := sha256.Sum256([]byte(refresh))

	// Ищем корректный токен
	userSession, err := s.repo.findToken(ctx, sha[:])
	if err != nil {
		if errors.Is(err, storage.ErrNotFound) {
			return session{}, fmt.Errorf("service.loginRefresh: %w", errSessionRevoked)
		}
		return session{}, fmt.Errorf("service.loginRefresh: %w", err)
	}
	return userSession, nil
}

func (s *Service) logout(ctx context.Context, uid uuid.UUID) error {
	err := s.repo.revokeTokens(ctx, uid)
	if errors.Is(err, storage.ErrNotFound) {
		apperr.Log(ctx, "auth", apperr.NewAppErrorString("auth: service.logout: user logout with zero sessions", 4))
	} else if err != nil {
		return fmt.Errorf("service.logout: %w", err)
	}
	return nil
}

func (s *Service) delete(ctx context.Context, uid uuid.UUID) error {
	// Начинаем транзакцию, будет ошибка, сразу выводим
	return s.txManager.WithinTransaction(ctx, func(ctx context.Context) error {
		if err := s.repo.deleteAllSessions(ctx, uid); err != nil {
			return fmt.Errorf("service.delete: %w", err)
		}
		if err := s.userRepo.Delete(ctx, uid); err != nil {
			return fmt.Errorf("service.delete: %w", err)
		}
		return nil
	})
}

func (s *Service) findTokens(ctx context.Context, uid uuid.UUID) ([]session, error) {
	sessions, err := s.repo.listCurrentTokens(ctx, uid)
	if err != nil {
		return nil, fmt.Errorf("service.findTokens: %w", err)
	}
	return sessions, nil
}

// existsByEmail проверяет, есть ли активный пользователь с таким email.
func (s *Service) existsByEmail(ctx context.Context, email string) (bool, error) {
	_, err := s.userRepo.GetByEmail(ctx, email)
	if err != nil {
		if errors.Is(err, storage.ErrNotFound) {
			return false, nil
		}
		return false, fmt.Errorf("userService.existsByEmail: %w", err)
	}
	return true, nil
}

// CreateAdmin создаёт нового администратора по заданным полям, при наличии такого email выходит без ошибки
func (s *Service) CreateAdmin(name, email, password string) error {
	// Пустой контекст с таймаутом на случий зависания
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	// Проверка есть ли пользователь
	check, err := s.existsByEmail(ctx, email)
	if check && err == nil {
		return nil
	}
	if err != nil {
		return fmt.Errorf("userService.CreateAdmin: %w", err)
	}

	// Регестрируем нового пользователя
	tokens, err := s.register(ctx, name, email, password)
	if err != nil {
		return fmt.Errorf("userService.CreateAdmin: %w", err)
	}
	// Получаем его сессию
	responds, err := s.tokenResponds(ctx, tokens.refreshToken)
	if err != nil {
		return fmt.Errorf("userService.CreateAdmin: %w", err)
	}
	// Делаем его админом
	if err = s.userRepo.SetAdmin(ctx, responds.UserID); err != nil {
		return fmt.Errorf("userService.CreateAdmin: %w", err)
	}
	slog.Info("create new user", slog.String("uid", responds.UserID.String()))
	return nil
}
