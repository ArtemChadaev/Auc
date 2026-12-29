package auth

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"sync/atomic"
	"time"

	"github.com/ArtemChadaev/Auction/internal/addon/apperr"
	"golang.org/x/crypto/argon2"
)

const (
	saltLength  = 16
	argonTime   = 2
	memory      = 19 * 1024
	parallelism = 1
	keyLength   = 32

	maxPasswordBytes    = 128
	maxConcurrentHashes = 2
)

var (
	errCorruptedHash = apperr.NewAppErrorString("Corrupted password hash", 8)

	//TODO: Можно сделать структурой и передавать
	argonSum        = make(chan struct{}, maxConcurrentHashes) // размер одновременных задач
	argonWaiting    atomic.Int64                               // Количество ждущих проверку пароля
	maxArgonWaiting atomic.Int64                               // Максимальное количество ждущих
	argonDone       atomic.Int64                               // Количество отмененных операций
)

// queue ставит задачи пароля в очередь при большом излишке, логирует, используется с defer exitQueue()
func queue(ctx context.Context) error {
	// Проверяем если есть место то сразу же и выполняем проверку
	select {
	case argonSum <- struct{}{}:
		return nil
	default:
	}

	// Если места нет, пишем что ждём
	aWaiting := argonWaiting.Add(1)
	defer argonWaiting.Add(-1)

	// Перезаписываем максимум ждущих
	for {
		m := maxArgonWaiting.Load()
		if aWaiting <= m {
			break
		}
		if maxArgonWaiting.CompareAndSwap(m, aWaiting) {
			break
		}
	}

	// И ждём пока освободится место, или выход по контексту
	select {
	case argonSum <- struct{}{}:
		return nil
	case <-ctx.Done():
		if errors.Is(ctx.Err(), context.DeadlineExceeded) {
			argonDone.Add(1)
		}
		return fmt.Errorf("password: queue: %w", ctx.Err())
	}
}

// exitQueue освобождает очередь
func exitQueue() {
	<-argonSum
}

// ReportResetArgonDone логирует argonDone и maxArgonWaiting с обнулением
// первый лог начинается через firstLog и после каждые 24 часа
func ReportResetArgonDone(ctx context.Context, firstLog time.Duration) {
	report := func() {
		slog.Info("password", slog.Int64("argonDone", argonDone.Swap(0)), slog.Int64("maxArgonWaiting", maxArgonWaiting.Swap(0)))
		return
	}

	t := time.NewTimer(firstLog)
	select {
	case <-ctx.Done():
		return
	case <-t.C:
		report()
	}

	timer := time.NewTicker(24 * time.Hour)
	defer timer.Stop()

	for {
		select {
		case <-ctx.Done():
			report()
			return
		case <-timer.C:
			report()
		}
	}

}

// checkLen проверка только размера, для verifyPassword
func checkLen(p string) error {
	if len(p) < 8 || len(p) > maxPasswordBytes {
		return apperr.NewAppErrorString("password length must be between 0 and 128", -4)
	}
	return nil
}

// check проверка что пароль подходит под все нынешние условия
func check(p string) error {
	if err := checkLen(p); err != nil {
		return err
	}
	// Проверка на нужные символы
	for _, r := range p {
		if r < 33 || r > 126 {
			return apperr.NewAppErrorString("ASCII", -4)
		}
	}
	return nil
}

// createPassword смотрим пароль и если он подходит под все условия, возвращает зашифрованный пароль
func createPassword(ctx context.Context, p string) (string, error) {
	if err := check(p); err != nil {
		return "", err
	}

	if err := queue(ctx); err != nil {
		return "", err
	}
	defer exitQueue()

	salt := make([]byte, saltLength)
	_, err := rand.Read(salt)
	if err != nil {
		return "", fmt.Errorf(`password: %w`, apperr.NewAppError(err, 4))
	}

	hash := argon2.IDKey([]byte(p), salt, argonTime, memory, parallelism, keyLength)

	b64Salt := base64.RawStdEncoding.EncodeToString(salt)
	b64PassHash := base64.RawStdEncoding.EncodeToString(hash)

	pass := fmt.Sprintf("$argon2id$v=%d$m=%d,t=%d,p=%d$%s$%s",
		argon2.Version, memory, argonTime, parallelism, b64Salt, b64PassHash)
	return pass, nil
}

// verifyPassword проверка что входящий пароль до 129 символов и соответствует хешу
func verifyPassword(ctx context.Context, pHash, password string) (bool, error) {
	if err := checkLen(password); err != nil {
		return false, err
	}

	if err := queue(ctx); err != nil {
		return false, err
	}
	defer exitQueue()

	parts := strings.Split(pHash, "$")
	if len(parts) != 6 || parts[0] != "" || parts[1] != "argon2id" {
		return false, fmt.Errorf("password: %w", errCorruptedHash)
	}

	var version int
	if _, err := fmt.Sscanf(parts[2], "v=%d", &version); err != nil || version != argon2.Version {
		return false, fmt.Errorf("password: %w", errCorruptedHash)
	}

	var (
		mem uint32
		t   uint32
		p   uint8
	)
	if _, err := fmt.Sscanf(parts[3], "m=%d,t=%d,p=%d", &mem, &t, &p); err != nil || mem == 0 || t == 0 || p == 0 {
		return false, fmt.Errorf("password: %w", errCorruptedHash)
	}

	salt, err := base64.RawStdEncoding.DecodeString(parts[4])
	if err != nil || len(salt) == 0 {
		return false, fmt.Errorf("password.checkPassword: %w", errCorruptedHash)
	}

	expectedHash, err := base64.RawStdEncoding.DecodeString(parts[5])
	if err != nil || len(expectedHash) == 0 {
		return false, fmt.Errorf("password.checkPassword: %w", errCorruptedHash)
	}

	actualHash := argon2.IDKey([]byte(password), salt, t, mem, p, uint32(len(expectedHash)))

	if subtle.ConstantTimeCompare(actualHash, expectedHash) != 1 {
		return false, nil
	}
	return true, nil
}
