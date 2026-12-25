package auth

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/ArtemChadaev/Auction/internal/addon/apperr"
)

func TestCreatePassword(t *testing.T) {
	tests := []struct {
		name string
		ok   bool
	}{
		{"afwa@asd214!$%@#&%@#", true},
		{"012345678901234567890123456789012345678901234567890123456789012345678901234567890123456789012345678901234567890123456789012345678", false},
		{"vreialsenrjugaersp;iolu223it42;ln2nt43iu6754tyefr6754efdyhtbrnj3777754edfb6752ftr;liuEFSJIOvreialsenrjugaersp;iolu223it42;ln2nt43iu6754tyefr6754efdyhtbrnj3777754edfb6752ftr;liuEFSJIO", false},
		{"ENWSFOP:I#{J(IOD#JJJJJJJ9", true},
		{"–—–—£Nä235", false},
		{"ыупа21412", false},
		{"Xçe34533", false},
		{"12345 678", false},
		{"12345678 ", false},
		{" 12345678", false},
		{"~~~~~~~~", true},
		{"⌂⌂⌂⌂⌂⌂⌂⌂", false},
		{"", false},
		{"1234567", false},
	}
	for i, test := range tests {
		t.Run(fmt.Sprintf("TestCreatePassword: %d, pass: %v", i, test.name), func(t *testing.T) {
			t.Parallel()
			ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
			defer cancel()
			passHash, err := createPassword(ctx, test.name)
			if err != nil {
				if appErr, ok := errors.AsType[*apperr.AppError](err); ok {
					if appErr.Level > -4 {
						t.Fatalf("createPassword: appErr: %v", appErr)
					}
					if test.ok {
						t.Fatalf("createPassword: appErr: %v", appErr)
					}

					return

				}

				t.Fatalf("createPassword: err: %v", err)
			}
			if !test.ok {
				t.Fatalf("где ошибка!? %v", test.name)
			}
			ok, err := verifyPassword(ctx, passHash, test.name)
			if err != nil || !ok {
				t.Fatalf("createPassword: err: %v, ok: %t", err, ok)
			}
		})
	}
}

//func TestCreatePasswordTimeout(t *testing.T) {
//	ctx, cancel := context.WithTimeout(context.Background(), 1)
//	defer cancel()
//	//TODO: поднять горутин 100 и посмотреть чтобы вышли ~95
//	_, err := createPassword()
//}
