package auth

import (
	"encoding/base64"
	"encoding/json/v2"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"
	"uuid"

	"github.com/ArtemChadaev/Auction/internal/addon/apperr"
	"github.com/ArtemChadaev/Auction/internal/addon/cfg"
	"github.com/golang-jwt/jwt/v5"
)

var JwtSecret = "!I*1o56N3^K0n6y^4A4rqRDQb95v!NHp#vt072W^rQf%#9T^aJ#$!HlLw029j*ik"

var tManager = NewTokenManager(JwtSecret, 14*24*time.Hour)

type gen struct {
	aTTL   time.Duration
	uid    uuid.UUID
	role   cfg.Role
	jwt    string
	method jwt.SigningMethod // если nil — HS256; без подписи — jwt.SigningMethodNone
}

func genAccessToken(g gen) (string, error) {
	now := time.Now()
	claims := jwt.MapClaims{
		"exp":  now.Add(g.aTTL).Unix(),
		"iat":  now.Unix(),
		"uuid": g.uid.String(),
		"role": g.role,
	}

	method := g.method
	if method == nil {
		method = jwt.SigningMethodHS256
	}

	token := jwt.NewWithClaims(method, claims)

	var key any = []byte(g.jwt)
	if method == jwt.SigningMethodNone {
		key = jwt.UnsafeAllowNoneSignatureType
	}

	accessToken, err := token.SignedString(key)
	if err != nil {
		return "", fmt.Errorf("token.generateAccessToken: %w", apperr.NewAppError(err, 4))
	}
	return accessToken, nil
}

func TestGenerateAccessToken(t *testing.T) {
	uID := uuid.NewV7()
	role := cfg.User

	aToken, err := tManager.generateAccessToken(uID, role)
	if err != nil {
		t.Fatalf("generateAccessToken err: %v", err)
	}
	newUID, newRole, err := tManager.VerifyAccessToken(aToken)
	if err != nil {
		t.Fatalf("VerifyAccessToken err: %v", err)
	}
	if newUID != uID || newRole != role {
		t.Fatalf("VerifyAccessToken err: %v, %v, %v", newUID, newRole, uID)
	}
}

func TestVerifyAccessToken(t *testing.T) {
	// Просто набор мусора
	tokens := []string{
		"",        // пустая строка
		"1.1",     // 2 части вместо 3
		"1.2.3.4", // 4 части
		"..",      // 3 пустых сегмента
		"a.b.c",   // мусор, не JSON
		"Bearer eyJhbGciOiJIUzI1NiIsInR5cCI6IkpXVCJ9.eyJleHAiOjk5OTk5OTk5OTl9.abc",                                                                        // забыли убрать "Bearer "
		"eyJhbGciOiJub25lIiwidHlwIjoiSldUIn0.eyJleHAiOjk5OTk5OTk5OTksInV1aWQiOiIwMDAwMDAwMC0wMDAwLTAwMDAtMDAwMC0wMDAwMDAwMDAwMDAiLCJyb2xlIjoiYWRtaW4ifQ.", // ручной alg:none
		"eyJhbGciOiJIUzI1NiJ9.eyJleHAiOjk5OTk5OTk5OTl9.",                                                                                                  // HS256 с обрезанной подписью
		"eyJhbGciOiJSUzI1NiIsInR5cCI6IkpXVCJ9.eyJleHAiOjk5OTk5OTk5OTksInJvbGUiOiJhZG1pbiJ9.AAAA",                                                          // асимметричный RS256
		"eyJ0eXAiOiJKV1QifQ.eyJleHAiOjk5OTk5OTk5OTl9.AAAA",                                                                                                // header без поля alg
		"eyJhbGciOiJIUzI1NiJ9.e30.invalid_sig\x00\n\r",                                                                                                    // управляющие символы и нулевой байт
	}

	// Набор сгенерированного мусора
	gens := []gen{
		// 1-5: просроченные токены с ПРАВИЛЬНЫМ секретом
		{aTTL: -time.Second, uid: uuid.NewV7(), role: "user", jwt: JwtSecret},
		{aTTL: -time.Minute, uid: uuid.NewV7(), role: "user", jwt: JwtSecret},
		{aTTL: -24 * time.Hour, uid: uuid.NewV7(), role: "admin", jwt: JwtSecret},
		{aTTL: -10 * 365 * 24 * time.Hour, uid: uuid.NewV7(), role: "user", jwt: JwtSecret},
		{aTTL: 0, uid: uuid.NewV7(), role: "user", jwt: JwtSecret},

		// 6-12: неправильный секрет при валидном TTL
		{aTTL: time.Hour, uid: uuid.NewV7(), role: "user", jwt: ""},
		{aTTL: time.Hour, uid: uuid.NewV7(), role: "user", jwt: "wrong-secret"},
		{aTTL: time.Hour, uid: uuid.NewV7(), role: "user", jwt: JwtSecret + " "},
		{aTTL: time.Hour, uid: uuid.NewV7(), role: "user", jwt: " " + JwtSecret},
		{aTTL: time.Hour, uid: uuid.NewV7(), role: "user", jwt: JwtSecret[:len(JwtSecret)-1]},
		{aTTL: time.Hour, uid: uuid.NewV7(), role: "user", jwt: strings.ToLower(JwtSecret)},
		{aTTL: time.Hour, uid: uuid.NewV7(), role: "user", jwt: strings.ToUpper(JwtSecret)},

		// 13-18: подмена алгоритма / alg:none (даже с правильным секретом)
		{aTTL: time.Hour, uid: uuid.NewV7(), role: "admin", jwt: JwtSecret, method: jwt.SigningMethodNone},
		{aTTL: time.Hour, uid: uuid.NewV7(), role: "admin", jwt: "", method: jwt.SigningMethodNone},
		{aTTL: time.Hour, uid: uuid.NewV7(), role: "user", jwt: JwtSecret, method: jwt.SigningMethodHS384},
		{aTTL: time.Hour, uid: uuid.NewV7(), role: "admin", jwt: JwtSecret, method: jwt.SigningMethodHS512},
		{aTTL: -time.Minute, uid: uuid.NewV7(), role: "user", jwt: JwtSecret, method: jwt.SigningMethodHS512},
		{aTTL: time.Hour, uid: uuid.NewV7(), role: "user", jwt: "wrong", method: jwt.SigningMethodHS384},
	}
	for _, g := range gens {
		token, err := genAccessToken(g)
		if err != nil {
			t.Fatalf("VerifyAccessToken err: %v", err)
		}
		tokens = append(tokens, token)
	}

	// Берём реальный accessToken и меняем что-то в нём (набор мусора на основе работающего токена)
	validToken1, err := tManager.generateAccessToken(uuid.NewV7(), "user")
	if err != nil {
		t.Fatalf("generateAccessToken 1 err: %v", err)
	}
	validToken2, err := tManager.generateAccessToken(uuid.NewV7(), "admin")
	if err != nil {
		t.Fatalf("generateAccessToken 2 err: %v", err)
	}
	tokens = append(tokens, tamperValidTokens(t, validToken1, validToken2)...)

	// Проверяем всё что наделали
	for _, token := range tokens {
		t.Run(token, func(t *testing.T) {
			t.Parallel()
			_, _, err := tManager.VerifyAccessToken(token)
			if err != nil {
				if appErr, ok := errors.AsType[*apperr.AppError](err); ok && appErr.Level == -4 {
					return
				}
				t.Errorf("VerifyAccessToken err: %v, token: %v", err, token)
				return
			}
			t.Errorf("VerifyAccessToken err: %v, token: %v", err, token)
		})
	}
}

func BenchmarkVerifyAccessToken(b *testing.B) {
	aToken, err := tManager.generateAccessToken(uuid.NewV7(), "user")
	if err != nil {
		b.Fatalf("createTokens err: %v", err)
	}
	for b.Loop() {
		_, _, err = tManager.VerifyAccessToken(aToken)
		if err != nil {
			b.Fatalf("VerifyAccessToken err: %v", err)
		}
	}
}

func BenchmarkNoVerifyAccessToken(b *testing.B) {
	tOtherManager := NewTokenManager("I*1o56N3^K0n6y^4A4rqRDQb95v!NHp#vt072W^rQf%#9T^aJ#$!HlLw029j*ik", 14*24*time.Hour)
	aToken, err := tOtherManager.generateAccessToken(uuid.NewV7(), "user")
	if err != nil {
		b.Fatalf("createTokens err: %v", err)
	}
	for b.Loop() {
		_, _, err = tManager.VerifyAccessToken(aToken)
		if err != nil {
			if appErr, ok := errors.AsType[*apperr.AppError](err); ok && appErr.Level > -4 {
				b.Fatalf("VerifyAccessToken err: %v", err)
			}
		}
	}
}

// Сгенерированно ИИ, на основе подмены данных токена
func tamperValidTokens(t *testing.T, tok1, tok2 string) []string {
	t.Helper()

	p1 := strings.Split(tok1, ".")
	p2 := strings.Split(tok2, ".")
	if len(p1) != 3 || len(p2) != 3 {
		t.Fatalf("expected 3 JWT segments, got %d and %d", len(p1), len(p2))
	}
	h1, b1, s1 := p1[0], p1[1], p1[2]
	_, b2, s2 := p2[0], p2[1], p2[2]

	join := func(h, b, s string) string { return h + "." + b + "." + s }

	mutated := []string{
		// --- 1. Порча подписи (оригинальные header и payload) ---
		join(h1, b1, flipChar(s1, 0)),         // изменена первая буква подписи
		join(h1, b1, flipChar(s1, len(s1)/2)), // изменена буква в середине подписи
		join(h1, b1, flipChar(s1, len(s1)-2)), // изменена предпоследняя буква подписи
		join(h1, b1, flipChar(s1, len(s1)-1)), // изменена последняя буква подписи (base64url tail bits)
		join(h1, b1, flipCaseFirstLetter(s1)), // изменён регистр первой буквы в подписи
		join(h1, b1, s1[:len(s1)-1]),          // обрезан последний символ подписи
		join(h1, b1, s1[1:]),                  // обрезан первый символ подписи
		join(h1, b1, s1[:len(s1)/2]),          // обрезана половина подписи
		join(h1, b1, s1+"A"),                  // дописан лишний символ в конец подписи
		join(h1, b1, "A"+s1),                  // дописан лишний символ в начало подписи
		join(h1, b1, ""),                      // подпись полностью удалена
		join(h1, b1, s2),                      // подпись пересажена от другого валидного токена
		join(h1, b1, s1[:len(s1)-1]+"!"),      // невалидный символ base64url в подписи
		join(h1, b1, s1+"="),                  // лишний padding в подписи
		join(h1, b1, s1+"=="),                 // двойной padding в подписи

		// --- 2. Подмена payload (оригинальные header и подпись) ---
		join(h1, mutatePayload(t, b1, func(m map[string]any) { m["role"] = "admin" }), s1),                                         // эскалация роли
		join(h1, mutatePayload(t, b1, func(m map[string]any) { m["uuid"] = uuid.NewV7().String() }), s1),                           // подмена uuid
		join(h1, mutatePayload(t, b1, func(m map[string]any) { m["exp"] = time.Now().Add(10 * 365 * 24 * time.Hour).Unix() }), s1), // продление exp
		join(h1, mutatePayload(t, b1, func(m map[string]any) { m["iat"] = time.Now().Add(time.Hour).Unix() }), s1),                 // iat из будущего
		join(h1, mutatePayload(t, b1, func(m map[string]any) { delete(m, "exp") }), s1),                                            // удалён exp
		join(h1, mutatePayload(t, b1, func(m map[string]any) { delete(m, "role") }), s1),                                           // удалена role
		join(h1, mutatePayload(t, b1, func(m map[string]any) { delete(m, "uuid") }), s1),                                           // удалён uuid
		join(h1, mutatePayload(t, b1, func(m map[string]any) { m["extra"] = "injected" }), s1),                                     // добавлено лишнее поле
		join(h1, b2, s1),                      // payload от другого валидного токена со старой подписью
		join(h1, rawB64(`{}`), s1),            // пустой JSON payload
		join(h1, flipChar(b1, 0), s1),         // изменена первая буква payload
		join(h1, flipChar(b1, len(b1)/2), s1), // изменена буква в середине payload
		join(h1, flipChar(b1, len(b1)-1), s1), // изменена последняя буква payload

		// --- 3. Подмена header (alg:none в разных регистрах, смена alg, дубли ключей) ---
		join(rawB64(`{"alg":"none","typ":"JWT"}`), b1, ""),
		join(rawB64(`{"alg":"none","typ":"JWT"}`), b1, s1),
		join(rawB64(`{"alg":"None","typ":"JWT"}`), b1, ""),
		join(rawB64(`{"alg":"NONE","typ":"JWT"}`), b1, ""),
		join(rawB64(`{"alg":"nOnE","typ":"JWT"}`), b1, s1),
		join(rawB64(`{"alg":"HS384","typ":"JWT"}`), b1, s1),
		join(rawB64(`{"alg":"HS512","typ":"JWT"}`), b1, s1),
		join(rawB64(`{"alg":"RS256","typ":"JWT"}`), b1, s1),
		join(rawB64(`{"alg":"ES256","typ":"JWT"}`), b1, s1),
		join(rawB64(`{"alg":"FAKE","typ":"JWT"}`), b1, s1),
		join(rawB64(`{"alg":"HS256","alg":"none"}`), b1, ""),                                       // дубль ключа alg
		join(rawB64(`{"alg":"none","alg":"HS256"}`), b1, s1),                                       // дубль ключа alg наоборот
		join(rawB64(`{"alg":"HS256","kid":"../../dev/null","typ":"JWT"}`), b1, s1),                 // kid path traversal
		join(rawB64(`{"alg":"HS256","jku":"https://evil.example/jwks.json","typ":"JWT"}`), b1, s1), // jku инъекция
		join(flipChar(h1, 0), b1, s1),                                                              // изменена первая буква header
		join(flipChar(h1, len(h1)-1), b1, s1),                                                      // изменена последняя буква header

		// --- 4. Обёртки, разделители, перестановка сегментов и padding ---
		" " + tok1,
		tok1 + " ",
		"\t" + tok1,
		tok1 + "\n",
		tok1 + "\r\n",
		tok1 + "\x00",
		"\x00" + tok1,
		"Bearer " + tok1,
		tok1 + ".",
		"." + tok1,
		h1 + ".." + b1 + "." + s1,
		tok1 + tok1,
		tok1 + "." + tok1,
		join(b1, h1, s1),                         // header и payload поменяны местами
		join(h1, s1, b1),                         // payload и подпись поменяны местами
		join(padB64(h1), padB64(b1), padB64(s1)), // добавлен '=' padding во все сегменты
	}

	mutated = append(mutated, headerAndJSONTricks(h1, b1, s1)...)

	return mutated
}

func mutatePayload(t *testing.T, payloadB64 string, mutate func(m map[string]any)) string {
	t.Helper()

	raw, err := base64.RawURLEncoding.DecodeString(payloadB64)
	if err != nil {
		t.Fatalf("decode payload err: %v", err)
	}
	var claims map[string]any
	if err := json.Unmarshal(raw, &claims); err != nil {
		t.Fatalf("unmarshal payload err: %v", err)
	}
	mutate(claims)

	out, err := json.Marshal(claims)
	if err != nil {
		t.Fatalf("marshal payload err: %v", err)
	}
	return base64.RawURLEncoding.EncodeToString(out)
}

func flipChar(s string, idx int) string {
	b := []byte(s)
	if b[idx] == 'A' {
		b[idx] = 'B'
	} else {
		b[idx] = 'A'
	}
	return string(b)
}

func flipCaseFirstLetter(s string) string {
	b := []byte(s)
	for i, c := range b {
		switch {
		case c >= 'a' && c <= 'z':
			b[i] = c - ('a' - 'A')
			return string(b)
		case c >= 'A' && c <= 'Z':
			b[i] = c + ('a' - 'A')
			return string(b)
		}
	}
	return flipChar(s, 0)
}

func padB64(s string) string {
	if rem := len(s) % 4; rem != 0 {
		return s + strings.Repeat("=", 4-rem)
	}
	return s + "="
}

func rawB64(s string) string {
	return base64.RawURLEncoding.EncodeToString([]byte(s))
}

func headerAndJSONTricks(h1, b1, s1 string) []string {
	join := func(h, b, s string) string { return h + "." + b + "." + s }

	deepJSON := strings.Repeat(`{"a":`, 5000) + `1` + strings.Repeat(`}`, 5000)

	return []string{
		// --- 1. Трюки с полем alg и регистром/экранированием JSON ---
		join(rawB64(`{"typ":"JWT"}`), b1, s1),                                  // нет поля alg
		join(rawB64(`{"alg":"","typ":"JWT"}`), b1, s1),                         // пустой alg
		join(rawB64(`{"alg":null,"typ":"JWT"}`), b1, s1),                       // alg = null
		join(rawB64(`{"alg":123,"typ":"JWT"}`), b1, s1),                        // alg = число
		join(rawB64(`{"alg":[],"typ":"JWT"}`), b1, s1),                         // alg = массив
		join(rawB64(`{"alg":{},"typ":"JWT"}`), b1, s1),                         // alg = объект
		join(rawB64(`{"alg":"\u006e\u006f\u006e\u0065","typ":"JWT"}`), b1, ""), // "none" через unicode-escape
		join(rawB64(`{"alg":"\u006e\u006f\u006e\u0065","typ":"JWT"}`), b1, s1), // то же со старой подписью
		join(rawB64(`{"ALG":"none","typ":"JWT"}`), b1, ""),                     // ключ в верхнем регистре (ловит struct-парсинг в Go)
		join(rawB64(`{"Alg":"HS256","typ":"JWT"}`), b1, s1),                    // ключ с заглавной буквы

		// --- 2. Инъекции в заголовок (kid, jwk, x5u, x5c, crit) ---
		join(rawB64(`{"alg":"HS256","kid":"","typ":"JWT"}`), b1, s1),
		join(rawB64(`{"alg":"HS256","kid":null,"typ":"JWT"}`), b1, s1),
		join(rawB64(`{"alg":"HS256","kid":"' UNION SELECT 'secret' --","typ":"JWT"}`), b1, s1),        // SQLi в kid
		join(rawB64(`{"alg":"RS256","jwk":{"kty":"RSA","n":"AQAB","e":"AQAB"},"typ":"JWT"}`), b1, s1), // встроенный JWK
		join(rawB64(`{"alg":"RS256","x5u":"http://127.0.0.1/cert.pem","typ":"JWT"}`), b1, s1),         // SSRF через x5u
		join(rawB64(`{"alg":"HS256","crit":["exp"],"typ":"JWT"}`), b1, s1),                            // critical header

		// --- 3. Невалидный / нестандартный JSON в header ---
		join(rawB64(`{}`), b1, s1),                              // пустой объект
		join(rawB64(`null`), b1, s1),                            // null вместо объекта
		join(rawB64(`[]`), b1, s1),                              // массив вместо объекта
		join(rawB64(`"HS256"`), b1, s1),                         // строка вместо объекта
		join(rawB64(`123`), b1, s1),                             // число вместо объекта
		join(rawB64(`{"alg":"HS256"`), b1, s1),                  // обрезанный JSON
		join(rawB64(`{"alg":"HS256","typ":"JWT"}junk`), b1, s1), // мусор после валидного JSON

		// --- 4. Невалидный / опасный JSON в payload ---
		join(h1, rawB64(`null`), s1),
		join(h1, rawB64(`[]`), s1),
		join(h1, rawB64(`"payload"`), s1),
		join(h1, rawB64(`123`), s1),
		join(h1, rawB64(`{"exp":9999999999`), s1),                               // обрезанный JSON
		join(h1, rawB64(`{"exp":9999999999,"role":"user","role":"admin"}`), s1), // дубль ключа в payload
		join(h1, rawB64(`{"exp":1e308,"role":"admin"}`), s1),                    // переполнение float/int в exp
		join(h1, rawB64(`{"exp":"9999999999","role":"admin"}`), s1),             // exp строкой
		join(h1, rawB64(`{"exp":null,"role":"admin"}`), s1),                     // exp = null
		join(h1, rawB64(`{"exp":9999999999,"role":"admin\u0000"}`), s1),         // null-байт внутри JSON-строки
		join(h1, rawB64(deepJSON), s1),                                          // глубокая вложенность (проверка на stack overflow / DoS)
	}
}
