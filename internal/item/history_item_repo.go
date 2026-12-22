package item

import (
	"context"
	"fmt"
	"uuid"

	"github.com/ArtemChadaev/Auction/internal/addon/storage"
)

func (r *Repo) newHistory(ctx context.Context, itemID int64, oldUser, newUser uuid.UUID, lotID *int64, description *string) error {
	if lotID == nil && description == nil || oldUser == newUser {
		return fmt.Errorf("historyItemRepo.newHistory: %w", storage.ErrCheckViolation)
	}
	_, err := r.db.Exec(ctx, "Insert into history_item values(default, $1, $2, $3, default, $4, $5)", itemID, oldUser, newUser, lotID, description)
	if err != nil {
		return fmt.Errorf("historyItemRepo.newHistory: %w", storage.ErrRepo(err))
	}
	return nil
}
