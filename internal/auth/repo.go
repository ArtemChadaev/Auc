package auth

import (
	"context"
	"fmt"
	"time"
	"uuid"

	"github.com/ArtemChadaev/Auction/internal/addon/cfg"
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

func (r *Repo) register(ctx context.Context, uid uuid.UUID, name, email, password string) error {
	_, err := r.db.Executor(ctx).Exec(ctx, "INSERT INTO users (id, name, email, password_hash) VALUES ($1, $2, lower($3), $4)", uid, name, email, password)
	if err != nil {
		return fmt.Errorf("repo.register: %w", storage.ErrRepo(err))
	}
	return nil
}

func (r *Repo) createToken(ctx context.Context, uid uuid.UUID, refreshToken []byte) error {
	_, err := r.db.Executor(ctx).Exec(ctx, "INSERT INTO user_sessions(user_id, refresh_token_hash, expires_at) values ($1, $2, $3)", uid, refreshToken, time.Now().UTC().Add(time.Duration(cfg.Cfg.ExpiredRefreshToken)*time.Hour*24))
	if err != nil {
		return fmt.Errorf("repo.newToken: %w", storage.ErrRepo(err))
	}
	return nil
}

func (r *Repo) getSessionByToken(ctx context.Context, refreshToken []byte) (session, error) {
	var s session

	row, err := r.db.Executor(ctx).Query(ctx, "SELECT * FROM user_sessions WHERE refresh_token_hash = $1", refreshToken)
	if err != nil {
		return s, fmt.Errorf("repo.findToken: %w", storage.ErrRepo(err))
	}
	s, err = pgx.CollectExactlyOneRow(row, pgx.RowToStructByName[session])
	if err != nil {
		return s, fmt.Errorf("repo.findToken: %w", storage.ErrRepo(err))
	}
	return s, nil
}

func (r *Repo) findToken(ctx context.Context, refreshToken []byte) (session, error) {
	var s session

	row, err := r.db.Executor(ctx).Query(ctx, "SELECT * FROM user_sessions WHERE refresh_token_hash = $1 AND revoked_at IS NULL ", refreshToken)
	if err != nil {
		return s, fmt.Errorf("repo.findCurrentToken: %w", storage.ErrRepo(err))
	}
	s, err = pgx.CollectExactlyOneRow(row, pgx.RowToStructByName[session])
	if err != nil {
		return s, fmt.Errorf("repo.findCurrentToken: %w", storage.ErrRepo(err))
	}
	return s, nil
}

func (r *Repo) listTokens(ctx context.Context, uid uuid.UUID) ([]session, error) {
	rows, err := r.db.Executor(ctx).Query(ctx, "SELECT * FROM user_sessions WHERE user_id = $1", uid)
	if err != nil {
		return nil, fmt.Errorf("repo.findAllTokens: %w", storage.ErrRepo(err))
	}
	var sessions []session
	sessions, err = pgx.CollectRows(rows, pgx.RowToStructByName[session])
	if err != nil {
		return nil, fmt.Errorf("repo.findAllTokens: %w", storage.ErrRepo(err))
	}
	return sessions, nil
}

func (r *Repo) listCurrentTokens(ctx context.Context, uid uuid.UUID) ([]session, error) {
	rows, err := r.db.Executor(ctx).Query(ctx, "SELECT * FROM user_sessions WHERE user_id = $1  AND revoked_at IS NULL ", uid)
	if err != nil {
		return nil, fmt.Errorf("repo.findAllCurrentTokens: %w", storage.ErrRepo(err))
	}
	var sessions []session
	sessions, err = pgx.CollectRows(rows, pgx.RowToStructByName[session])
	if err != nil {
		return nil, fmt.Errorf("repo.findAllCurrentTokens: %w", storage.ErrRepo(err))
	}
	return sessions, nil
}

func (r *Repo) revokeTokens(ctx context.Context, uid uuid.UUID) error {
	res, err := r.db.Executor(ctx).Exec(ctx, `
		UPDATE user_sessions 	
		SET revoked_at = now() 
		WHERE user_id = $1
		  RETURNING id, user_id, refresh_token_hash, expires_at, revoked_at, created_at`,
		uid)
	if err != nil {
		return fmt.Errorf("repo.revokedToken: %w", storage.ErrRepo(err))
	}
	if res.RowsAffected() == 0 {
		return fmt.Errorf("repo.revokedToken: %w", storage.ErrNotFound)
	}
	return nil
}

func (r *Repo) updateToken(ctx context.Context, refreshToken []byte) (session, error) {
	var s session
	row, err := r.db.Executor(ctx).Query(ctx, `
		UPDATE user_sessions 
		SET expires_at = $1 
		WHERE refresh_token_hash = $2 
		  AND revoked_at IS NULL
		  AND expires_at > now() 
		  AND expires_at - INTERVAL '7 days' < now()
		  RETURNING id, user_id, refresh_token_hash, expires_at, revoked_at, created_at`,
		time.Now().UTC().Add(time.Duration(cfg.Cfg.ExpiredRefreshToken)*time.Hour*24),
		refreshToken)
	if err != nil {
		return s, fmt.Errorf("repo.updateToken: %w", storage.ErrRepo(err))
	}
	s, err = pgx.CollectExactlyOneRow(row, pgx.RowToStructByName[session])
	if err != nil {
		return s, fmt.Errorf("repo.updateToken: %w", storage.ErrRepo(err))
	}
	return s, nil
}

func (r *Repo) deleteAllSessions(ctx context.Context, uid uuid.UUID) error {
	_, err := r.db.Executor(ctx).Exec(ctx, "UPDATE user_sessions SET revoked_at = now() WHERE user_id = $1 AND revoked_at IS NULL", uid)
	if err != nil {
		return fmt.Errorf("repo.deleteAllSessions: %w", storage.ErrRepo(err))
	}
	return nil
}
