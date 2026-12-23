package pay

import (
	"errors"
	"net/http"
	"strings"
	"uuid"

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

func (h *Handler) Router(authChain alice.Chain, adminChain alice.Chain) http.Handler {
	mux := http.NewServeMux()
	mux.Handle("GET /me", authChain.ThenFunc(h.get))

	return mux
}
