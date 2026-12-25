package cart

import (
	"errors"
	"net/http"
	"strconv"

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

func (h *Handler) Get(c *gin.Context) {
	uid, ok := middleware.UserID(c)
	if !ok {
		response.Fail(c, http.StatusUnauthorized, "未登录")
		return
	}
	resp, err := h.svc.Get(c.Request.Context(), uid)
	if err != nil {
		h.fail(c, err)
		return
	}
	response.OK(c, resp)
}

func (h *Handler) Add(c *gin.Context) {
	uid, ok := middleware.UserID(c)
	if !ok {
		response.Fail(c, http.StatusUnauthorized, "未登录")
		return
	}
	var req AddItemReq
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Fail(c, http.StatusBadRequest, "请求体格式错误")
		return
	}
	resp, err := h.svc.Add(c.Request.Context(), uid, req.ProductID, req.Quantity)
	if err != nil {
		h.fail(c, err)
		return
	}
	response.OK(c, resp)
}

func (h *Handler) Update(c *gin.Context) {
	uid, ok := middleware.UserID(c)
	if !ok {
		response.Fail(c, http.StatusUnauthorized, "未登录")
		return
	}
	productID, ok := parseProductID(c)
	if !ok {
		return
	}
	var req UpdateItemReq
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Fail(c, http.StatusBadRequest, "请求体格式错误")
		return
	}
	resp, err := h.svc.Update(c.Request.Context(), uid, productID, req.Quantity)
	if err != nil {
		h.fail(c, err)
		return
	}
	response.OK(c, resp)
}

func (h *Handler) Remove(c *gin.Context) {
	uid, ok := middleware.UserID(c)
	if !ok {
		response.Fail(c, http.StatusUnauthorized, "未登录")
		return
	}
	productID, ok := parseProductID(c)
	if !ok {
		return
	}
	resp, err := h.svc.Remove(c.Request.Context(), uid, productID)
	if err != nil {
		h.fail(c, err)
		return
	}
	response.OK(c, resp)
}

func (h *Handler) Clear(c *gin.Context) {
	uid, ok := middleware.UserID(c)
	if !ok {
		response.Fail(c, http.StatusUnauthorized, "未登录")
		return
	}
	if err := h.svc.Clear(c.Request.Context(), uid); err != nil {
		h.fail(c, err)
		return
	}
	response.OK(c, gin.H{"cleared": true})
}

func parseProductID(c *gin.Context) (int64, bool) {
	id, err := strconv.ParseInt(c.Param("productID"), 10, 64)
	if err != nil || id <= 0 {
		response.Fail(c, http.StatusBadRequest, "参数不合法")
		return 0, false
	}
	return id, true
}

func (h *Handler) fail(c *gin.Context, err error) {
	switch {
	case errors.Is(err, ErrInvalidParam):
		response.Fail(c, http.StatusBadRequest, "参数不合法")
	case errors.Is(err, ErrNotFound):
		response.Fail(c, http.StatusNotFound, "商品不存在")
	case errors.Is(err, ErrInsufficientStock):
		response.FailCode(c, http.StatusConflict, response.CodeStockNotEnough, "库存不足")
	default:
		logger.Error("cart handler: unexpected error", "err", err)
		response.Fail(c, http.StatusInternalServerError, "服务器内部错误")
	}
}
