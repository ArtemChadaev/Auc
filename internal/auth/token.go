package auth

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"time"
	"uuid"

	"github.com/ArtemChadaev/Auction/internal/addon/apperr"
	"github.com/ArtemChadaev/Auction/internal/addon/cfg"
	"github.com/golang-jwt/jwt/v5"
)

type tokens struct {
	accessToken  string
	refreshToken string
}

func generateAccessToken(uid uuid.UUID, role string) (string, error) {
	now := time.Now()
	claims := jwt.MapClaims{
		"exp":  now.Add(time.Minute * time.Duration(cfg.Cfg.ExpiredAccessToken)).Unix(),
		"iat":  now.Unix(),
		"uuid": uid.String(),
		"role": role,
	}

	token := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)

	accessToken, err := token.SignedString([]byte(cfg.Cfg.JwtSecret))
	if err != nil {
		return "", fmt.Errorf("token.generateAccessToken: %w", apperr.NewAppError(err, 4))
	}
	return accessToken, nil
}

func keyFunc() jwt.Keyfunc {
	return func(_ *jwt.Token) (any, error) { return []byte(cfg.Cfg.JwtSecret), nil }
}

func createTokens(uid uuid.UUID, role string) (tokens, error) {
	var tokens tokens
	var err error
	tokens.accessToken, err = generateAccessToken(uid, role)
	if err != nil {
		return tokens, fmt.Errorf("user.createTokens: %w", err)
	}
	rt := make([]byte, 32)
	if _, err = rand.Read(rt); err != nil {
		return tokens, fmt.Errorf("user.createTokens: %w", apperr.NewAppError(err, 4))
	}
	tokens.refreshToken = hex.EncodeToString(rt)
	return tokens, nil
}

// VerifyAccessToken проверяет на валидность и возвращает uid, роль пользователя и ошибку
func VerifyAccessToken(accessToken string) (uuid.UUID, string, error) {
	token, err := jwt.Parse(
		accessToken,
		keyFunc(),
		jwt.WithValidMethods([]string{jwt.SigningMethodHS256.Name}),
		jwt.WithExpirationRequired(),
	)

	errInvalidToken := apperr.NewAppErrorString("invalid token", -4)

	if err != nil {
		return uuid.Nil(), "", fmt.Errorf("user.VerifyAccessToken: %w", errInvalidToken)
	}
	if !token.Valid {
		return uuid.Nil(), "", fmt.Errorf("user.VerifyAccessToken: %w", errInvalidToken)
	}
	claims, ok := token.Claims.(jwt.MapClaims)
	if !ok {
		return uuid.Nil(), "", fmt.Errorf("user.VerifyAccessToken: %w", errInvalidToken)
	}
	uidStr, ok := claims["uuid"].(string)
	if !ok {
		return uuid.Nil(), "", fmt.Errorf("user.VerifyAccessToken: %w", errInvalidToken)
	}
	uid, err := uuid.Parse(uidStr)
	if err != nil {
		return uuid.Nil(), "", fmt.Errorf("user.VerifyAccessToken: %w", apperr.NewAppError(err, 4))
	}
	role, ok := claims["role"].(string)
	if !ok {
		return uuid.Nil(), "", fmt.Errorf("user.VerifyAccessToken: %w", errInvalidToken)
	}
	return uid, role, nil
}
