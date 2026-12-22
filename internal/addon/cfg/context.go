package cfg

import (
	"context"
	"fmt"
	"uuid"

	"github.com/ArtemChadaev/Auction/internal/addon/apperr"
)

type contextKey string

var (
	// UID уникальный идентификатор uuid пользователя в контексте
	UID contextKey = "id"
	// Email пользователя в контексте
	Email contextKey = "email"
	// IP пользователя в контексте
	IP contextKey = "ip"
	// Path URL или Endpoint сам путь запроса пользователя в контексте
	Path contextKey = "path"
	// Role пользователя (админ или обычный) в контексте
	Role contextKey = "role"
)

// GetUID получить UID из контекста
func GetUID(ctx context.Context) (uuid.UUID, error) {
	if uid, ok := ctx.Value(UID).(uuid.UUID); ok {
		return uid, nil
	}
	return uuid.Nil(), fmt.Errorf("context.GetUID: %w", apperr.NewAppErrorString("not found in context", -4))
}
