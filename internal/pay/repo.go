package pay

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

func (r *Repo) changeBalance(ctx context.Context, uid uuid.UUID, changeBalance int) (int, error) {
	var newBalance int
	row := r.db.Executor(ctx).QueryRow(ctx, "UPDATE users SET balance = balance + $1 WHERE id = $2  RETURNING balance", changeBalance, uid)
	if err := row.Scan(&newBalance); err != nil {
		return 0, fmt.Errorf("repo.changeBalance: %w", storage.ErrRepo(err))
	}
	return newBalance, nil
}

func (r *Repo) createLedgerEntry(ctx context.Context, uid uuid.UUID, amount, balanceAfter int, entryType string, lotID *int64) error {
	_, err := r.db.Executor(ctx).Exec(ctx, `
		INSERT INTO ledger_entries (user_id, amount, balance_after, type, lot_id)
		VALUES ($1, $2, $3, $4, $5)`,
		uid, amount, balanceAfter, entryType, lotID)
	if err != nil {
		return fmt.Errorf("repo.createLedgerEntry: %w", storage.ErrRepo(err))
	}
	return nil
}

func (r *Repo) getLedgerEntries(ctx context.Context, uid uuid.UUID) ([]ledgerEntry, error) {
	rows, err := r.db.Executor(ctx).Query(ctx, `
		SELECT id, user_id, amount, balance_after, type, lot_id, created_at
		FROM ledger_entries
		WHERE user_id = $1
		ORDER BY created_at DESC, id DESC
		LIMIT 100`, uid)
	if err != nil {
		return nil, fmt.Errorf("repo.getLedgerEntries: %w", storage.ErrRepo(err))
	}

	entries, err := pgx.CollectRows(rows, pgx.RowToStructByName[ledgerEntry])
	if err != nil {
		return nil, fmt.Errorf("repo.getLedgerEntries: %w", storage.ErrRepo(err))
	}
	return entries, nil
}
