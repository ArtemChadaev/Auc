package cfg

import (
	"context"
	"fmt"
	"uuid"

	"github.com/ArtemChadaev/Auction/internal/addon/apperr"
)

type contextKey string

var (
	// CtxKeyUID уникальный идентификатор uuid пользователя в контексте
	CtxKeyUID contextKey = "uid"
	// CtxKeyEmail пользователя в контексте
	CtxKeyEmail contextKey = "email"
	// CtxKeyIP пользователя в контексте
	CtxKeyIP contextKey = "ip"
	// CtxKeyPath URL или Endpoint сам путь запроса пользователя в контексте
	CtxKeyPath contextKey = "path"
	// CtxKeyRole пользователя (админ или обычный) в контексте
	CtxKeyRole contextKey = "role"
)

// GetUID получить CtxKeyUID из контекста
func GetUID(ctx context.Context) (uuid.UUID, error) {
	if uid, ok := ctx.Value(CtxKeyUID).(uuid.UUID); ok {
		return uid, nil
	}
	return uuid.Nil(), fmt.Errorf("context.GetUID: %w", apperr.NewAppErrorString("not found in context", -4))
}
