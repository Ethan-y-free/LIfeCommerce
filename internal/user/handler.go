package user

import (
	"errors"
	"net/http"

	"github.com/Ethan-y-free/shop-go/pkg/logger"
	"github.com/Ethan-y-free/shop-go/pkg/middleware"
	"github.com/Ethan-y-free/shop-go/pkg/response"
	"github.com/gin-gonic/gin"
)

// Handler 承接用户模块的 HTTP 请求。
type Handler struct {
	svc *Service
}

func NewHandler(svc *Service) *Handler {
	return &Handler{svc: svc}
}

func (h *Handler) Register(c *gin.Context) {
	var req RegisterReq
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Fail(c, http.StatusBadRequest, "请求体格式错误")
		return
	}

	resp, err := h.svc.Register(c.Request.Context(), &req)
	if err != nil {
		h.fail(c, err)
		return
	}
	response.Created(c, resp)
}

func (h *Handler) Login(c *gin.Context) {
	var req LoginReq
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Fail(c, http.StatusBadRequest, "请求体格式错误")
		return
	}

	resp, err := h.svc.Login(c.Request.Context(), &req)
	if err != nil {
		h.fail(c, err)
		return
	}
	response.OK(c, resp)
}

func (h *Handler) Refresh(c *gin.Context) {
	var req RefreshReq
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Fail(c, http.StatusBadRequest, "请求体格式错误")
		return
	}

	resp, err := h.svc.Refresh(c.Request.Context(), req.RefreshToken)
	if err != nil {
		h.fail(c, err)
		return
	}
	response.OK(c, resp)
}

func (h *Handler) Logout(c *gin.Context) {
	if _, ok := middleware.UserID(c); !ok {
		response.Fail(c, http.StatusUnauthorized, "未登录")
		return
	}

	var req LogoutReq
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Fail(c, http.StatusBadRequest, "请求体格式错误")
		return
	}

	accessToken := middleware.Bearer(c)
	if err := h.svc.Logout(c.Request.Context(), accessToken, req.RefreshToken); err != nil {
		h.fail(c, err)
		return
	}
	response.OK(c, gin.H{"logged_out": true})
}

func (h *Handler) Me(c *gin.Context) {
	userID, ok := middleware.UserID(c)
	if !ok {
		response.Fail(c, http.StatusUnauthorized, "未登录")
		return
	}

	resp, err := h.svc.Me(c.Request.Context(), userID)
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
	case errors.Is(err, ErrEmailExists):
		response.Fail(c, http.StatusConflict, "邮箱已注册")
	case errors.Is(err, ErrInvalidCredentials):
		response.Fail(c, http.StatusUnauthorized, "邮箱或密码错误")
	case errors.Is(err, ErrInvalidToken):
		response.Fail(c, http.StatusUnauthorized, "登录已过期，请重新登录")
	case errors.Is(err, ErrInactive):
		response.Fail(c, http.StatusForbidden, "账号已被禁用")
	case errors.Is(err, ErrNotFound):
		response.Fail(c, http.StatusNotFound, "用户不存在")
	default:
		logger.Error("user handler: unexpected error", "err", err)
		response.Fail(c, http.StatusInternalServerError, "服务器内部错误")
	}
}
