// gin的创建 + 注册分配
package app

import (
	"context"
	"fmt"
	"net/http"
	"time"

	"github.com/Ethan-y-free/shop-go/internal/cart"
	"github.com/Ethan-y-free/shop-go/internal/coupon"
	"github.com/Ethan-y-free/shop-go/internal/order"
	"github.com/Ethan-y-free/shop-go/internal/payment"
	"github.com/Ethan-y-free/shop-go/internal/product"
	"github.com/Ethan-y-free/shop-go/internal/user"
	"github.com/Ethan-y-free/shop-go/pkg/cache"
	"github.com/Ethan-y-free/shop-go/pkg/config"
	"github.com/Ethan-y-free/shop-go/pkg/database"
	"github.com/Ethan-y-free/shop-go/pkg/jwt"
	"github.com/Ethan-y-free/shop-go/pkg/logger"
	"github.com/Ethan-y-free/shop-go/pkg/middleware"
	"github.com/gin-gonic/gin"
	"golang.org/x/crypto/bcrypt"
	"gorm.io/gorm"
)

type App struct {
	cfg        *config.Config
	db         *gorm.DB
	cache      *cache.Cache
	engine     *gin.Engine
	jwtManager *jwt.Manager
	orderSvc   *order.Service
}

func (a *App) registerRoutes() {
	a.engine.GET("/healthz", a.healthz)

	userRepo := user.NewRepository(a.db)
	userSvc := user.NewService(userRepo, a.jwtManager, bcrypt.DefaultCost)
	userHandler := user.NewHandler(userSvc)

	productRepo := product.NewRepository(a.db)
	productSvc := product.NewService(productRepo, a.cache)
	productHandler := product.NewHandler(productSvc)

	cartSvc := cart.NewService(cart.NewRedisStore(a.cache), productRepo)
	cartHandler := cart.NewHandler(cartSvc)

	couponRepo := coupon.NewRepository(a.db)
	couponSvc := coupon.NewService(a.db, couponRepo)
	couponHandler := coupon.NewHandler(couponSvc)

	orderRepo := order.NewRepository(a.db)
	stockRepo := product.NewStockRepository(a.db)
	orderSvc := order.NewService(a.db, orderRepo, stockRepo, couponSvc, 30*time.Minute)
	orderSvc.SetProductCacheInvalidator(productSvc)
	orderHandler := order.NewHandler(orderSvc)

	payRepo := payment.NewRepository(a.db)
	payProvider := payment.NewMockProvider(a.cfg.JWTSecret)
	paySvc := payment.NewService(a.db, payProvider, payRepo, orderSvc)
	orderSvc.SetPaymentRefunder(paySvc)
	payHandler := payment.NewHandler(paySvc)

	a.orderSvc = orderSvc

	v1 := a.engine.Group("/api/v1")
	v1.POST("/auth/register", middleware.RateLimit(a.cache, "register", a.cfg.LoginRateLimit, time.Minute), userHandler.Register)
	v1.POST("/auth/login", middleware.RateLimit(a.cache, "login", a.cfg.LoginRateLimit, time.Minute), userHandler.Login)
	v1.POST("/auth/refresh", middleware.RateLimit(a.cache, "refresh", a.cfg.LoginRateLimit, time.Minute), userHandler.Refresh)

	v1.GET("/categories", productHandler.ListCategories)
	v1.GET("/products", productHandler.ListProducts)
	v1.GET("/products/:id", productHandler.GetProduct)
	v1.POST("/payments/callback/:provider", payHandler.Callback)

	authed := v1.Group("", middleware.Auth(a.jwtManager))
	authed.GET("/users/me", userHandler.Me)
	authed.POST("/auth/logout", userHandler.Logout)

	authed.GET("/cart", cartHandler.Get)
	authed.POST("/cart/items", cartHandler.Add)
	authed.PUT("/cart/items/:productID", cartHandler.Update)
	authed.DELETE("/cart/items/:productID", cartHandler.Remove)
	authed.DELETE("/cart", cartHandler.Clear)

	authed.POST("/coupons/:code/claim", couponHandler.Claim)
	authed.GET("/coupons/mine", couponHandler.Mine)

	authed.POST("/orders", orderHandler.Create)
	authed.GET("/orders", orderHandler.List)
	authed.GET("/orders/:orderNo", orderHandler.Get)
	authed.POST("/orders/:orderNo/cancel", orderHandler.Cancel)
	authed.POST("/orders/:orderNo/payment", payHandler.Create)
	authed.GET("/payments/:paymentNo", payHandler.Get)

	admin := authed.Group("/admin", middleware.RequireRole(user.RoleAdmin))
	admin.POST("/categories", productHandler.CreateCategory)
	admin.PUT("/categories/:id", productHandler.UpdateCategory)
	admin.DELETE("/categories/:id", productHandler.DeleteCategory)
	admin.POST("/products", productHandler.CreateProduct)
	admin.PUT("/products/:id", productHandler.UpdateProduct)
	admin.DELETE("/products/:id", productHandler.DeleteProduct)
	admin.POST("/coupons", couponHandler.Create)
	admin.PUT("/orders/:orderNo/status", orderHandler.AdminUpdateStatus)
}

func (a *App) healthz(c *gin.Context) {
	ctx, cancel := context.WithTimeout(c.Request.Context(), 2*time.Second)
	defer cancel()

	sqlDB, err := a.db.DB()
	if err != nil {
		logger.Error("healthz: get db", "error", err)
		c.JSON(http.StatusServiceUnavailable, gin.H{"status": "unavailable"})
		return
	}
	if err := sqlDB.PingContext(ctx); err != nil {
		logger.Error("healthz: ping mysql", "error", err)
		c.JSON(http.StatusServiceUnavailable, gin.H{"status": "unavailable"})
		return
	}

	if err := a.cache.Ping(ctx); err != nil {
		logger.Error("healthz: ping redis", "error", err)
		c.JSON(http.StatusServiceUnavailable, gin.H{"status": "unavailable"})
		return
	}

	c.JSON(http.StatusOK, gin.H{"status": "ok"})
}

func (a *App) Run(ctx context.Context) error {
	srv := &http.Server{
		Addr:    a.cfg.HTTPAddr,
		Handler: a.engine,
	}

	errCh := make(chan error, 1)
	go func() {
		if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			errCh <- err
		}
	}()

	go a.runOrderSweeper(ctx)

	select {
	case <-ctx.Done():
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		if err := srv.Shutdown(shutdownCtx); err != nil {
			return fmt.Errorf("server shutdown: %w", err)
		}
		return nil
	case err := <-errCh:
		return fmt.Errorf("server listen: %w", err)
	}
}

func (a *App) runOrderSweeper(ctx context.Context) {
	ticker := time.NewTicker(30 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			n, err := a.orderSvc.CancelExpired(ctx, 100)
			if err != nil {
				logger.Error("order sweep: cancel expired failed", "err", err)
				continue
			}
			if n > 0 {
				logger.Info("order sweep: expired orders cancelled", "count", n)
			}
		}
	}
}

func (a *App) Close() {
	if a.cache != nil {
		_ = a.cache.Close()
	}
	if a.db != nil {
		_ = database.Close(a.db)
	}
}

func New(cfg *config.Config) (*App, error) {
	db, err := database.Open(cfg)
	if err != nil {
		return nil, fmt.Errorf("open db: %w", err)
	}

	c, err := cache.New(cfg.RedisAddr, cfg.RedisPassword, cfg.RedisDB)
	if err != nil {
		_ = database.Close(db)
		return nil, fmt.Errorf("open cache: %w", err)
	}

	engine := gin.New()
	engine.Use(gin.Logger(), gin.Recovery())

	app := &App{
		cfg:        cfg,
		db:         db,
		cache:      c,
		engine:     engine,
		jwtManager: jwt.NewManager(cfg.JWTSecret, cfg.AccessTTL, cfg.RefreshTTL, c),
	}

	app.registerRoutes()

	return app, nil
}
