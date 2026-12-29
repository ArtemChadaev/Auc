package apperr

import (
	"context"
	"errors"
	"log/slog"
	"runtime"
	"time"
)

// AppError ошибка приложения стандартная, имеет ошибку и уровень, при неуказании уровня ставится 6, при выводе без ошибки - 7
type AppError struct {
	Err   error
	Level slog.Level
}

func (e *AppError) Error() string {
	return e.Err.Error()
}

func (e *AppError) Unwrap() error {
	return e.Err
}

// NewAppError На основе ошибки создать ошибку приложения
func NewAppError(err error, level slog.Level) *AppError {
	return &AppError{Err: err, Level: level}
}

// NewAppErrorString На основе текста создать ошибку приложения
func NewAppErrorString(err string, level slog.Level) *AppError {
	return &AppError{Err: errors.New(err), Level: level}
}

// Log Выводит в логи ошибку приложения смотря на её уровень, msg -> или описание ошибки (при main/other) или название пакета
// Проверяет ошибку если изза контекста, добавляет в аттрибуты
func Log(ctx context.Context, msg string, err error, args ...any) {
	logger := slog.Default()

	// Специально 6 левел, значит ошибка но какая хз, т.к. забыл точно указать лвл
	var level slog.Level = 6

	// Очень странная ситуация, поэтому и 7 лвл
	if err == nil {
		level = 7
	}

	if appErr, ok := errors.AsType[*AppError](err); ok {
		level = appErr.Level
	}

	if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
		args = append(args, slog.Bool("ctx cancel", true))
	}

	if !logger.Enabled(ctx, level) {
		return
	}

	//Чтобы строка вызова не тут
	var pcs [1]uintptr
	runtime.Callers(2, pcs[:])

	record := slog.NewRecord(time.Now(), level, msg, pcs[0])

	if err != nil {
		record.Add("error", err)
	}
	record.Add(args...)
	_ = logger.Handler().Handle(ctx, record)
}
