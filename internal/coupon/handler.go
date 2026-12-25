package coupon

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

func (h *Handler) Create(c *gin.Context) {
	var req CreateCouponReq
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Fail(c, http.StatusBadRequest, "请求体格式错误")
		return
	}
	cp, err := h.svc.Create(c.Request.Context(), &req)
	if err != nil {
		h.fail(c, err)
		return
	}
	response.Created(c, ToCouponResp(cp))
}

func (h *Handler) Claim(c *gin.Context) {
	uid, ok := middleware.UserID(c)
	if !ok {
		response.Fail(c, http.StatusUnauthorized, "未登录")
		return
	}
	cp, err := h.svc.Claim(c.Request.Context(), uid, c.Param("code"))
	if err != nil {
		h.fail(c, err)
		return
	}
	response.OK(c, ToCouponResp(cp))
}

func (h *Handler) Mine(c *gin.Context) {
	uid, ok := middleware.UserID(c)
	if !ok {
		response.Fail(c, http.StatusUnauthorized, "未登录")
		return
	}
	rows, err := h.svc.Mine(c.Request.Context(), uid)
	if err != nil {
		h.fail(c, err)
		return
	}
	if rows == nil {
		rows = make([]MineItem, 0)
	}
	response.OK(c, rows)
}

func (h *Handler) fail(c *gin.Context, err error) {
	switch {
	case errors.Is(err, ErrInvalidParam):
		response.Fail(c, http.StatusBadRequest, "参数不合法")
	case errors.Is(err, ErrNotFound):
		response.Fail(c, http.StatusNotFound, "优惠券不存在")
	case errors.Is(err, ErrCouponExists):
		response.Fail(c, http.StatusConflict, "优惠券码已存在")
	case errors.Is(err, ErrAlreadyClaimed):
		response.Fail(c, http.StatusConflict, "已领取过该优惠券")
	case errors.Is(err, ErrUnavailable):
		response.FailCode(c, http.StatusBadRequest, response.CodeCouponUnavailable, "优惠券不可用")
	default:
		logger.Error("coupon handler: unexpected error", "err", err)
		response.Fail(c, http.StatusInternalServerError, "服务器内部错误")
	}
}
