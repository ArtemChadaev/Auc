package auth

import (
	"errors"
	"fmt"
	"log/slog"
	"net/http"

	"github.com/ArtemChadaev/Auction/internal/addon/apperr"
	"github.com/ArtemChadaev/Auction/internal/addon/cfg"
	"github.com/ArtemChadaev/Auction/internal/addon/httpx"
	"github.com/ArtemChadaev/Auction/internal/addon/storage"
	"github.com/justinas/alice"
)

type Handler struct {
	service *Service
}

func NewHandler(service *Service) *Handler {
	return &Handler{
		service: service,
	}
}

type userReq struct {
	Email string `json:"email"`
	Pass  string `json:"password"`
}

// @Summary Авторизация пользователя
// @Description Аутентификация пользователя по email и паролю, возвращает access и refresh токены
// @Tags auth
// @Accept json
// @Produce json
// @Param input body userReq true "Учетные данные пользователя"
// @Success 200 {object} httpx.Response{data=tokenResponds}
// @Failure 401 {object} httpx.Response "Неверный email или пароль"
// @Failure 500 {object} httpx.Response "Внутренняя ошибка сервера"
// @Router /api/auth/login [post]
func (h *Handler) login(w http.ResponseWriter, r *http.Request) {
	req, err := httpx.DecodeJSON[userReq](w, r)
	if err != nil {
		apperr.Log(r.Context(), "login", err)
		return
	}

	tokens, err := h.service.login(r.Context(), req.Email, req.Pass)
	if err != nil {
		if errors.Is(err, storage.ErrNotFound) {
			apperr.Log(r.Context(), "auth", fmt.Errorf("auth: handler.login: %w", err))
			httpx.WriteResponse(w, httpx.ErrRespInvalidAuth)
			return
		}
		if errors.Is(err, errLogin) {
			apperr.Log(r.Context(), "auth", fmt.Errorf("auth: handler.login: %w", err))
			httpx.WriteResponse(w, httpx.ErrRespInvalidAuth)
			return
		}
		apperr.Log(r.Context(), "auth", fmt.Errorf("auth: handler.login: %w", err))
		httpx.WriteErrResponse(w, err, httpx.ErrRespInternalServer)
		return
	}

	session, err := h.service.tokenResponds(r.Context(), tokens.refreshToken)
	if err != nil {
		apperr.Log(r.Context(), "auth", fmt.Errorf("auth: handler.login: %w", err))
		httpx.WriteErrResponse(w, err, httpx.ErrRespInternalServer)
		return
	}
	response := tokenResponds{
		AccessToken:  tokens.accessToken,
		RefreshToken: tokens.refreshToken,
		Session:      session,
	}

	cookie := &http.Cookie{
		Name:     "refresh_token",
		Value:    response.RefreshToken,
		Path:     "/api/auth/refresh",
		Expires:  response.Session.ExpiresAt,
		HttpOnly: true,
		Secure:   true,
		SameSite: http.SameSiteStrictMode,
	}
	http.SetCookie(w, cookie)
	httpx.WriteResponse(w, httpx.Response{
		Code: http.StatusOK,
		Data: response,
	})
}

type registerReq struct {
	Name  string `json:"name"`
	Email string `json:"email"`
	Pass  string `json:"password"`
}

// @Summary Регистрация пользователя
// @Description Создает новый аккаунт пользователя и возвращает токены
// @Tags auth
// @Accept json
// @Produce json
// @Param input body registerReq true "Регистрационные данные"
// @Success 200 {object} httpx.Response{data=tokenResponds}
// @Failure 409 {object} httpx.Response "Email уже занят"
// @Failure 500 {object} httpx.Response "Внутренняя ошибка сервера"
// @Router /api/auth/register [post]
func (h *Handler) register(w http.ResponseWriter, r *http.Request) {
	req, err := httpx.DecodeJSON[registerReq](w, r)
	if err != nil {
		apperr.Log(r.Context(), "register", err)
		return
	}

	tokens, err := h.service.register(r.Context(), req.Name, req.Email, req.Pass)
	if err != nil {
		if errors.Is(err, storage.ErrUniqueViolation) {
			slog.DebugContext(r.Context(), "register: unique violation", slog.String("error", err.Error()))
			httpx.WriteResponse(w, httpx.Response{Code: http.StatusConflict, Error: "email"})
		} else {
			apperr.Log(r.Context(), "register.serviceRegister", err)
			httpx.WriteErrResponse(w, err, httpx.ErrRespInternalServer)
		}
		return
	}
	session, err := h.service.tokenResponds(r.Context(), tokens.refreshToken)
	if err != nil {
		apperr.Log(r.Context(), "register.tokenResponds", err)
		httpx.WriteErrResponse(w, err, httpx.ErrRespInternalServer)
		return
	}
	response := tokenResponds{
		AccessToken:  tokens.accessToken,
		RefreshToken: tokens.refreshToken,
		Session:      session,
	}

	cookie := &http.Cookie{
		Name:     "refresh_token",
		Value:    response.RefreshToken,
		Path:     "/api/auth/refresh",
		Expires:  response.Session.ExpiresAt,
		HttpOnly: true,
		Secure:   true,
		SameSite: http.SameSiteStrictMode,
	}
	http.SetCookie(w, cookie)
	httpx.WriteResponse(w, httpx.Response{
		Code: http.StatusOK,
		Data: response,
	})
}

// @Summary Обновление токенов
// @Description Обновляет access токен с использованием refresh_token cookie
// @Tags auth
// @Produce json
// @Success 200 {object} httpx.Response{data=tokenResponds}
// @Failure 401 {object} httpx.Response "Отсутствует или невалидный cookie / пользователь удален / Сессия не найдена"
// @Failure 500 {object} httpx.Response "Внутренняя ошибка сервера"
// @Router /api/auth/refresh [post]
func (h *Handler) loginToken(w http.ResponseWriter, r *http.Request) {
	cookie, err := r.Cookie("refresh_token")
	if err != nil {
		slog.DebugContext(r.Context(), "loginToken: missing cookie", slog.String("error", err.Error()))
		httpx.WriteErrResponse(w, err, httpx.ErrRespInvalidAuth)
		return
	}

	tokens, err := h.service.loginRefresh(r.Context(), cookie.Value)
	if err != nil {
		if errors.Is(err, errUserDeleted) || errors.Is(err, errSessionRevoked) {
			slog.DebugContext(r.Context(), "loginToken: user is deleted or session revoked", slog.String("error", err.Error()))
			httpx.WriteResponse(w, httpx.ErrRespInvalidAuth)
		} else if errors.Is(err, storage.ErrNotFound) {
			httpx.WriteResponse(w, httpx.ErrRespInvalidAuth)
		} else {
			apperr.Log(r.Context(), "loginToken.authRefresh", err)
			httpx.WriteErrResponse(w, err, httpx.ErrRespInvalidAuth)
		}
		return
	}

	session, err := h.service.tokenResponds(r.Context(), tokens.refreshToken)
	if err != nil {
		apperr.Log(r.Context(), "loginToken.tokenResponds", err)
		httpx.WriteErrResponse(w, err, httpx.ErrRespInternalServer)
		return
	}

	response := tokenResponds{
		AccessToken:  tokens.accessToken,
		RefreshToken: tokens.refreshToken,
		Session:      session,
	}

	cookie = &http.Cookie{
		Name:     "refresh_token",
		Value:    response.RefreshToken,
		Path:     "/api/auth",
		Expires:  response.Session.ExpiresAt,
		HttpOnly: true,
		Secure:   true,
		SameSite: http.SameSiteStrictMode,
	}

	http.SetCookie(w, cookie)
	httpx.WriteResponse(w, httpx.Response{
		Code: http.StatusOK,
		Data: response,
	})
}

// @Summary Выход из системы
// @Description Завершает все refresh-сессии пользователя. Требует авторизации
// @Tags auth
// @Security BearerAuth
// @Param Idempotency-Key header string false "Ключ идемпотентности"
// @Accept json
// @Produce json
// @Success 200 {object} httpx.Response
// @Failure 401 {object} httpx.Response "Не авторизован"
// @Failure 500 {object} httpx.Response "Внутренняя ошибка сервера"
// @Router /api/auth/logout [post]
func (h *Handler) logout(w http.ResponseWriter, r *http.Request) {
	uid, err := cfg.GetUID(r.Context())
	if err != nil {
		apperr.Log(r.Context(), "logout.GetUID", err)
		httpx.WriteErrResponse(w, err, httpx.ErrRespInvalidAuth)
		return
	}
	if err = h.service.logout(r.Context(), uid); err != nil {
		apperr.Log(r.Context(), "logout.serviceLogout", err)
		httpx.WriteErrResponse(w, err, httpx.ErrRespInternalServer)
		return
	}
	httpx.WriteResponse(w, httpx.Response{
		Code: http.StatusOK,
	})
}

// @Summary Получение сессий пользователя
// @Description Возвращает список активных сессий пользователя. Требует авторизации
// @Tags auth
// @Security BearerAuth
// @Param Idempotency-Key header string false "Ключ идемпотентности"
// @Accept json
// @Produce json
// @Success 200 {object} httpx.Response{data=[]Session}
// @Failure 401 {object} httpx.Response "Не авторизован / Сессия не найдена"
// @Failure 500 {object} httpx.Response "Внутренняя ошибка сервера"
// @Router /api/auth/session [post]
func (h *Handler) findRefresh(w http.ResponseWriter, r *http.Request) {
	uid, err := cfg.GetUID(r.Context())
	if err != nil {
		apperr.Log(r.Context(), "findRefresh.GetUID", err)
		httpx.WriteErrResponse(w, err, httpx.ErrRespInvalidAuth)
		return
	}

	sessions, err := h.service.findTokens(r.Context(), uid)
	if err != nil {
		if errors.Is(err, storage.ErrNotFound) {
			httpx.WriteResponse(w, httpx.ErrRespInvalidAuth)
		} else {
			apperr.Log(r.Context(), "findRefresh.findTokens", err)
			httpx.WriteErrResponse(w, err, httpx.ErrRespInternalServer)
		}
		return
	}
	httpx.WriteResponse(w, httpx.Response{
		Code: http.StatusOK,
		Data: sessions,
	})
}

// @Summary Удалить профиль пользователя
// @Description Выполняет мягкое удаление профиля текущего пользователя
// @Tags user
// @Security BearerAuth
// @Param Idempotency-Key header string false "Ключ идемпотентности"
// @Produce json
// @Success 200 {object} httpx.Response
// @Failure 401 {object} httpx.Response "Не авторизован"
// @Failure 500 {object} httpx.Response "Внутренняя ошибка сервера"
// @Router /api/auth/me [delete]
func (h *Handler) delete(w http.ResponseWriter, r *http.Request) {
	uid, err := cfg.GetUID(r.Context())
	if err != nil {
		apperr.Log(r.Context(), "deleteUser.GetUID", err)
		httpx.WriteResponse(w, httpx.ErrRespInvalidAuth)
		return
	}
	err = h.service.delete(r.Context(), uid)
	if err != nil {
		apperr.Log(r.Context(), "deleteUser.serviceDelete", err)
		httpx.WriteErrResponse(w, err, httpx.ErrRespInternalServer)
		return
	}
	httpx.WriteResponse(w, httpx.Response{Code: http.StatusOK})
}

// Router /api/auth
func (h *Handler) Router(authChain alice.Chain) http.Handler {
	mux := http.NewServeMux()

	mux.HandleFunc("POST /login", h.login)
	mux.HandleFunc("POST /register", h.register)
	mux.HandleFunc("POST /refresh", h.loginToken)

	mux.Handle("POST /logout", authChain.ThenFunc(h.logout))
	mux.Handle("POST /session", authChain.ThenFunc(h.findRefresh))
	mux.Handle("DELETE /me", authChain.ThenFunc(h.delete))

	return mux
}
