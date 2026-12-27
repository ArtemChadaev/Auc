package storage

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/ArtemChadaev/Auction/internal/addon/apperr"
	"github.com/ArtemChadaev/Auction/internal/addon/cfg"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Init TODO: Запускает и при необходимости перезапускает БД
func Init(ctx context.Context, config cfg.DBCfg) (*pgxpool.Pool, error) {
	pool, err := pgxpool.New(ctx, "postgresql://"+config.NameDB+":"+config.PasswordDB+"@"+config.HostDB+":"+config.PortDB+"/db")
	if err != nil {
		return nil, err
	}
	if err = pool.Ping(ctx); err != nil {
		return nil, err
	}
	return pool, nil
}

// DBTX интерфейс для выполнения sql запросов в или вне транзакции
type DBTX interface {
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
	Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error)
}

type txKey struct{}

// Manager стандартное соеденение pgx
type Manager struct {
	pool *pgxpool.Pool
}

func NewManager(pool *pgxpool.Pool) *Manager {
	return &Manager{pool: pool}
}

// Executor для репозитория, смотрит в контекст, если есть транзакция, то использует её, если нет то новое соеденение
func (m *Manager) Executor(ctx context.Context) DBTX {
	if tx, ok := ctx.Value(txKey{}).(pgx.Tx); ok && tx != nil {
		return tx
	}
	return m.pool
}

// WithinTransaction Принимает контекст, добавляет в контекст транзакцию и с этой транзакцией применяет всё в функции. возвращает ошибку в defer err при неуспешном коммите/rollback
func (m *Manager) WithinTransaction(ctx context.Context, fn func(ctx context.Context) error) (err error) {
	// Если транзакция созданна до этого (с помошью этого же метода), просто возвращаем ошибку назад
	if tx, ok := ctx.Value(txKey{}).(pgx.Tx); ok && tx != nil {
		return fn(ctx)
	}

	// Иначе создаём новую транзакцию
	tx, err := m.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("could not start transaction: %w", err)
	}

	// Закрываем транзакцию в конце
	defer func() {
		//функция для точного завершения
		rollback := func() error {
			// При закрытии контекста, он не отменится, не зависнит и даст выполнить Rollback
			rbCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 1*time.Second)
			defer cancel()
			return tx.Rollback(rbCtx)
		}

		if p := recover(); p != nil {
			err = rollback()
			panic(p)
		}
		if err != nil {
			// Закрываем транзакцию и если есть ошибка (кроме закрытия контекста) добавляем её в вывод
			if rbErr := rollback(); rbErr != nil && !errors.Is(rbErr, pgx.ErrTxClosed) {
				err = fmt.Errorf("%w; rollback tx: %w", err, rbErr)
			}
			return
		}
		// Commit делаем, если есть ошибка то добавляем в вывод
		if cErr := tx.Commit(ctx); cErr != nil {
			err = fmt.Errorf("commit tx: %w", cErr)
		}
	}()

	txCtx := context.WithValue(ctx, txKey{}, tx)
	err = fn(txCtx)
	return err
}

// Стандартные ошибки БД
var (
	ErrNotFound = apperr.NewAppErrorString("record not found", -4)

	ErrUniqueViolation = apperr.NewAppErrorString("unique violation", 0)
	ErrForbidden       = apperr.NewAppErrorString("forbidden", 0)

	ErrForeignKeyViolation  = apperr.NewAppErrorString("foreign key violation", 4)
	ErrCheckViolation       = apperr.NewAppErrorString("check violation", 4)
	ErrDeadlock             = apperr.NewAppErrorString("deadlock", 4)
	ErrSerializationFailure = apperr.NewAppErrorString("serialization failure", 4)
	ErrLockNotAvailable     = apperr.NewAppErrorString("lock not available", 4)
	ErrQueryCanceled        = apperr.NewAppErrorString("query canceled", 4)

	ErrTooManyRows = apperr.NewAppErrorString("too many rows", 8)
	ErrDB          = apperr.NewAppErrorString("database error", 8)
)

// ErrRepo маппинг ошибок БД в ошибки приложения (apperr)
func ErrRepo(err error) error {
	if err == nil {
		return nil
	}
	if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
		return fmt.Errorf("storage.ErrRepo: %w", err)
	}
	if errors.Is(err, pgx.ErrNoRows) {
		return fmt.Errorf("storage.ErrRepo: %w: %w", ErrNotFound, err)
	}
	if errors.Is(err, pgx.ErrTooManyRows) {
		return fmt.Errorf("storage.ErrRepo: %w: %w", ErrTooManyRows, err)
	}
	if pgErr, ok := errors.AsType[*pgconn.PgError](err); ok {
		switch pgErr.Code {
		case "23505":
			return fmt.Errorf("storage.ErrRepo: %w: %v", ErrUniqueViolation, err)
		case "23503":
			return fmt.Errorf("storage.ErrRepo: %w: %v", ErrForeignKeyViolation, err)
		case "23514":
			return fmt.Errorf("storage.ErrRepo: %w: %v", ErrCheckViolation, err)
		case "40P01":
			return fmt.Errorf("storage.ErrRepo: %w: %v", ErrDeadlock, err)
		case "40001":
			return fmt.Errorf("storage.ErrRepo: %w: %v", ErrSerializationFailure, err)
		case "55P03":
			return fmt.Errorf("storage.ErrRepo: %w: %v", ErrLockNotAvailable, err)
		case "57014":
			return fmt.Errorf("storage.ErrRepo: %w: %v", ErrQueryCanceled, err)
		}
	}
	return fmt.Errorf("storage.ErrRepo: %w: %v", ErrDB, err)
}
