package cart

// ItemResp 是购物车条目的视图，价格/库存实时来自商品表。
type ItemResp struct {
	ProductID   int64  `json:"product_id"`
	Name        string `json:"name"`
	ImageURL    string `json:"image_url"`
	PriceCents  int64  `json:"price_cents"`
	Quantity    int    `json:"quantity"`
	AmountCents int64  `json:"amount_cents"`
	Stock       int    `json:"stock"`
	Status      int8   `json:"status"`
	Available   bool   `json:"available"`
}

// CartResp 是整个购物车视图。
type CartResp struct {
	Items            []ItemResp `json:"items"`
	TotalQuantity    int        `json:"total_quantity"`
	TotalAmountCents int64      `json:"total_amount_cents"`
}

type AddItemReq struct {
	ProductID int64 `json:"product_id" binding:"required,gt=0"`
	Quantity  int   `json:"quantity" binding:"required,min=1,max=99"`
}

type UpdateItemReq struct {
	Quantity int `json:"quantity" binding:"min=0,max=99"`
}
