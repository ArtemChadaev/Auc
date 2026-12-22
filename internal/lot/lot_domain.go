package lot

import (
	"strings"
	"time"
	"uuid"

	"github.com/ArtemChadaev/Auction/internal/addon/apperr"
)

// publicPhotosBucket публичный базовый URL бакета photosS3.
const publicPhotosBucket = "https://s3.ru1.storage.beget.cloud/d7201f92dc71-auc-photos"

type status string

var (
	draft         status = "draft"
	pendingReview status = "pending_review"
	approved      status = "approved"
	active        status = "active"
	rejected      status = "rejected"
	finished      status = "finished"
	cancelled     status = "cancelled"
)

var (
	errInvalidID               = apperr.NewAppErrorString("invalid lot id", -4)
	errLotNotFound             = apperr.NewAppErrorString("lot not found", -4)
	errLotNotApproved          = apperr.NewAppErrorString("lot must be in approved status to be activated", -4)
	errForbidden               = apperr.NewAppErrorString("forbidden", -4)
	errInvalidReqBody          = apperr.NewAppErrorString("invalid request body", -4)
	errLieder                  = apperr.NewAppErrorString("you are already the leading bidder", -4)
	errAmountSmall             = apperr.NewAppErrorString("bid amount is too small", -4)
	errInsufficientBalance     = apperr.NewAppErrorString("insufficient balance for bid", -4)
	errPhotoUploadLimitReached = apperr.NewAppErrorString("photo upload limit reached: max 30 photos per hour allowed", -4)
)

type lot struct {
	ID           int64       `db:"id" json:"id"`
	SellerID     uuid.UUID   `db:"seller_id" json:"seller_id"`
	ItemID       int64       `db:"item_id" json:"item_id"`
	Status       status      `db:"status" json:"status"`
	WinnerID     *uuid.UUID  `db:"winner_id" json:"winner_id,omitempty"`
	StartAmount  int         `db:"start_amount" json:"start_amount"`
	MinStep      int         `db:"min_step" json:"min_step"`
	FinishAmount *int        `db:"finish_amount" json:"finish_amount,omitempty"`
	Title        string      `db:"title" json:"title"`
	Description  description `db:"description" json:"description"`
	CreatedAt    time.Time   `db:"created_at" json:"created_at"`
	StartedAt    *time.Time  `db:"started_at" json:"started_at,omitempty"`
	EndedAt      *time.Time  `db:"ends_at" json:"ends_at,omitempty"`
	FinishedAt   *time.Time  `db:"finished_at" json:"finished_at,omitempty"`
}

type description struct {
	Tags         *[25]string `json:"tags,omitempty"`
	PhotoURL     *[10]string `json:"photo,omitempty"`
	Images       *[10]string `json:"images,omitempty"`
	Text         *string     `json:"text,omitempty"`
	ShortText    *string     `json:"short_text,omitempty"`
	AutoActivate *bool       `json:"auto_activate,omitempty"`
	DraftUI      *string     `json:"draft_ui,omitempty"`
}

// extractUUID извлекает UUID из переданной строки:
// - если длина ровно 36 или 32 символа, сразу проверяет валидность UUID;
// - если больше 36 символов, ищет в первых 36 символах, затем в последних 36 символах;
// - если больше 32 символов, ищет в первых 32 символах, затем в последних 32 символах;
// - если передан путь/URL, проверяет сегмент после последнего слеша.
func extractUUID(raw string) (string, bool) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return "", false
	}

	// 1. Точное совпадение по длине UUID (36 с дефисами или 32 без дефисов)
	if len(s) == 36 || len(s) == 32 {
		if u, err := uuid.Parse(s); err == nil {
			return u.String(), true
		}
	}

	// 2. Длина больше 36: проверяем первые 36 символов, затем последние 36 символов
	if len(s) > 36 {
		if u, err := uuid.Parse(s[:36]); err == nil {
			return u.String(), true
		}
		if u, err := uuid.Parse(s[len(s)-36:]); err == nil {
			return u.String(), true
		}
	}

	// 3. Длина больше 32: проверяем первые 32 символа, затем последние 32 символа
	if len(s) > 32 {
		if u, err := uuid.Parse(s[:32]); err == nil {
			return u.String(), true
		}
		if u, err := uuid.Parse(s[len(s)-32:]); err == nil {
			return u.String(), true
		}
	}

	// 4. Если в строке есть слеши (URL или путь)
	if idx := strings.LastIndex(s, "/"); idx != -1 && idx < len(s)-1 {
		part := s[idx+1:]
		if u, ok := extractUUID(part); ok {
			return u, true
		}
	}

	return "", false
}

type bid struct {
	ID        int64     `db:"id" json:"-"`
	LotID     int64     `db:"lot_id" json:"lot_id"`
	UserID    uuid.UUID `db:"user_id" json:"user_id"`
	Amount    int       `db:"amount" json:"amount"`
	CreatedAt time.Time `db:"created_at" json:"created_at"`
}
