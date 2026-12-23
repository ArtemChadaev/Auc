package pay

import (
	"time"
	"uuid"

	"github.com/ArtemChadaev/Auction/internal/addon/apperr"
)

var (
	errInsufficientBalance  = apperr.NewAppErrorString("insufficient balance", -4)
	errSameUser             = apperr.NewAppErrorString("sender and receiver must be different users", -4)
	errInvalidAmount        = apperr.NewAppErrorString("amount must be non-zero", -4)
	errFreeCoinLimitReached = apperr.NewAppErrorString("free coins limit reached: only once per day allowed", -4)
)

type ledgerEntry struct {
	ID           int64     `db:"id" json:"id"`
	UserID       uuid.UUID `db:"user_id" json:"user_id"`
	Amount       int64     `db:"amount" json:"amount"`
	BalanceAfter int64     `db:"balance_after" json:"balance_after"`
	Type         string    `db:"type" json:"type"`
	LotID        *int64    `db:"lot_id" json:"lot_id,omitempty"`
	CreatedAt    time.Time `db:"created_at" json:"created_at"`
}
