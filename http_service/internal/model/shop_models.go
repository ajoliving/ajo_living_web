// Retail catalogue, merchant ownership, and order snapshots.
package model

import "time"

const (
	ShopMerchantFirstParty = "first_party"
	ShopOrderPlaced        = "placed"
	ShopOrderShipped       = "shipped"
	ShopOrderDelivered     = "delivered"
	ShopOrderCancelled     = "cancelled"
	ShopPaymentCOD         = "cash_on_delivery"
)

type ShopMerchant struct {
	ID   int64  `gorm:"primaryKey"`
	Code string `gorm:"size:64;not null;uniqueIndex"`
	Name string `gorm:"size:160;not null"`
	Kind string `gorm:"size:24;not null"`
}

type ShopProduct struct {
	ID            int64        `json:"-" gorm:"primaryKey"`
	PublicID      string       `json:"id" gorm:"size:26;not null;uniqueIndex"`
	MerchantID    int64        `json:"-" gorm:"not null;uniqueIndex:uk_shop_merchant_sku"`
	Merchant      ShopMerchant `json:"-" gorm:"constraint:OnDelete:RESTRICT"`
	SKU           string       `json:"sku" gorm:"size:64;not null;uniqueIndex:uk_shop_merchant_sku"`
	NameZH        string       `json:"name_zh" gorm:"size:160;not null"`
	NameEN        string       `json:"name_en" gorm:"size:160;not null"`
	CategoryZH    string       `json:"category_zh" gorm:"size:80;not null"`
	CategoryEN    string       `json:"category_en" gorm:"size:80;not null"`
	DescriptionZH string       `json:"description_zh" gorm:"type:text;not null"`
	DescriptionEN string       `json:"description_en" gorm:"type:text;not null"`
	ImageURL      string       `json:"image_url" gorm:"size:512;not null"`
	PriceCents    int64        `json:"price_cents" gorm:"not null;check:shop_price_positive,price_cents > 0"`
	Stock         int          `json:"stock" gorm:"not null;check:shop_stock_non_negative,stock >= 0"`
	Published     bool         `json:"published" gorm:"not null;index"`
	Revision      int64        `json:"revision" gorm:"not null"`
	CreatedAt     time.Time    `json:"-"`
	UpdatedAt     time.Time    `json:"-"`
}

type ShopOrder struct {
	ID            int64           `json:"-" gorm:"primaryKey"`
	PublicID      string          `json:"id" gorm:"size:26;not null;uniqueIndex"`
	MerchantID    int64           `json:"-" gorm:"not null;index"`
	Merchant      ShopMerchant    `json:"-" gorm:"constraint:OnDelete:RESTRICT"`
	BuyerID       int64           `json:"-" gorm:"not null;uniqueIndex:uk_shop_buyer_request"`
	RequestKey    string          `json:"-" gorm:"size:64;not null;uniqueIndex:uk_shop_buyer_request"`
	RequestHash   string          `json:"-" gorm:"size:64;not null"`
	Status        string          `json:"status" gorm:"size:24;not null"`
	PaymentMethod string          `json:"payment_method" gorm:"size:24;not null"`
	PaidAt        *time.Time      `json:"paid_at,omitempty"`
	TotalCents    int64           `json:"total_cents" gorm:"not null"`
	Recipient     string          `json:"recipient" gorm:"size:80;not null"`
	Phone         string          `json:"phone" gorm:"size:32;not null"`
	Address       string          `json:"address" gorm:"size:300;not null"`
	Tracking      string          `json:"tracking" gorm:"size:120;not null"`
	Items         []ShopOrderItem `json:"items"`
	CreatedAt     time.Time       `json:"created_at"`
	UpdatedAt     time.Time       `json:"-"`
}

type ShopOrderItem struct {
	ID             int64       `json:"-" gorm:"primaryKey"`
	ShopOrderID    int64       `json:"-" gorm:"not null;index"`
	ProductID      int64       `json:"-" gorm:"not null"`
	Product        ShopProduct `json:"-" gorm:"constraint:OnDelete:RESTRICT"`
	SKU            string      `json:"sku" gorm:"size:64;not null"`
	NameZH         string      `json:"name_zh" gorm:"size:160;not null"`
	NameEN         string      `json:"name_en" gorm:"size:160;not null"`
	UnitPriceCents int64       `json:"unit_price_cents" gorm:"not null"`
	Quantity       int         `json:"quantity" gorm:"not null"`
}
