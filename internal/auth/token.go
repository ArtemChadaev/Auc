package auth

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"strings"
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

type TokenManager struct {
	jwtSecret []byte
	accessTTL time.Duration
}

func NewTokenManager(jwtSecret string, accessTTL time.Duration) *TokenManager {
	return &TokenManager{
		jwtSecret: []byte(jwtSecret),
		accessTTL: accessTTL,
	}
}

func (m *TokenManager) generateAccessToken(uid uuid.UUID, role cfg.Role) (string, error) {
	now := time.Now()
	claims := jwt.MapClaims{
		"exp":  now.Add(m.accessTTL).Unix(),
		"iat":  now.Unix(),
		"uuid": uid.String(),
		"role": role,
	}

	token := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)

	accessToken, err := token.SignedString(m.jwtSecret)
	if err != nil {
		return "", fmt.Errorf("token.generateAccessToken: %w", apperr.NewAppError(err, 4))
	}
	return accessToken, nil
}

func (m *TokenManager) createTokens(uid uuid.UUID, role cfg.Role) (tokens, error) {
	var tokens tokens
	var err error
	tokens.accessToken, err = m.generateAccessToken(uid, role)
	if err != nil {
		return tokens, fmt.Errorf("token.createTokens: %w", err)
	}
	rt := make([]byte, 32)
	if _, err = rand.Read(rt); err != nil {
		return tokens, fmt.Errorf("token.createTokens: %w", apperr.NewAppError(err, 4))
	}
	tokens.refreshToken = hex.EncodeToString(rt)
	return tokens, nil
}

// ErrToken ошибка в создании токена или он скромпоментирован
var ErrToken = apperr.NewAppErrorString("token error", 4)

// VerifyAccessToken проверяет на валидность и возвращает uid, роль пользователя и ошибку
func (m *TokenManager) VerifyAccessToken(accessToken string) (uuid.UUID, cfg.Role, error) {
	errInvalidToken := apperr.NewAppErrorString("invalid token", -4)

	if strings.ContainsAny(accessToken, "\r\n") {
		return uuid.Nil(), "", fmt.Errorf("token.VerifyAccessToken: %w", errInvalidToken)
	}

	token, err := jwt.Parse(
		accessToken,
		func(_ *jwt.Token) (any, error) { return m.jwtSecret, nil },
		jwt.WithValidMethods([]string{jwt.SigningMethodHS256.Name}),
		jwt.WithExpirationRequired(),
	)

	if err != nil {
		return uuid.Nil(), "", fmt.Errorf("token.VerifyAccessToken: %w", errInvalidToken)
	}
	if !token.Valid {
		return uuid.Nil(), "", fmt.Errorf("token.VerifyAccessToken: %w", errInvalidToken)
	}
	claims, ok := token.Claims.(jwt.MapClaims)
	if !ok {
		return uuid.Nil(), "", fmt.Errorf("token.VerifyAccessToken: %w", ErrToken)
	}
	uidStr, ok := claims["uuid"].(string)
	if !ok {
		return uuid.Nil(), "", fmt.Errorf("token.VerifyAccessToken: %w", ErrToken)
	}
	uid, err := uuid.Parse(uidStr)
	if err != nil || uid == uuid.Nil() {
		return uuid.Nil(), "", fmt.Errorf("token.VerifyAccessToken: %w", ErrToken)
	}
	rawRole, ok := claims["role"].(string)
	if !ok {
		return uuid.Nil(), "", fmt.Errorf("token.VerifyAccessToken: %w", ErrToken)
	}
	role := cfg.Role(rawRole)
	if !role.IsValid() {
		return uuid.Nil(), "", fmt.Errorf("token.VerifyAccessToken: %w", ErrToken)
	}
	return uid, role, nil
}
