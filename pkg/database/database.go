// pkg/database/database.go
package database

import (
	"context"
	"fmt"
	"time"

	"github.com/Ethan-y-free/shop-go/pkg/config"

	"gorm.io/driver/mysql"
	"gorm.io/gorm"
)

// 连接池参数（可按需调整，或后续也抽到 config 里）
const (
	maxOpenConns    = 25
	maxIdleConns    = 10
	connMaxLifetime = time.Hour
)

// Open 根据配置打开 MySQL 连接，配置连接池并做一次 Ping 校验。
func Open(cfg *config.Config) (*gorm.DB, error) {
	db, err := gorm.Open(mysql.Open(cfg.DBDSN), &gorm.Config{})
	if err != nil {
		return nil, fmt.Errorf("gorm open mysql: %w", err)
	}

	sqlDB, err := db.DB()
	if err != nil {
		return nil, fmt.Errorf("get *sql.DB from gorm: %w", err)
	}

	// 连接池配置
	sqlDB.SetMaxOpenConns(maxOpenConns)       // 最大打开连接数
	sqlDB.SetMaxIdleConns(maxIdleConns)       // 最大空闲连接数
	sqlDB.SetConnMaxLifetime(connMaxLifetime) // 连接最长存活时间，避免被 MySQL 端超时断开

	// 启动时 Ping 一次，尽早暴露 DSN 错误 / 网络不通 / 认证失败
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := sqlDB.PingContext(ctx); err != nil {
		// Ping 失败时把已建立的连接池关掉，避免泄漏
		_ = sqlDB.Close()
		return nil, fmt.Errorf("ping mysql: %w", err)
	}

	return db, nil
}

// Close 关闭底层连接池。
func Close(db *gorm.DB) error {
	if db == nil {
		return nil
	}
	sqlDB, err := db.DB()
	if err != nil {
		return fmt.Errorf("get *sql.DB from gorm: %w", err)
	}
	return sqlDB.Close()
} // pkg/database/database.go
