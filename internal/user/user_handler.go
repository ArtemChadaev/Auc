package user

import (
	"errors"
	"io"
	"log/slog"
	"net/http"
	"strings"
	"uuid"

	"github.com/ArtemChadaev/Auction/internal/addon/apperr"
	"github.com/ArtemChadaev/Auction/internal/addon/cfg"
	"github.com/ArtemChadaev/Auction/internal/addon/httpx"
	mimetype "github.com/ArtemChadaev/Auction/internal/addon/mimetype"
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

func getDevice(r *http.Request) device {
	//TODO:
	return device{}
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

	tokens, err := h.service.authPassword(r.Context(), req.Email, req.Pass, getDevice(r))
	if err != nil {
		if errors.Is(err, storage.ErrNotFound) || errors.Is(err, apperr.NewAppErrorString("unauthorized", -4)) || errors.Is(err, errUserDeleted) {
			slog.DebugContext(r.Context(), "login: invalid auth", slog.String("error", err.Error()))
			httpx.WriteResponse(w, httpx.ErrRespInvalidAuth)
		} else {
			apperr.Log(r.Context(), "login.authPassword", err)
			httpx.WriteResponse(w, httpx.ErrRespInternalServer)
		}
		return
	}

	session, err := h.service.tokenResponds(r.Context(), tokens.refreshToken)
	if err != nil {
		apperr.Log(r.Context(), "login.tokenResponds", err)
		httpx.WriteResponse(w, httpx.ErrRespInternalServer)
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
	ID    *uuid.UUID `json:"uid"`
	Name  string     `json:"name"`
	Email string     `json:"email"`
	Pass  string     `json:"password"`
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

	tokens, err := h.service.register(r.Context(), req.ID, req.Name, req.Email, req.Pass, getDevice(r))
	if err != nil {
		if errors.Is(err, storage.ErrUniqueViolation) {
			slog.DebugContext(r.Context(), "register: unique violation", slog.String("error", err.Error()))
			httpx.WriteResponse(w, httpx.ErrRespFieldIsTaken)
		} else {
			apperr.Log(r.Context(), "register.serviceRegister", err)
			httpx.WriteResponse(w, httpx.ErrRespInternalServer)
		}
		return
	}
	session, err := h.service.tokenResponds(r.Context(), tokens.refreshToken)
	if err != nil {
		apperr.Log(r.Context(), "register.tokenResponds", err)
		httpx.WriteResponse(w, httpx.ErrRespInternalServer)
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

type refreshIDReq struct {
	ID []int64 `json:"refresh_id"`
}

// @Summary Выход из системы
// @Description Завершает указанные refresh-сессии пользователя. Требует авторизации
// @Tags auth
// @Security BearerAuth
// @Param Idempotency-Key header string false "Ключ идемпотентности"
// @Accept json
// @Produce json
// @Param input body refreshIDReq true "ID сессий для завершения"
// @Success 200 {object} httpx.Response
// @Failure 401 {object} httpx.Response "Не авторизован"
// @Failure 500 {object} httpx.Response "Внутренняя ошибка сервера"
// @Router /api/auth/logout [post]
func (h *Handler) logout(w http.ResponseWriter, r *http.Request) {
	req, err := httpx.DecodeJSON[refreshIDReq](w, r)
	if err != nil {
		apperr.Log(r.Context(), "logout", err)
		return
	}

	uid, err := cfg.GetUID(r.Context())
	if err != nil {
		apperr.Log(r.Context(), "logout.GetUID", err)
		httpx.WriteResponse(w, httpx.ErrRespInvalidAuth)
		return
	}
	if err = h.service.logout(r.Context(), req.ID, uid); err != nil {
		apperr.Log(r.Context(), "logout.serviceLogout", err)
		httpx.WriteResponse(w, httpx.ErrRespInternalServer)
		return
	}
	httpx.WriteResponse(w, httpx.Response{
		Code: http.StatusOK,
	})
}

type findRefreshReq struct {
	Current *bool `json:"current,omitempty"`
}

// @Summary Получение сессий пользователя
// @Description Возвращает список сессий пользователя (текущих или всех). Требует авторизации
// @Tags auth
// @Security BearerAuth
// @Param Idempotency-Key header string false "Ключ идемпотентности"
// @Accept json
// @Produce json
// @Param input body findRefreshReq true "Фильтр сессий"
// @Success 200 {object} httpx.Response{data=[]Session}
// @Failure 401 {object} httpx.Response "Не авторизован"
// @Failure 404 {object} httpx.Response "Сессии не найдены"
// @Failure 500 {object} httpx.Response "Внутренняя ошибка сервера"
// @Router /api/auth/session [post]
func (h *Handler) findRefresh(w http.ResponseWriter, r *http.Request) {
	req, err := httpx.DecodeJSON[findRefreshReq](w, r)
	if err != nil {
		apperr.Log(r.Context(), "findRefresh", err)
		return
	}

	uid, err := cfg.GetUID(r.Context())
	if err != nil {
		apperr.Log(r.Context(), "findRefresh.GetUID", err)
		httpx.WriteResponse(w, httpx.ErrRespInvalidAuth)
		return
	}

	var current bool
	if req.Current == nil {
		current = true
	} else {
		current = *req.Current
	}
	sessions, err := h.service.findTokens(r.Context(), uid, current)
	if err != nil {
		if errors.Is(err, storage.ErrNotFound) {
			httpx.WriteResponse(w, httpx.ErrRespNotFound)
		} else {
			apperr.Log(r.Context(), "findRefresh.findTokens", err)
			httpx.WriteResponse(w, httpx.ErrRespInternalServer)
		}
		return
	}
	httpx.WriteResponse(w, httpx.Response{
		Code: http.StatusOK,
		Data: sessions,
	})
}

// @Summary Обновление токенов
// @Description Обновляет access токен с использованием refresh_token cookie
// @Tags auth
// @Produce json
// @Success 200 {object} httpx.Response{data=tokenResponds}
// @Failure 401 {object} httpx.Response "Отсутствует или невалидный cookie / пользователь удален"
// @Failure 404 {object} httpx.Response "Сессия не найдена"
// @Failure 500 {object} httpx.Response "Внутренняя ошибка сервера"
// @Router /api/auth/refresh [post]
func (h *Handler) loginToken(w http.ResponseWriter, r *http.Request) {
	cookie, err := r.Cookie("refresh_token")
	if err != nil {
		slog.DebugContext(r.Context(), "loginToken: missing cookie", slog.String("error", err.Error()))
		httpx.WriteResponse(w, httpx.ErrRespInvalidAuth)
		return
	}
	tokens, err := h.service.authRefresh(r.Context(), cookie.Value)
	if err != nil {
		if errors.Is(err, errUserDeleted) || errors.Is(err, errSessionRevoked) {
			slog.DebugContext(r.Context(), "loginToken: user is deleted or session revoked", slog.String("error", err.Error()))
			httpx.WriteResponse(w, httpx.ErrRespInvalidAuth)
		} else if errors.Is(err, storage.ErrNotFound) {
			httpx.WriteResponse(w, httpx.ErrRespNotFound)
		} else {
			apperr.Log(r.Context(), "loginToken.authRefresh", err)
			httpx.WriteResponse(w, httpx.ErrRespNotFound)
		}
		return
	}
	session, err := h.service.tokenResponds(r.Context(), tokens.refreshToken)
	if err != nil {
		apperr.Log(r.Context(), "loginToken.tokenResponds", err)
		httpx.WriteResponse(w, httpx.ErrRespInternalServer)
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

// RoutesAuth /api/auth
func (h *Handler) RoutesAuth(authChain alice.Chain) http.Handler {
	mux := http.NewServeMux()

	mux.HandleFunc("POST /login", h.login)
	mux.HandleFunc("POST /register", h.register)
	mux.HandleFunc("POST /refresh", h.loginToken)

	mux.Handle("POST /logout", authChain.ThenFunc(h.logout))
	mux.Handle("POST /session", authChain.ThenFunc(h.findRefresh))

	return mux
}

// @Summary Получить профиль пользователя
// @Description Возвращает данные текущего авторизованного пользователя
// @Tags user
// @Security BearerAuth
// @Param Idempotency-Key header string false "Ключ идемпотентности"
// @Produce json
// @Success 200 {object} httpx.Response{data=User}
// @Failure 401 {object} httpx.Response "Не авторизован"
// @Failure 500 {object} httpx.Response "Внутренняя ошибка сервера"
// @Router /api/user/me [get]
func (h *Handler) getUser(w http.ResponseWriter, r *http.Request) {
	uid, err := cfg.GetUID(r.Context())
	if err != nil {
		apperr.Log(r.Context(), "getUser.GetUID", err)
		httpx.WriteResponse(w, httpx.ErrRespInvalidAuth)
		return
	}
	user, err := h.service.getUser(r.Context(), uid)
	if err != nil {
		apperr.Log(r.Context(), "getUser.serviceGetUser", err)
		httpx.WriteResponse(w, httpx.ErrRespInternalServer)
		return
	}
	httpx.WriteResponse(w, httpx.Response{Code: http.StatusOK, Data: user})
}

type newNameReq struct {
	Name string `json:"name"`
}

// @Summary Обновить имя пользователя
// @Description Изменяет отображаемое имя текущего пользователя
// @Tags user
// @Security BearerAuth
// @Param Idempotency-Key header string false "Ключ идемпотентности"
// @Accept json
// @Produce json
// @Param input body newNameReq true "Новое имя пользователя"
// @Success 200 {object} httpx.Response
// @Failure 401 {object} httpx.Response "Не авторизован"
// @Failure 500 {object} httpx.Response "Внутренняя ошибка сервера"
// @Router /api/user/name [patch]
func (h *Handler) patchUserName(w http.ResponseWriter, r *http.Request) {
	req, err := httpx.DecodeJSON[newNameReq](w, r)
	if err != nil {
		apperr.Log(r.Context(), "patchUserName", err)
		return
	}

	uid, err := cfg.GetUID(r.Context())
	if err != nil {
		apperr.Log(r.Context(), "patchUserName.GetUID", err)
		httpx.WriteResponse(w, httpx.ErrRespInvalidAuth)
		return
	}
	err = h.service.patchUserName(r.Context(), uid, req.Name)
	if err != nil {
		apperr.Log(r.Context(), "patchUserName.servicePatch", err)
		httpx.WriteResponse(w, httpx.ErrRespInternalServer)
		return
	}
	httpx.WriteResponse(w, httpx.Response{Code: http.StatusOK})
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
// @Router /api/user/me [delete]
func (h *Handler) deleteUser(w http.ResponseWriter, r *http.Request) {
	uid, err := cfg.GetUID(r.Context())
	if err != nil {
		apperr.Log(r.Context(), "deleteUser.GetUID", err)
		httpx.WriteResponse(w, httpx.ErrRespInvalidAuth)
		return
	}
	err = h.service.deleteUser(r.Context(), uid)
	if err != nil {
		apperr.Log(r.Context(), "deleteUser.serviceDelete", err)
		httpx.WriteResponse(w, httpx.ErrRespInternalServer)
		return
	}
	httpx.WriteResponse(w, httpx.Response{Code: http.StatusOK})
}

// updateAvatar обновляет или устанавливает аватар пользователя.
//
// @Summary Обновить аватар пользователя
// @Description Загружает и устанавливает квадратный аватар пользователя
// @Tags user
// @Security BearerAuth
// @Param Idempotency-Key header string false "Ключ идемпотентности"
// @Accept multipart/form-data
// @Produce json
// @Param file formData file true "Файл изображения аватара (квадратный)"
// @Success 200 {object} httpx.Response{data=avatarResp}
// @Failure 400 {object} httpx.Response "Неверный формат или пропорции изображения"
// @Failure 401 {object} httpx.Response "Не авторизован"
// @Failure 404 {object} httpx.Response "Пользователь не найден"
// @Failure 413 {object} httpx.Response "Превышен допустимый размер файла"
// @Failure 500 {object} httpx.Response "Внутренняя ошибка сервера"
// @Router /api/user/me/avatar [put]
func (h *Handler) updateAvatar(w http.ResponseWriter, r *http.Request) {
	uid, err := cfg.GetUID(r.Context())
	if err != nil {
		apperr.Log(r.Context(), "updateAvatar.GetUID", err)
		httpx.WriteResponse(w, httpx.ErrRespInvalidAuth)
		return
	}

	ct := r.Header.Get("Content-Type")
	if !strings.HasPrefix(ct, "multipart/form-data") {
		httpx.WriteResponse(w, httpx.ErrRespInvalidReqBody)
		return
	}

	file, header, err := r.FormFile("file")
	if err != nil {
		if _, ok := errors.AsType[*http.MaxBytesError](err); ok {
			httpx.WriteResponse(w, httpx.ErrRespReqEntityTooLarge)
			return
		}
		httpx.WriteResponse(w, httpx.ErrRespInvalidReqBody)
		return
	}
	defer func() {
		_ = file.Close()
	}()

	if _, err = mimetype.ValidatePhoto(file, header.Filename, header.Size); err != nil {
		apperr.Log(r.Context(), "", err)
		httpx.WriteResponse(w, httpx.ErrRespInvalidReqBody)
		return
	}

	if seeker, ok := file.(io.Seeker); ok {
		_, _ = seeker.Seek(0, io.SeekStart)
	}

	s3ID, err := h.service.updateAvatar(r.Context(), uid, file)
	if err != nil {
		if errors.Is(err, errInvalidImage) {
			httpx.WriteResponse(w, httpx.ErrRespInvalidReqBody)
			return
		}
		if errors.Is(err, storage.ErrNotFound) {
			httpx.WriteResponse(w, httpx.ErrRespNotFound)
			return
		}
		apperr.Log(r.Context(), "updateAvatar", err)
		httpx.WriteResponse(w, httpx.ErrRespInternalServer)
		return
	}

	httpx.WriteResponse(w, httpx.Response{
		Code: http.StatusOK,
		Data: map[string]any{
			"image": s3ID,
		},
	})
}

// freeCoin пополняет баланс пользователя бесплатными монетами (раз в день, сброс в 00:00 UTC).
//
// @Summary Получить бесплатные монеты
// @Description Начисляет 1000 бесплатных монет на баланс авторизованного пользователя не чаще одного раза в день (сброс в 00:00 UTC)
// @Tags user
// @Security BearerAuth
// @Param Idempotency-Key header string false "Ключ идемпотентности"
// @Produce json
// @Success 200 {object} httpx.Response{data=User} "Баланс успешно пополнен"
// @Failure 401 {object} httpx.Response "Не авторизован"
// @Failure 429 {object} httpx.Response "Лимит исчерпан: бонус доступен только раз в день"
// @Failure 500 {object} httpx.Response "Внутренняя ошибка сервера"
// @Router /api/user/me/freeCoin [get]
func (h *Handler) freeCoin(w http.ResponseWriter, r *http.Request) {
	uid, err := cfg.GetUID(r.Context())
	if err != nil {
		apperr.Log(r.Context(), "freeCoin.GetUID", err)
		httpx.WriteResponse(w, httpx.ErrRespInvalidAuth)
		return
	}

	user, err := h.service.claimFreeCoin(r.Context(), uid)
	if err != nil {
		if errors.Is(err, errFreeCoinLimitReached) {
			httpx.WriteResponse(w, httpx.ErrRespFreeCoinLimit)
			return
		}
		apperr.Log(r.Context(), "freeCoin.claimFreeCoin", err)
		httpx.WriteResponse(w, httpx.ErrRespInternalServer)
		return
	}

	httpx.WriteResponse(w, httpx.Response{Code: http.StatusOK, Data: user})
}

// RoutesUser /api/user
// getTransactions возвращает историю финансовых операций и изменений баланса текущего пользователя.
//
// @Summary Получить историю транзакций
// @Description Возвращает записи из ledger_entries для авторизованного пользователя
// @Tags user
// @Security BearerAuth
// @Produce json
// @Success 200 {object} httpx.Response{data=[]LedgerEntry} "Список операций"
// @Failure 401 {object} httpx.Response "Не авторизован"
// @Failure 500 {object} httpx.Response "Внутренняя ошибка сервера"
// @Router /api/user/transactions [get]
func (h *Handler) getTransactions(w http.ResponseWriter, r *http.Request) {
	uid, err := cfg.GetUID(r.Context())
	if err != nil {
		apperr.Log(r.Context(), "getTransactions.GetUID", err)
		httpx.WriteResponse(w, httpx.ErrRespInvalidAuth)
		return
	}

	entries, err := h.service.getTransactions(r.Context(), uid)
	if err != nil {
		apperr.Log(r.Context(), "getTransactions.service", err)
		httpx.WriteResponse(w, httpx.ErrRespInternalServer)
		return
	}

	httpx.WriteResponse(w, httpx.Response{Code: http.StatusOK, Data: entries})
}

type adminBalanceReq struct {
	UserID uuid.UUID `json:"user_id"`
	Amount int       `json:"amount"`
	Action string    `json:"action,omitempty"`
}

type adminTransferReq struct {
	FromUserID uuid.UUID `json:"from_user_id"`
	ToUserID   uuid.UUID `json:"to_user_id"`
	Amount     int       `json:"amount"`
}

// adminChangeBalance начисляет или списывает средства пользователю администратором.
//
// @Summary Списание / начисление средств пользователю
// @Description Позволяет администратору начислять (+amount) или списывать (-amount) средства с баланса пользователя
// @Tags user
// @Security BearerAuth
// @Param Idempotency-Key header string false "Ключ идемпотентности"
// @Accept json
// @Produce json
// @Param input body adminBalanceReq true "Параметры изменения баланса"
// @Success 200 {object} httpx.Response "Баланс успешно обновлен"
// @Failure 400 {object} httpx.Response "Некорректная сумма или недостаточно средств"
// @Failure 401 {object} httpx.Response "Не авторизован"
// @Failure 403 {object} httpx.Response "Требуются права администратора"
// @Failure 404 {object} httpx.Response "Пользователь не найден"
// @Failure 500 {object} httpx.Response "Внутренняя ошибка сервера"
// @Router /api/user/admin/balance [post]
func (h *Handler) adminChangeBalance(w http.ResponseWriter, r *http.Request) {
	req, err := httpx.DecodeJSON[adminBalanceReq](w, r)
	if err != nil {
		return
	}
	if req.UserID == uuid.Nil() || req.Amount == 0 {
		httpx.WriteResponse(w, httpx.ErrRespInvalidReqBody)
		return
	}
	amount := req.Amount
	if strings.EqualFold(req.Action, "deduct") || strings.EqualFold(req.Action, "withdraw") || strings.EqualFold(req.Action, "debit") {
		if amount > 0 {
			amount = -amount
		}
	}

	newBalance, err := h.service.AdminChangeBalance(r.Context(), req.UserID, amount)
	if err != nil {
		apperr.Log(r.Context(), "userHandler.adminChangeBalance", err)
		if errors.Is(err, errInsufficientBalance) || errors.Is(err, errInvalidAmount) {
			httpx.WriteResponse(w, httpx.Response{
				Code:  http.StatusBadRequest,
				Error: err.Error(),
			})
			return
		}
		if errors.Is(err, storage.ErrNotFound) {
			httpx.WriteResponse(w, httpx.ErrRespNotFound)
			return
		}
		httpx.WriteResponse(w, httpx.ErrRespInternalServer)
		return
	}

	httpx.WriteResponse(w, httpx.Response{
		Code: http.StatusOK,
		Data: map[string]any{"balance": newBalance},
	})
}

// adminTransferFunds переводит средства между двумя пользователями администратором.
//
// @Summary Перевод средств между пользователями
// @Description Позволяет администратору перевести средства от одного пользователя другому с созданием проводок в ledger
// @Tags user
// @Security BearerAuth
// @Param Idempotency-Key header string false "Ключ идемпотентности"
// @Accept json
// @Produce json
// @Param input body adminTransferReq true "Параметры перевода средств"
// @Success 200 {object} httpx.Response "Перевод успешно выполнен"
// @Failure 400 {object} httpx.Response "Некорректная сумма или недостаточно средств"
// @Failure 401 {object} httpx.Response "Не авторизован"
// @Failure 403 {object} httpx.Response "Требуются права администратора"
// @Failure 404 {object} httpx.Response "Пользователь не найден"
// @Failure 500 {object} httpx.Response "Внутренняя ошибка сервера"
// @Router /api/user/admin/transfer [post]
func (h *Handler) adminTransferFunds(w http.ResponseWriter, r *http.Request) {
	req, err := httpx.DecodeJSON[adminTransferReq](w, r)
	if err != nil {
		return
	}
	if req.FromUserID == uuid.Nil() || req.ToUserID == uuid.Nil() || req.Amount <= 0 {
		httpx.WriteResponse(w, httpx.ErrRespInvalidReqBody)
		return
	}

	err = h.service.AdminTransferFunds(r.Context(), req.FromUserID, req.ToUserID, req.Amount)
	if err != nil {
		apperr.Log(r.Context(), "userHandler.adminTransferFunds", err)
		if errors.Is(err, errInsufficientBalance) || errors.Is(err, errSameUser) || errors.Is(err, errInvalidAmount) {
			httpx.WriteResponse(w, httpx.Response{
				Code:  http.StatusBadRequest,
				Error: err.Error(),
			})
			return
		}
		if errors.Is(err, storage.ErrNotFound) {
			httpx.WriteResponse(w, httpx.ErrRespNotFound)
			return
		}
		httpx.WriteResponse(w, httpx.ErrRespInternalServer)
		return
	}

	httpx.WriteResponse(w, httpx.Response{
		Code: http.StatusOK,
	})
}

// RoutesUser основные эндпоинты для управления настройками пользователя им самим и администратором, получением акций
func (h *Handler) RoutesUser(authChain alice.Chain, adminChain alice.Chain) http.Handler {
	mux := http.NewServeMux()
	mux.Handle("GET /me", authChain.ThenFunc(h.getUser))
	mux.Handle("PATCH /name", authChain.ThenFunc(h.patchUserName))
	mux.Handle("DELETE /me", authChain.ThenFunc(h.deleteUser))
	mux.Handle("PUT /me/avatar", authChain.ThenFunc(h.updateAvatar))
	mux.Handle("GET /me/freeCoin", authChain.ThenFunc(h.freeCoin))
	mux.Handle("GET /transactions", authChain.ThenFunc(h.getTransactions))

	// Административные методы
	mux.Handle("POST /admin/balance", adminChain.ThenFunc(h.adminChangeBalance))
	mux.Handle("POST /admin/transfer", adminChain.ThenFunc(h.adminTransferFunds))
	mux.Handle("POST /balance", adminChain.ThenFunc(h.adminChangeBalance))
	mux.Handle("POST /transfer", adminChain.ThenFunc(h.adminTransferFunds))

	return mux
}
