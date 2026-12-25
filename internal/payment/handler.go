package payment

import (
	"errors"
	"io"
	"net/http"

	"github.com/Ethan-y-free/shop-go/internal/order"
	"github.com/Ethan-y-free/shop-go/pkg/logger"
	"github.com/Ethan-y-free/shop-go/pkg/middleware"
	"github.com/Ethan-y-free/shop-go/pkg/response"
	"github.com/gin-gonic/gin"
)

const maxCallbackBody = 1 << 20 // 1MB

type Handler struct {
	svc *Service
}

func NewHandler(svc *Service) *Handler {
	return &Handler{svc: svc}
}

func (h *Handler) Create(c *gin.Context) {
	uid, ok := middleware.UserID(c)
	if !ok {
		response.Fail(c, http.StatusUnauthorized, "未登录")
		return
	}
	resp, err := h.svc.Create(c.Request.Context(), uid, c.Param("orderNo"))
	if err != nil {
		h.fail(c, err)
		return
	}
	response.OK(c, resp)
}

// Callback 不需要登录：渠道通过签名证明身份，而不是 JWT。
func (h *Handler) Callback(c *gin.Context) {
	body, err := io.ReadAll(io.LimitReader(c.Request.Body, maxCallbackBody))
	if err != nil {
		response.Fail(c, http.StatusBadRequest, "请求体读取失败")
		return
	}
	if err := h.svc.HandleCallback(c.Request.Context(), c.Param("provider"), body, c.GetHeader("X-Pay-Signature")); err != nil {
		h.fail(c, err)
		return
	}
	response.OK(c, gin.H{"received": true})
}

func (h *Handler) Get(c *gin.Context) {
	uid, ok := middleware.UserID(c)
	if !ok {
		response.Fail(c, http.StatusUnauthorized, "未登录")
		return
	}
	p, err := h.svc.Get(c.Request.Context(), uid, c.Param("paymentNo"))
	if err != nil {
		h.fail(c, err)
		return
	}
	response.OK(c, p)
}

func (h *Handler) fail(c *gin.Context, err error) {
	switch {
	case errors.Is(err, ErrInvalidParam), errors.Is(err, ErrInvalidSignature):
		response.Fail(c, http.StatusBadRequest, "参数不合法")
	case errors.Is(err, ErrNotFound):
		response.Fail(c, http.StatusNotFound, "支付单不存在")
	case errors.Is(err, ErrInvalidStatus):
		response.Fail(c, http.StatusConflict, "支付状态不允许该操作")
	case errors.Is(err, order.ErrNotFound):
		response.Fail(c, http.StatusNotFound, "订单不存在")
	case errors.Is(err, order.ErrInvalidStatus), errors.Is(err, order.ErrOrderCancelled):
		response.FailCode(c, http.StatusConflict, response.CodeOrderStatusInvalid, "订单状态不允许该操作")
	default:
		logger.Error("payment handler: unexpected error", "err", err)
		response.Fail(c, http.StatusInternalServerError, "服务器内部错误")
	}
}
