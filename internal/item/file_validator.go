package item

import (
	"io"

	"github.com/ArtemChadaev/Auction/internal/addon/mimetype"
	gvmimetype "github.com/gabriel-vasile/mimetype"
)

var (
	errInvalidExtension = mimetype.ErrInvalidExtension
	errUnsupportedType  = mimetype.ErrUnsupportedType
	errFileSizeExceeded = mimetype.ErrFileSizeExceeded
)

func validateSample(r io.Reader, filename string, fileSize int64) (mimetype.ItemType, *gvmimetype.MIME, error) {
	t, m, err := mimetype.ValidateSample(r, filename, fileSize)
	return t, m, err
}
