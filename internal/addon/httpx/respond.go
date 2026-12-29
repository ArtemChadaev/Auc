package httpx

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"reflect"
	"strings"

	"github.com/ArtemChadaev/Auction/internal/addon/apperr"
)

// Response Используется для ответов на стандартные api запросы, Error при ошибках, в Data ответ или развернутая ошибка
type Response struct {
	Code  int    `json:"-"`
	Error string `json:"error,omitempty"`
	Data  any    `json:"data,omitempty"`
}

var (
	// ErrRespInvalidAuth ошибка авторизации, используется с ошибкой получения по контексту данных
	ErrRespInvalidAuth = Response{Code: http.StatusUnauthorized, Error: "invalid authorization"}
	// ErrRespInternalServer стандартная ошибка сервера
	ErrRespInternalServer = Response{Code: http.StatusInternalServerError, Error: "internal server error"}
)

// DecodeJSON декодирует и обрезает пробелы слева/справа. Сам отправляет ошибку клиенту
func DecodeJSON[T any](w http.ResponseWriter, r *http.Request) (T, error) {
	errRespInvalidReqBody := Response{Code: http.StatusBadRequest, Error: "invalid request body"}

	var req T
	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&req); err != nil {
		var maxBytesErr *http.MaxBytesError
		if errors.Is(err, maxBytesErr) {
			WriteResponse(w, Response{Code: http.StatusRequestEntityTooLarge, Error: "request entity too large"})
		} else {
			WriteResponse(w, errRespInvalidReqBody)
		}
		return req, fmt.Errorf("respond.DecodeJSON: %v", apperr.NewAppError(err, 4))
	}
	if err := decoder.Decode(&struct{}{}); !errors.Is(err, io.EOF) {
		WriteResponse(w, errRespInvalidReqBody)
		return req, fmt.Errorf("respond.DecodeJSON: %w", apperr.NewAppErrorString("unexpected data after JSON", 4))
	}
	val := reflect.ValueOf(&req).Elem()
	if val.Kind() != reflect.Struct {
		WriteResponse(w, errRespInvalidReqBody)
		return req, fmt.Errorf("respond.DecodeJSON: %w", apperr.NewAppErrorString("not struct", 4))
	}

	for _, field := range val.Fields() {
		if !field.CanSet() {
			continue
		}

		if field.Kind() == reflect.String {
			strVal := field.String()
			trimmed := strings.TrimSpace(strVal)
			field.SetString(trimmed)
		}
	}

	type checker interface {
		Check() error
	}

	if reqCheck, ok := any(&req).(checker); ok {
		if err := reqCheck.Check(); err != nil {
			WriteResponse(w, errRespInvalidReqBody)
			return req, fmt.Errorf("respond.DecodeJSON: %w", apperr.NewAppError(err, -4))
		}
	}

	return req, nil
}

// WriteResponse записывает статус код, при необходимости json с ошибкой и/или тело ответа (Data)
func WriteResponse(w http.ResponseWriter, resp Response) {
	js, err := json.Marshal(resp)
	if err != nil {
		WriteResponse(w, Response{Code: http.StatusInternalServerError, Error: "failed to marshal response"})
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(resp.Code)
	_, _ = w.Write(js)
}

// WriteErrResponse вызывает WriteResponse, но смотрит на ошибку,
// если закрыта по контексту, то так и выводит, заменяя resp
func WriteErrResponse(w http.ResponseWriter, err error, resp Response) {
	if err != nil {
		if errors.Is(err, context.DeadlineExceeded) {
			WriteResponse(w, Response{Code: http.StatusServiceUnavailable, Error: "request timeout"})
			return
		}
		if errors.Is(err, context.Canceled) {
			WriteResponse(w, Response{Code: 499, Error: "request timeout"})
			return
		}
	}
	//TODO: Подумать и решить добавлять ли проверки на другие ошибки

	WriteResponse(w, resp)
	return
}
