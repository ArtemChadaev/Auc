package user

import (
	"time"
	"uuid"

	"github.com/ArtemChadaev/Auction/internal/addon/cfg"
)

// User основной пользователь аукционна
type User struct {
	ID           uuid.UUID  `db:"id" json:"id"`
	PasswordHash string     `db:"password_hash" json:"-"`
	Name         string     `db:"name" json:"name"`
	Email        string     `db:"email" json:"email"`
	DeletedAt    *time.Time `db:"deleted_at" json:"deleted_at,omitempty"`
	Balance      int64      `db:"balance" json:"balance"`
	Hold         int64      `db:"hold" json:"hold"`
	CreatedAt    time.Time  `db:"created_at" json:"created_at"`
	Role         cfg.Role   `db:"role" json:"-"`
}
