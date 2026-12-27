package auth

import (
	"time"
	"uuid"

	"github.com/ArtemChadaev/Auction/internal/addon/apperr"
)

var (
	errUserDeleted    = apperr.NewAppErrorString("user account is deleted", -4)
	errSessionRevoked = apperr.NewAppErrorString("session is revoked", -4)
	errLogin          = apperr.NewAppErrorString("login failed", -4)
)

type session struct {
	ID        int64      `db:"id" json:"refresh_id"`
	UserID    uuid.UUID  `db:"user_id" json:"-"`
	TokenHash []byte     `db:"refresh_token_hash" json:"-"`
	CreatedAt time.Time  `db:"created_at" json:"created_at"`
	ExpiresAt time.Time  `db:"expires_at" json:"expires_at"`
	RevokedAt *time.Time `db:"revoked_at" json:"revoked_at"`
}

type tokenResponds struct {
	AccessToken  string  `json:"access_token"`
	RefreshToken string  `json:"-"`
	Session      session `json:"refresh_session"`
}
