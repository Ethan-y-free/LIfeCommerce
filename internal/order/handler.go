package order

import (
	"errors"
	"net/http"

	"github.com/Ethan-y-free/shop-go/pkg/logger"
	"github.com/Ethan-y-free/shop-go/pkg/middleware"
	"github.com/Ethan-y-free/shop-go/pkg/response"
	"github.com/gin-gonic/gin"
)

type Handler struct {
	svc *Service
}

func NewHandler(svc *Service) *Handler {
	return &Handler{svc: svc}
}

// Create 支持 Idempotency-Key 请求头，重复提交返回同一张订单。
func (h *Handler) Create(c *gin.Context) {
	uid, ok := middleware.UserID(c)
	if !ok {
		response.Fail(c, http.StatusUnauthorized, "未登录")
		return
	}
	var req CreateOrderReq
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Fail(c, http.StatusBadRequest, "请求体格式错误")
		return
	}
	resp, err := h.svc.Create(c.Request.Context(), uid, &req, c.GetHeader("Idempotency-Key"))
	if err != nil {
		h.fail(c, err)
		return
	}
	response.Created(c, resp)
}

func (h *Handler) List(c *gin.Context) {
	uid, ok := middleware.UserID(c)
	if !ok {
		response.Fail(c, http.StatusUnauthorized, "未登录")
		return
	}
	var req ListOrdersReq
	if err := c.ShouldBindQuery(&req); err != nil {
		response.Fail(c, http.StatusBadRequest, "参数不合法")
		return
	}
	resp, err := h.svc.List(c.Request.Context(), uid, &req)
	if err != nil {
		h.fail(c, err)
		return
	}
	response.OK(c, resp)
}

func (h *Handler) Get(c *gin.Context) {
	uid, ok := middleware.UserID(c)
	if !ok {
		response.Fail(c, http.StatusUnauthorized, "未登录")
		return
	}
	resp, err := h.svc.Get(c.Request.Context(), uid, c.Param("orderNo"))
	if err != nil {
		h.fail(c, err)
		return
	}
	response.OK(c, resp)
}

func (h *Handler) Cancel(c *gin.Context) {
	uid, ok := middleware.UserID(c)
	if !ok {
		response.Fail(c, http.StatusUnauthorized, "未登录")
		return
	}
	resp, err := h.svc.Cancel(c.Request.Context(), uid, c.Param("orderNo"))
	if err != nil {
		h.fail(c, err)
		return
	}
	response.OK(c, resp)
}

func (h *Handler) AdminUpdateStatus(c *gin.Context) {
	var req UpdateStatusReq
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Fail(c, http.StatusBadRequest, "请求体格式错误")
		return
	}
	resp, err := h.svc.AdminUpdateStatus(c.Request.Context(), c.Param("orderNo"), req.Status)
	if err != nil {
		h.fail(c, err)
		return
	}
	response.OK(c, resp)
}

func (h *Handler) fail(c *gin.Context, err error) {
	switch {
	case errors.Is(err, ErrInvalidParam):
		response.Fail(c, http.StatusBadRequest, "参数不合法")
	case errors.Is(err, ErrNotFound):
		response.Fail(c, http.StatusNotFound, "订单不存在")
	case errors.Is(err, ErrInvalidStatus):
		response.FailCode(c, http.StatusConflict, response.CodeOrderStatusInvalid, "订单状态不允许该操作")
	case errors.Is(err, ErrInsufficientStock):
		response.FailCode(c, http.StatusConflict, response.CodeStockNotEnough, "库存不足")
	case errors.Is(err, ErrCouponUnavailable):
		response.FailCode(c, http.StatusBadRequest, response.CodeCouponUnavailable, "优惠券不可用")
	default:
		logger.Error("order handler: unexpected error", "err", err)
		response.Fail(c, http.StatusInternalServerError, "服务器内部错误")
	}
}
