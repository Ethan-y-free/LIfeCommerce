package order

import "time"

type CreateItemReq struct {
	ProductID int64 `json:"product_id" binding:"required,gt=0"`
	Quantity  int   `json:"quantity" binding:"required,gt=0,lte=99"`
}

type CreateOrderReq struct {
	Items      []CreateItemReq `json:"items" binding:"required,min=1,max=20,dive"`
	CouponCode string          `json:"coupon_code" binding:"max=32"`
	Remark     string          `json:"remark" binding:"max=255"`
}

type ListOrdersReq struct {
	Page     int    `form:"page"`
	PageSize int    `form:"page_size"`
	Status   string `form:"status" binding:"omitempty,oneof=pending_payment paid shipped completed cancelled"`
}

type UpdateStatusReq struct {
	Status string `json:"status" binding:"required"`
}

type ItemResp struct {
	ProductID   int64  `json:"product_id"`
	ProductName string `json:"product_name"`
	PriceCents  int64  `json:"price_cents"`
	Quantity    int    `json:"quantity"`
	AmountCents int64  `json:"amount_cents"`
}

type OrderResp struct {
	OrderNo          string     `json:"order_no"`
	Status           string     `json:"status"`
	TotalAmountCents int64      `json:"total_amount_cents"`
	DiscountCents    int64      `json:"discount_cents"`
	PayAmountCents   int64      `json:"pay_amount_cents"`
	CouponID         *int64     `json:"coupon_id,omitempty"`
	Remark           string     `json:"remark,omitempty"`
	ExpiresAt        time.Time  `json:"expires_at"`
	PaidAt           *time.Time `json:"paid_at,omitempty"`
	CreatedAt        time.Time  `json:"created_at"`
	Items            []ItemResp `json:"items"`
}

type ListOrdersResp struct {
	Items    []OrderResp `json:"items"`
	Page     int         `json:"page"`
	PageSize int         `json:"page_size"`
	Total    int64       `json:"total"`
}

func ToOrderResp(o *Order) *OrderResp {
	resp := &OrderResp{
		OrderNo:          o.OrderNo,
		Status:           o.Status,
		TotalAmountCents: o.TotalAmountCents,
		DiscountCents:    o.DiscountCents,
		PayAmountCents:   o.PayAmountCents,
		CouponID:         o.CouponID,
		Remark:           o.Remark,
		ExpiresAt:        o.ExpiresAt,
		PaidAt:           o.PaidAt,
		CreatedAt:        o.CreatedAt,
		Items:            make([]ItemResp, 0, len(o.Items)),
	}
	for _, it := range o.Items {
		resp.Items = append(resp.Items, ItemResp{
			ProductID:   it.ProductID,
			ProductName: it.ProductName,
			PriceCents:  it.PriceCents,
			Quantity:    it.Quantity,
			AmountCents: it.AmountCents,
		})
	}
	return resp
}
