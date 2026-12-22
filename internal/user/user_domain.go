package user

import (
	"time"
	"uuid"

	"github.com/ArtemChadaev/Auction/internal/addon/apperr"
)

var (
	errUserDeleted          = apperr.NewAppErrorString("user account is deleted", -4)
	errSessionRevoked       = apperr.NewAppErrorString("session is revoked", -4)
	errInvalidImage         = apperr.NewAppErrorString("invalid image data", -4)
	errFreeCoinLimitReached = apperr.NewAppErrorString("free coins limit reached: only once per day allowed", -4)
	errInsufficientBalance  = apperr.NewAppErrorString("insufficient balance", -4)
	errSameUser             = apperr.NewAppErrorString("sender and receiver must be different users", -4)
	errInvalidAmount        = apperr.NewAppErrorString("amount must be non-zero", -4)
)

// User основной пользователь аукционна
type User struct {
	ID        uuid.UUID  `db:"id" json:"id"`
	Name      string     `db:"name" json:"name"`
	AvatarID  *uuid.UUID `db:"avatar_id" json:"avatar_id,omitempty"`
	Email     string     `db:"email" json:"email"`
	DeletedAt *time.Time `db:"deleted_at" json:"deleted_at,omitempty"`
	Balance   int        `db:"balance" json:"balance"`
	Hold      int        `db:"hold" json:"hold"`
	CreatedAt time.Time  `db:"created_at" json:"created_at"`
	Role      string     `db:"role" json:"-"`
}

type device struct {
	OS      string `json:"os"`
	Browser string `json:"browser"`
}

type session struct {
	ID        int64      `db:"id" json:"refresh_id"`
	UserID    uuid.UUID  `db:"user_id" json:"-"`
	TokenHash []byte     `db:"refresh_token_hash" json:"-"`
	CreatedAt time.Time  `db:"created_at" json:"created_at"`
	ExpiresAt time.Time  `db:"expires_at" json:"expires_at"`
	RevokedAt *time.Time `db:"revoked_at" json:"revoked_at"`
	Device    device     `db:"device" json:"device"`
}

type tokenResponds struct {
	AccessToken  string  `json:"access_token"`
	RefreshToken string  `json:"-"`
	Session      session `json:"refresh_session"`
}

type ledgerEntry struct {
	ID           int64     `db:"id" json:"id"`
	UserID       uuid.UUID `db:"user_id" json:"user_id"`
	Amount       int       `db:"amount" json:"amount"`
	BalanceAfter int       `db:"balance_after" json:"balance_after"`
	Type         string    `db:"type" json:"type"`
	LotID        *int64    `db:"lot_id" json:"lot_id,omitempty"`
	CreatedAt    time.Time `db:"created_at" json:"created_at"`
}
