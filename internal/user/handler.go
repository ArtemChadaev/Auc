package user

import (
	"net/http"

	"github.com/ArtemChadaev/Auction/internal/addon/apperr"
	"github.com/ArtemChadaev/Auction/internal/addon/cfg"
	"github.com/ArtemChadaev/Auction/internal/addon/httpx"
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
func (h *Handler) get(w http.ResponseWriter, r *http.Request) {
	uid, err := cfg.GetUID(r.Context())
	if err != nil {
		apperr.Log(r.Context(), "getUser.GetUID", err)
		httpx.WriteErrResponse(w, err, httpx.ErrRespInvalidAuth)
		return
	}
	user, err := h.service.get(r.Context(), uid)
	if err != nil {
		apperr.Log(r.Context(), "getUser.serviceGetUser", err)
		httpx.WriteErrResponse(w, err, httpx.ErrRespInternalServer)
		return
	}
	httpx.WriteResponse(w, httpx.Response{Code: http.StatusOK, Data: user})
}

func (h *Handler) Router(authChain alice.Chain) http.Handler {
	mux := http.NewServeMux()
	mux.Handle("GET /me", authChain.ThenFunc(h.get))

	return mux
}
