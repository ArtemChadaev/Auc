package item

import (
	"context"
	"encoding/json"
	"fmt"
	"uuid"

	mimetype "github.com/ArtemChadaev/Auction/internal/addon/mimeType"
	"github.com/ArtemChadaev/Auction/internal/addon/storage"
	"github.com/jackc/pgx/v5"
)

type Repo struct {
	db storage.DBTX
}

func NewRepo(db storage.DBTX) *Repo {
	return &Repo{db: db}
}

func (r *Repo) withTx(tx storage.DBTX) *Repo {
	return &Repo{db: tx}
}

func (r *Repo) createS3(ctx context.Context, id uuid.UUID, hash string) error {
	_, err := r.db.Exec(ctx, "INSERT INTO s3 (id, hash) VALUES ($1, $2)", id, hash)
	if err != nil {
		return fmt.Errorf("itemRepo.createS3: %w", storage.ErrRepo(err))
	}
	return nil
}

func (r *Repo) createItem(ctx context.Context, uid uuid.UUID, s3ID uuid.UUID, iType mimetype.ItemType, metadata json.RawMessage) (Item, error) {
	var item Item
	row := r.db.QueryRow(ctx, `
		INSERT INTO items (creator_id, owner_id, s3_id, type, metadata) 
		VALUES ($1, $1, $2, $3, $4) 
		RETURNING id, creator_id, owner_id, s3_id, type, metadata, created_at
	`, uid, s3ID, iType, metadata)

	err := row.Scan(&item.ID, &item.CreatorID, &item.OwnerID, &item.S3ID, &item.Type, &item.MetaData, &item.CreatedAt)
	if err != nil {
		return item, fmt.Errorf("itemRepo.createItem: %w", storage.ErrRepo(err))
	}
	return item, nil
}

func (r *Repo) getOwner(ctx context.Context, id int64) (uuid.UUID, error) {
	var uid uuid.UUID
	row := r.db.QueryRow(ctx, "SELECT owner_id FROM items WHERE id = $1", id)
	err := row.Scan(&uid)
	if err != nil {
		return uid, fmt.Errorf("itemRepo.getOwner: %w", storage.ErrRepo(err))
	}
	return uid, nil
}

func (r *Repo) getOwnerForUpdate(ctx context.Context, id int64) (uuid.UUID, error) {
	var uid uuid.UUID
	row := r.db.QueryRow(ctx, "SELECT owner_id FROM items WHERE id = $1 FOR UPDATE", id)
	err := row.Scan(&uid)
	if err != nil {
		return uid, fmt.Errorf("itemRepo.getOwnerForUpdate: %w", storage.ErrRepo(err))
	}
	return uid, nil
}

func (r *Repo) newOwner(ctx context.Context, uid uuid.UUID, id int64) error {
	res, err := r.db.Exec(ctx, "UPDATE items SET owner_id = $1 WHERE id = $2", uid, id)
	if err != nil {
		return fmt.Errorf("itemRepo.newOwner: %w", storage.ErrRepo(err))
	}
	if res.RowsAffected() == 0 {
		return fmt.Errorf("itemRepo.newOwner: %w", storage.ErrNotFound)
	}
	return nil
}

func (r *Repo) getItem(ctx context.Context, id int64) (Item, error) {
	var item Item
	row, err := r.db.Query(ctx, "SELECT * FROM items WHERE id = $1", id)
	if err != nil {
		return item, fmt.Errorf("itemRepo.getItem: %w", storage.ErrRepo(err))
	}
	item, err = pgx.CollectExactlyOneRow(row, pgx.RowToStructByName[Item])
	if err != nil {
		return item, fmt.Errorf("itemRepo.getItem: %w", storage.ErrRepo(err))
	}
	return item, nil
}

// getItemsByOwner возвращает все предметы, принадлежащие указанному пользователю, отсортированные по дате создания
func (r *Repo) getItemsByOwner(ctx context.Context, ownerID uuid.UUID) ([]Item, error) {
	rows, err := r.db.Query(ctx, "SELECT id, creator_id, owner_id, s3_id, type, metadata, created_at FROM items WHERE owner_id = $1 ORDER BY created_at DESC", ownerID)
	if err != nil {
		return nil, fmt.Errorf("itemRepo.getItemsByOwner: %w", storage.ErrRepo(err))
	}
	defer rows.Close()

	items, err := pgx.CollectRows(rows, pgx.RowToStructByName[Item])
	if err != nil {
		return nil, fmt.Errorf("itemRepo.getItemsByOwner: %w", storage.ErrRepo(err))
	}
	if items == nil {
		items = []Item{}
	}
	return items, nil
}

func (r *Repo) delete(ctx context.Context, id int64) error {
	_, err := r.db.Exec(ctx, "DELETE FROM items WHERE id = $1", id)
	if err != nil {
		return fmt.Errorf("itemRepo.delete: %w", storage.ErrRepo(err))
	}
	return nil
}

// hasHash проверяет, существует ли уже данный хеш в таблице s3
func (r *Repo) hasHash(ctx context.Context, hash string) (bool, error) {
	var exists bool
	err := r.db.QueryRow(ctx, "SELECT EXISTS(SELECT 1 FROM s3 WHERE hash = $1)", hash).Scan(&exists)
	if err != nil {
		return false, fmt.Errorf("itemRepo.hasHash: %w", storage.ErrRepo(err))
	}
	return exists, nil
}

// deleteDraftAndApprovedLots удаляет все лоты продавца по указанному предмету со статусом draft и approved
func (r *Repo) deleteDraftAndApprovedLots(ctx context.Context, sellerID uuid.UUID, itemID int64) error {
	_, err := r.db.Exec(ctx, "DELETE FROM lots WHERE seller_id = $1 AND item_id = $2 AND status IN ('draft', 'approved')", sellerID, itemID)
	if err != nil {
		return fmt.Errorf("itemRepo.deleteDraftAndApprovedLots: %w", storage.ErrRepo(err))
	}
	return nil
}
