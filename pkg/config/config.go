package config

import (
	"fmt"
	"os"
	"strconv"
	"time"
)

// Config 应用配置
type Config struct {
	Env            string
	HTTPAddr       string
	DBDSN          string
	RedisAddr      string
	RedisPassword  string
	JWTSecret      string
	RedisDB        int
	AccessTTL      time.Duration
	RefreshTTL     time.Duration
	LoginRateLimit int
}

// getEnv 读取环境变量，为空时返回默认值
func getEnv(key, defaultVal string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return defaultVal
}

// Load 从环境变量加载配置，未设置时使用本地默认值
func Load() (*Config, error) {
	cfg := &Config{
		Env:           getEnv("ENV", "local"),
		HTTPAddr:      getEnv("HTTP_ADDR", ":8080"),
		DBDSN:         getEnv("DB_DSN", "root:root@tcp(127.0.0.1:3306)/app?charset=utf8mb4&parseTime=True&loc=Local"),
		RedisAddr:     getEnv("REDIS_ADDR", "127.0.0.1:6379"),
		RedisPassword: getEnv("REDIS_PASSWORD", ""),
		JWTSecret:     getEnv("JWT_SECRET", "dev-secret-change-me"),
	}

	redisDBStr := getEnv("REDIS_DB", "0")
	redisDB, err := strconv.Atoi(redisDBStr)
	if err != nil {
		return nil, fmt.Errorf("invalid REDIS_DB %q: %w", redisDBStr, err)
	}
	cfg.RedisDB = redisDB

	accessTTLStr := getEnv("ACCESS_TTL", "15m")
	accessTTL, err := time.ParseDuration(accessTTLStr)
	if err != nil {
		return nil, fmt.Errorf("invalid ACCESS_TTL %q: %w", accessTTLStr, err)
	}
	if accessTTL <= 0 {
		return nil, fmt.Errorf("invalid ACCESS_TTL %q: must be positive", accessTTLStr)
	}
	cfg.AccessTTL = accessTTL

	refreshTTLStr := getEnv("REFRESH_TTL", "168h")
	refreshTTL, err := time.ParseDuration(refreshTTLStr)
	if err != nil {
		return nil, fmt.Errorf("invalid REFRESH_TTL %q: %w", refreshTTLStr, err)
	}
	if refreshTTL <= 0 {
		return nil, fmt.Errorf("invalid REFRESH_TTL %q: must be positive", refreshTTLStr)
	}
	cfg.RefreshTTL = refreshTTL

	rateLimitStr := getEnv("LOGIN_RATE_LIMIT", "20")
	rateLimit, err := strconv.Atoi(rateLimitStr)
	if err != nil {
		return nil, fmt.Errorf("invalid LOGIN_RATE_LIMIT %q: %w", rateLimitStr, err)
	}
	if rateLimit <= 0 {
		return nil, fmt.Errorf("invalid LOGIN_RATE_LIMIT %q: must be positive", rateLimitStr)
	}
	cfg.LoginRateLimit = rateLimit

	return cfg, nil
}
