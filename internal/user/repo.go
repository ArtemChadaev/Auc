package user

import (
	"context"
	"fmt"
	"uuid"

	"github.com/ArtemChadaev/Auction/internal/addon/storage"
	"github.com/jackc/pgx/v5"
)

type DBProvider interface {
	Executor(ctx context.Context) storage.DBTX
}

type Repo struct {
	db DBProvider
}

func NewRepo(db DBProvider) *Repo {
	return &Repo{db: db}
}

// Get получение Любого пользователя по id
func (r *Repo) Get(ctx context.Context, uid uuid.UUID) (User, error) {
	var u User
	row, err := r.db.Executor(ctx).Query(ctx, "SELECT id, password_hash, name, avatar_id, email, deleted_at, balance, hold, created_at, role FROM users WHERE id = $1", uid)
	if err != nil {
		return u, fmt.Errorf("repo: %w", storage.ErrRepo(err))
	}
	u, err = pgx.CollectExactlyOneRow(row, pgx.RowToStructByName[User])
	if err != nil {
		return u, fmt.Errorf("repo.getUserForUpdate: %w", storage.ErrRepo(err))
	}
	return u, nil
}

func (r *Repo) getForUpdate(ctx context.Context, uid uuid.UUID) (User, error) {
	var u User
	row, err := r.db.Executor(ctx).Query(ctx, "SELECT id, password_hash, name, avatar_id, email, deleted_at, balance, hold, created_at, role FROM users WHERE id = $1  FOR UPDATE", uid)
	if err != nil {
		return u, fmt.Errorf("repo: %w", storage.ErrRepo(err))
	}
	u, err = pgx.CollectExactlyOneRow(row, pgx.RowToStructByName[User])
	if err != nil {
		return u, fmt.Errorf("repo.getUserForUpdate: %w", storage.ErrRepo(err))
	}
	return u, nil
}

// GetByEmail Получение НЕУДАЛЁННОГО пользователя через email, по индексу
func (r *Repo) GetByEmail(ctx context.Context, email string) (User, error) {
	var u User
	row, err := r.db.Executor(ctx).Query(ctx, `
		SELECT id, password_hash, name, avatar_id, email, deleted_at, balance, hold, created_at, role FROM users 
		WHERE email = lower($1) 
		AND deleted_at IS NULL`, email)
	if err != nil {
		return u, fmt.Errorf("repo.GetByEmail: %w", storage.ErrRepo(err))
	}
	u, err = pgx.CollectExactlyOneRow(row, pgx.RowToStructByName[User])
	if err != nil {
		return u, fmt.Errorf("repo.GetByEmail: %w", storage.ErrRepo(err))
	}
	return u, nil
}

func (r *Repo) SetAdmin(ctx context.Context, uid uuid.UUID) error {
	res, err := r.db.Executor(ctx).Exec(ctx, "UPDATE users SET role = 'admin' WHERE id = $1 ", uid)
	if err != nil {
		return fmt.Errorf("repo.setAdmin: %w", storage.ErrRepo(err))
	}
	if res.RowsAffected() == 0 {
		return fmt.Errorf("repo.setAdmin: %w", storage.ErrNotFound)
	}
	return nil
}

// Delete присвоение deleted_at = now() в таблицу users
func (r *Repo) Delete(ctx context.Context, uid uuid.UUID) error {
	res, err := r.db.Executor(ctx).Exec(ctx, "UPDATE users SET deleted_at = now() WHERE id = $1 AND deleted_at IS NULL ", uid)
	if err != nil {
		return fmt.Errorf("repo.deleteUser: %w", storage.ErrRepo(err))
	}
	if res.RowsAffected() == 0 {
		return fmt.Errorf("repo.deleteUser: %w", storage.ErrNotFound)
	}
	return nil
}
