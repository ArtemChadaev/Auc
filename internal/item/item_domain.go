package item

import (
	"time"
	"uuid"

	"github.com/ArtemChadaev/Auction/internal/addon/apperr"
)

var (
	errUserAlreadyUploading = apperr.NewAppErrorString("user already has an active upload", -4)
	errUploadNotFound       = apperr.NewAppErrorString("upload not found or expired", -4)
	errForbidden            = apperr.NewAppErrorString("forbidden", -4)
	errFileSizeMismatch     = apperr.NewAppErrorString("file size mismatch", -4)
	errHashMismatch         = apperr.NewAppErrorString("file hash mismatch", -4)
	errDownloadLimitReached = apperr.NewAppErrorString("download limit reached: daily limit exceeded", -4)
	errUploadLimitReached   = apperr.NewAppErrorString("upload limit reached: daily limit exceeded", -4)
	errHashAlreadyExists    = apperr.NewAppErrorString("hash already exists", -4)
	errCancelLimitReached   = apperr.NewAppErrorString("cancel limit reached: maximum 3 cancellations per hour allowed", -4)
)

// item основной предмет лота
type item struct {
	ID        int64     `db:"id" json:"id"`
	CreatorID uuid.UUID `db:"creator_id" json:"creator_id"`
	OwnerID   uuid.UUID `db:"owner_id" json:"owner_id"`
	S3ID      uuid.UUID `db:"s3_id" json:"-"`
	CreatedAt time.Time `db:"created_at" json:"created_at"`
}
