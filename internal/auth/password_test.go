package auth

import (
	"context"
	"errors"
	"sync"
	"testing"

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
	for _, test := range tests {
		passHash, err := createPassword(t.Context(), test.name)
		if err != nil {
			if appErr, ok := errors.AsType[*apperr.AppError](err); ok {
				if appErr.Level > -4 {
					t.Errorf("createPassword: appErr: %v", appErr)
					continue
				}
				if test.ok {
					t.Errorf("createPassword: appErr: %v", appErr)
					continue
				}

				return

			}
			t.Errorf("createPassword: err: %v", err)
			continue
		}
		if !test.ok {
			t.Errorf("где ошибка!? %v", test.name)
			continue
		}
		ok, err := verifyPassword(t.Context(), passHash, test.name)
		if err != nil || !ok {
			t.Errorf("createPassword: err: %v, ok: %t", err, ok)
		}
	}
}

// TestCreatePasswordTimeout проверяет что при выходе приложения всё спокойно закроется по контексту или доделает
func TestCreatePasswordTimeout(t *testing.T) {
	// Создаю правильный пароль
	pass := "Pass@@word@@"
	passHash, err := createPassword(t.Context(), pass)
	if err != nil {
		t.Fatalf("createPassword: err: %v", err)
	}

	var wg sync.WaitGroup

	// Делаяю сразу проосроченный контекст
	ctx, cancel := context.WithTimeout(t.Context(), 0)
	defer cancel()

	//запускаю 200 горутин с просроченным контекстом
	for range 100 {
		wg.Go(func() {
			_, err := createPassword(ctx, pass)
			if err != nil && !errors.Is(err, context.DeadlineExceeded) {
				t.Errorf("createPassword: err: %v", err)
			}
			return
		})
		wg.Go(func() {
			_, err := verifyPassword(ctx, passHash, pass)
			if err != nil && !errors.Is(err, context.DeadlineExceeded) {
				t.Errorf("createPassword: err: %v", err)
			}
			return
		})
	}

	wg.Wait()

	// Проверяю сколько из них завершились по контексту
	if argonDone.Load() < 190 || argonWaiting.Load() > 0 {
		t.Fatalf("Вышли по контексту: %v, ждущих: %v, максимум ждущих: %v", argonDone.Load(), argonWaiting.Load(), maxArgonWaiting.Load())
	}
	t.Logf("Вышли по контексту: %v, максимум ждущих: %v", argonDone.Load(), maxArgonWaiting.Load())
}

// Тест скорости создания пароля одного (пароль берётся длинной 16 символов, как средний вариант)
func BenchmarkCreatePassword(b *testing.B) {
	b.ReportAllocs()
	for b.Loop() {
		if _, err := createPassword(b.Context(), "123456@@abcdef@@"); err != nil {
			b.Fatalf("createPassword: err: %v", err)
		}
	}
}

// Тест скорости проверки пароля одного (пароль берётся длинной 16 символов, как средний вариант)
func BenchmarkVerifyPassword(b *testing.B) {
	pass := "123456@@abcdef@@"
	passHash, err := createPassword(b.Context(), "123456@@abcdef@@")
	if err != nil {
		b.Fatalf("createPassword: err: %v", err)
	}

	b.ReportAllocs()
	for b.Loop() {
		if ok, err := verifyPassword(b.Context(), passHash, pass); err != nil || !ok {
			b.Fatalf("createPassword: err: %v", err)
		}
	}
}
