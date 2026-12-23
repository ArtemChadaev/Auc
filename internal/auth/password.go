package auth

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"fmt"
	"strings"

	"github.com/ArtemChadaev/Auction/internal/addon/apperr"
	"golang.org/x/crypto/argon2"
)

//TODO: Перелеоать
/*

const (
	saltLength  uint32 = 16
	argonTime   uint32 = 2         // для 19 MiB (или 1 для 46–64 MiB)
	memory      uint32 = 19 * 1024 // 19 MiB; при желании оставь 46*1024 или 64*1024
	parallelism uint8  = 1
	keyLength   uint32 = 32

	maxPasswordBytes    = 128
	maxConcurrentHashes = 4
)

var (
	argonSem = make(chan struct{}, maxConcurrentHashes)

	ErrInvalidPassword    = apperr.NewAppErrorString("invalid password", -4)
	ErrInvalidCredentials = apperr.NewAppErrorString("invalid credentials", -4)
	ErrCorruptedHash      = apperr.NewAppErrorString("corrupted password hash", 8)
)

func createPassword(ctx context.Context, password string) (string, error) {
	if len(password) == 0 || len(password) > maxPasswordBytes {
		return "", fmt.Errorf("userService.createPassword: %w", ErrInvalidPassword)
	}

	salt := make([]byte, saltLength)
	if _, err := rand.Read(salt); err != nil {
		return "", fmt.Errorf("userService.createPassword: %w", apperr.NewAppError(err, 8))
	}

	if err := acquireArgonSlot(ctx); err != nil {
		return "", fmt.Errorf("userService.createPassword: %w", err)
	}
	defer releaseArgonSlot()

	hash := argon2.IDKey([]byte(password), salt, argonTime, memory, parallelism, keyLength)

	b64Salt := base64.RawStdEncoding.EncodeToString(salt)
	b64Hash := base64.RawStdEncoding.EncodeToString(hash)

	return fmt.Sprintf(
		"$argon2id$v=%d$m=%d,t=%d,p=%d$%s$%s",
		argon2.Version, memory, argonTime, parallelism, b64Salt, b64Hash,
	), nil
}

func checkPassword(ctx context.Context, passHash, password string) error {
	if len(password) == 0 || len(password) > maxPasswordBytes {
		return fmt.Errorf("userService.checkPassword: %w", ErrInvalidCredentials)
	}

	parts := strings.Split(passHash, "$")
	if len(parts) != 6 || parts[0] != "" || parts[1] != "argon2id" {
		return fmt.Errorf("userService.checkPassword: %w", ErrCorruptedHash)
	}

	var version int
	if _, err := fmt.Sscanf(parts[2], "v=%d", &version); err != nil || version != argon2.Version {
		return fmt.Errorf("userService.checkPassword: %w", ErrCorruptedHash)
	}

	var (
		mem uint32
		t   uint32
		p   uint8
	)
	if _, err := fmt.Sscanf(parts[3], "m=%d,t=%d,p=%d", &mem, &t, &p); err != nil || mem == 0 || t == 0 || p == 0 {
		return fmt.Errorf("userService.checkPassword: %w", ErrCorruptedHash)
	}

	salt, err := base64.RawStdEncoding.DecodeString(parts[4])
	if err != nil || len(salt) == 0 {
		return fmt.Errorf("userService.checkPassword: %w", ErrCorruptedHash)
	}

	expectedHash, err := base64.RawStdEncoding.DecodeString(parts[5])
	if err != nil || len(expectedHash) == 0 {
		return fmt.Errorf("userService.checkPassword: %w", ErrCorruptedHash)
	}

	if err := acquireArgonSlot(ctx); err != nil {
		return fmt.Errorf("userService.checkPassword: %w", err)
	}
	defer releaseArgonSlot()

	actualHash := argon2.IDKey([]byte(password), salt, t, mem, p, uint32(len(expectedHash)))
	if subtle.ConstantTimeCompare(actualHash, expectedHash) != 1 {
		return fmt.Errorf("userService.checkPassword: %w", ErrInvalidCredentials)
	}
	return nil
}

func acquireArgonSlot(ctx context.Context) error {
	select {
	case argonSem <- struct{}{}:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func releaseArgonSlot() {
	<-argonSem
}
*/

const (
	saltLength  = 16
	argonTime   = 1
	memory      = 64 * 1024
	parallelism = 4
	keyLength   = 32
)

var (
	errInvalidPassword = apperr.NewAppErrorString("invalid password", -4)

	errPassword = apperr.NewAppErrorString("password", 4)
)

func createPassword(password string) (string, error) {
	salt := make([]byte, saltLength)
	_, err := rand.Read(salt)
	if err != nil {
		return "", fmt.Errorf(`userService.createPassword: %w`, apperr.NewAppError(err, 4))
	}
	hash := argon2.IDKey([]byte(password), salt, argonTime, memory, parallelism, keyLength)
	b64Salt := base64.RawStdEncoding.EncodeToString(salt)
	b64PassHash := base64.RawStdEncoding.EncodeToString(hash)
	pass := fmt.Sprintf("$argon2id$v=%d$m=%d,t=%d,p=%d$%s$%s", argon2.Version, memory, argonTime, parallelism, b64Salt, b64PassHash)
	return pass, nil
}

func checkPassword(passHash, password string) error {
	parts := strings.Split(passHash, "$")
	if len(parts) != 6 {
		return fmt.Errorf("userService.checkPassword: %w", errPassword)
	}

	salt, err := base64.RawStdEncoding.DecodeString(parts[4])
	if err != nil {
		return fmt.Errorf("userService.checkPassword: %w", errPassword)
	}
	pass, err := base64.RawStdEncoding.DecodeString(parts[5])
	if err != nil {
		return fmt.Errorf("userService.checkPassword: %w", errPassword)
	}
	passDB := argon2.IDKey([]byte(password), salt, argonTime, memory, parallelism, keyLength)

	if subtle.ConstantTimeCompare(passDB, pass) != 1 {
		return errInvalidPassword
	}
	return nil
}
