package coupon

import "time"

type CreateCouponReq struct {
	Code           string    `json:"code" binding:"required,max=32"`
	Name           string    `json:"name" binding:"required,max=64"`
	Type           string    `json:"type" binding:"required,oneof=fixed percent"`
	Value          int64     `json:"value" binding:"required,gt=0"`
	MinAmountCents int64     `json:"min_amount_cents" binding:"gte=0"`
	Total          int       `json:"total" binding:"required,gt=0"`
	PerUserLimit   int       `json:"per_user_limit" binding:"omitempty,min=1,max=1"`
	StartAt        time.Time `json:"start_at" binding:"required"`
	EndAt          time.Time `json:"end_at" binding:"required"`
}

type CouponResp struct {
	ID             int64     `json:"id"`
	Code           string    `json:"code"`
	Name           string    `json:"name"`
	Type           string    `json:"type"`
	Value          int64     `json:"value"`
	MinAmountCents int64     `json:"min_amount_cents"`
	Total          int       `json:"total"`
	Used           int       `json:"used"`
	StartAt        time.Time `json:"start_at"`
	EndAt          time.Time `json:"end_at"`
}

func ToCouponResp(c *Coupon) CouponResp {
	return CouponResp{
		ID:             c.ID,
		Code:           c.Code,
		Name:           c.Name,
		Type:           c.Type,
		Value:          c.Value,
		MinAmountCents: c.MinAmountCents,
		Total:          c.Total,
		Used:           c.Used,
		StartAt:        c.StartAt,
		EndAt:          c.EndAt,
	}
}
