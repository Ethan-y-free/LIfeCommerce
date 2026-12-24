package product

import "time"

type Category struct {
	ID        int64     `gorm:"primaryKey" json:"id"`
	Name      string    `gorm:"size:64;not null" json:"name"`
	Sort      int       `gorm:"not null;default:0" json:"sort"`
	Status    int8      `gorm:"not null;default:1" json:"status"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

type Product struct {
	ID          int64     `gorm:"primaryKey" json:"id"`
	CategoryID  int64     `gorm:"column:category_id;not null" json:"category_id"`
	Name        string    `gorm:"size:128;not null" json:"name"`
	Description string    `json:"description"`
	PriceCents  int64     `gorm:"column:price_cents;not null" json:"price_cents"`
	Stock       int       `gorm:"not null;default:0" json:"stock"`
	Status      int8      `gorm:"not null;default:1" json:"status"`
	ImageURL    string    `gorm:"column:image_url;size:512;not null;default:''" json:"image_url"`
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`
}

const (
	StatusOnSale  int8 = 1
	StatusOffSale int8 = 0
)
