// Retail catalogue, merchant ownership, and order snapshots.
package model

import (
	"time"

	"gorm.io/datatypes"
)

const (
	ShopMerchantFirstParty = "first_party"
	ShopOrderPlaced        = "placed"
	ShopOrderShipped       = "shipped"
	ShopOrderDelivered     = "delivered"
	ShopOrderCancelled     = "cancelled"
	ShopOrderReadyPickup   = "ready_for_pickup"
	ShopOrderCollected     = "collected"
	ShopDelivery           = "delivery"
	ShopStorePickup        = "store_pickup"
	ShopSFPickup           = "sf_pickup"
	ShopPaymentCOD         = "cash_on_delivery"
	ShopPaymentEasyLink    = "easylink"
	ShopPaymentPoints      = "ajo_points"
	ShopPaymentPending     = "pending"
	ShopPaymentPaid        = "paid"
	ShopPaymentFailed      = "failed"
	ShopPaymentClosed      = "closed"
	ShopPaymentRefunded    = "refunded"
	ShopRefundPending      = "pending"
	ShopRefundSucceeded    = "succeeded"
	ShopRefundFailed       = "failed"
	ShopRefundClosed       = "closed"
	ShopRefundManual       = "manual"
)

type ShopMerchant struct {
	ID   int64  `gorm:"primaryKey"`
	Code string `gorm:"size:64;not null;uniqueIndex"`
	Name string `gorm:"size:160;not null"`
	Kind string `gorm:"size:24;not null"`
}

type ShopProduct struct {
	ID                 int64                `json:"-" gorm:"primaryKey"`
	PublicID           string               `json:"id" gorm:"size:26;not null;uniqueIndex"`
	MerchantID         int64                `json:"-" gorm:"not null;uniqueIndex:uk_shop_merchant_sku"`
	Merchant           ShopMerchant         `json:"-" gorm:"constraint:OnDelete:RESTRICT"`
	SKU                string               `json:"sku" gorm:"size:64;not null;uniqueIndex:uk_shop_merchant_sku"`
	NameZH             string               `json:"name_zh" gorm:"size:160;not null"`
	NameEN             string               `json:"name_en" gorm:"size:160;not null"`
	CategoryZH         string               `json:"category_zh" gorm:"size:80;not null"`
	CategoryEN         string               `json:"category_en" gorm:"size:80;not null"`
	DescriptionZH      string               `json:"description_zh" gorm:"type:text;not null"`
	DescriptionEN      string               `json:"description_en" gorm:"type:text;not null"`
	ImageURL           string               `json:"image_url" gorm:"size:512;not null"`
	PriceCents         int64                `json:"price_cents" gorm:"not null;check:shop_price_positive,price_cents > 0"`
	Details            ShopProductDetails   `json:"details" gorm:"embedded"`
	Categories         []ShopCategory       `json:"categories,omitempty" gorm:"many2many:shop_product_categories"`
	Variants           []ShopProductVariant `json:"variants,omitempty" gorm:"foreignKey:ProductID;constraint:OnDelete:RESTRICT"`
	HasVariants        bool                 `json:"has_variants,omitempty" gorm:"-"`
	SmartClubProductID *string              `json:"smartclub_product_id,omitempty" gorm:"column:smart_club_product_id;size:18;uniqueIndex:uk_shop_smartclub_product_id"`
	Stock              int                  `json:"stock" gorm:"not null;check:shop_stock_non_negative,stock >= 0"`
	Published          bool                 `json:"published" gorm:"not null;index"`
	ViewCount          int64                `json:"view_count" gorm:"not null;default:0"`
	SoldCount          int64                `json:"sold_count" gorm:"->;-:migration"`
	Revision           int64                `json:"revision" gorm:"not null"`
	CreatedAt          time.Time            `json:"-"`
	UpdatedAt          time.Time            `json:"-"`
}

// ShopCategory is a merchant-owned node in the product classification tree.
type ShopCategory struct {
	ID                  int64         `json:"-" gorm:"primaryKey"`
	PublicID            string        `json:"id" gorm:"size:26;not null;uniqueIndex"`
	MerchantID          int64         `json:"-" gorm:"not null;index"`
	Merchant            ShopMerchant  `json:"-" gorm:"constraint:OnDelete:RESTRICT"`
	ParentID            *int64        `json:"-" gorm:"index"`
	Parent              *ShopCategory `json:"-" gorm:"constraint:OnDelete:RESTRICT"`
	NameZH              string        `json:"name_zh" gorm:"size:80;not null"`
	NameEN              string        `json:"name_en" gorm:"size:80;not null"`
	SortOrder           int           `json:"sort_order" gorm:"not null"`
	SmartClubCategoryID *string       `json:"smartclub_category_id,omitempty" gorm:"column:smart_club_category_id;size:18;uniqueIndex"`
}

// ShopProductVariant owns its sale price and online inventory.
type ShopProductVariant struct {
	ID                  int64   `json:"-" gorm:"primaryKey"`
	PublicID            string  `json:"id" gorm:"size:26;not null;uniqueIndex"`
	ProductID           int64   `json:"-" gorm:"not null;index"`
	MerchantID          int64   `json:"-" gorm:"not null;uniqueIndex:uk_shop_variant_merchant_sku"`
	SKU                 string  `json:"sku" gorm:"size:64;not null;uniqueIndex:uk_shop_variant_merchant_sku"`
	NameZH              string  `json:"name_zh" gorm:"size:120;not null"`
	NameEN              string  `json:"name_en" gorm:"size:120;not null"`
	Barcode             string  `json:"barcode,omitempty" gorm:"size:64"`
	PriceCents          int64   `json:"price_cents" gorm:"not null;check:shop_variant_price_positive,price_cents > 0"`
	CompareAtPriceCents int64   `json:"compare_at_price_cents"`
	Stock               int     `json:"stock" gorm:"not null;check:shop_variant_stock_non_negative,stock >= 0"`
	Active              bool    `json:"active" gorm:"not null"`
	SortOrder           int     `json:"sort_order" gorm:"not null"`
	SmartClubVariantID  *string `json:"smartclub_variant_id,omitempty" gorm:"column:smart_club_variant_id;size:18;uniqueIndex"`
}

// ShopProductDetails preserves catalogue information independently of the order price.
type ShopProductDetails struct {
	Brand               string                      `json:"brand" gorm:"size:120"`
	ModelNumber         string                      `json:"model_number" gorm:"size:120"`
	CompareAtPriceCents int64                       `json:"compare_at_price_cents"`
	WarrantyZH          string                      `json:"warranty_zh" gorm:"type:text"`
	WarrantyEN          string                      `json:"warranty_en" gorm:"type:text"`
	GalleryURLs         datatypes.JSONSlice[string] `json:"gallery_urls" gorm:"column:gallery_urls"`
}

type ShopOrder struct {
	ID                 int64           `json:"-" gorm:"primaryKey"`
	PublicID           string          `json:"id" gorm:"size:26;not null;uniqueIndex"`
	MerchantID         int64           `json:"-" gorm:"not null;index"`
	Merchant           ShopMerchant    `json:"-" gorm:"constraint:OnDelete:RESTRICT"`
	BuyerID            int64           `json:"-" gorm:"not null;uniqueIndex:uk_shop_buyer_request"`
	RequestKey         string          `json:"-" gorm:"size:64;not null;uniqueIndex:uk_shop_buyer_request"`
	RequestHash        string          `json:"-" gorm:"size:64;not null"`
	GuestTokenHash     string          `json:"-" gorm:"size:64;not null;default:''"`
	Status             string          `json:"status" gorm:"size:24;not null"`
	PaymentMethod      string          `json:"payment_method" gorm:"size:24;not null"`
	Payment            *ShopPayment    `json:"payment,omitempty" gorm:"constraint:OnDelete:RESTRICT"`
	PaymentMerchantRef string          `json:"payment_merchant_ref,omitempty" gorm:"-"`
	Refunds            []ShopRefund    `json:"refunds,omitempty" gorm:"constraint:OnDelete:RESTRICT"`
	PaidAt             *time.Time      `json:"paid_at,omitempty"`
	TotalCents         int64           `json:"total_cents" gorm:"not null"`
	PointsUsed         int64           `json:"points_used" gorm:"not null;default:0"`
	PointsDiscount     int64           `json:"points_discount_cents" gorm:"column:points_discount_cents;not null;default:0"`
	RewardPoints       int64           `json:"reward_points" gorm:"not null;default:0"`
	RewardGrantedAt    *time.Time      `json:"reward_granted_at,omitempty"`
	Fulfilment         string          `json:"fulfilment" gorm:"size:16;not null;default:delivery"`
	ShippingFeeCents   int64           `json:"shipping_fee_cents" gorm:"not null;default:0"`
	PickupCode         string          `json:"pickup_code,omitempty" gorm:"size:32;not null;default:''"`
	PickupName         string          `json:"pickup_name,omitempty" gorm:"size:160;not null;default:''"`
	PickupNameEN       string          `json:"pickup_name_en,omitempty" gorm:"size:160;not null;default:''"`
	Recipient          string          `json:"recipient" gorm:"size:80;not null"`
	Phone              string          `json:"phone" gorm:"size:32;not null"`
	Address            string          `json:"address" gorm:"size:300;not null"`
	Tracking           string          `json:"tracking" gorm:"size:120;not null"`
	Items              []ShopOrderItem `json:"items"`
	CreatedAt          time.Time       `json:"created_at"`
	UpdatedAt          time.Time       `json:"-"`
}

type ShopLoyaltySettings struct {
	ID           int64 `json:"-" gorm:"primaryKey"`
	PointsPerHKD int64 `json:"points_per_hkd" gorm:"not null"`
	RewardPerHKD int64 `json:"reward_per_hkd" gorm:"not null"`
}

// ShopFulfilmentSettings holds the global delivery tariff and store collection address.
type ShopFulfilmentSettings struct {
	ID                   int64  `json:"-" gorm:"primaryKey"`
	DeliveryFeeCents     int64  `json:"delivery_fee_cents" gorm:"not null"`
	FreeShippingMinCents int64  `json:"free_shipping_min_cents" gorm:"not null"`
	StorePickupName      string `json:"store_pickup_name" gorm:"size:160;not null"`
	StorePickupAddress   string `json:"store_pickup_address" gorm:"size:300;not null"`
}

// ShopRefund records a full refund and its staff audit trail.
type ShopRefund struct {
	ID          int64      `json:"-" gorm:"primaryKey"`
	ShopOrderID int64      `json:"-" gorm:"not null;uniqueIndex:uk_shop_refund_request"`
	StaffID     int64      `json:"-" gorm:"not null"`
	RequestKey  string     `json:"-" gorm:"size:64;not null;uniqueIndex:uk_shop_refund_request"`
	MerchantRef string     `json:"-" gorm:"size:30;not null;uniqueIndex"`
	GatewayRef  *string    `json:"-" gorm:"size:30;uniqueIndex"`
	AmountCents int64      `json:"amount_cents" gorm:"not null"`
	Reason      string     `json:"-" gorm:"size:64;not null"`
	StaffNote   string     `json:"note,omitempty" gorm:"-"`
	Method      string     `json:"method,omitempty" gorm:"size:16;not null;default:''"`
	Status      string     `json:"status" gorm:"size:16;not null"`
	CreatedAt   time.Time  `json:"created_at"`
	CompletedAt *time.Time `json:"completed_at,omitempty"`
}

// ShopPayment stores a single provider attempt and immutable checkout identity.
type ShopPayment struct {
	ID          int64     `json:"-" gorm:"primaryKey"`
	ShopOrderID int64     `json:"-" gorm:"not null;uniqueIndex"`
	Channel     string    `json:"channel" gorm:"size:16;not null"`
	MerchantNo  string    `json:"-" gorm:"size:30;not null"`
	AppID       string    `json:"-" gorm:"size:24;not null"`
	GatewayURL  string    `json:"-" gorm:"size:255;not null"`
	MerchantRef string    `json:"-" gorm:"size:30;not null;uniqueIndex"`
	GatewayRef  *string   `json:"-" gorm:"size:30;uniqueIndex"`
	AmountCents int64     `json:"-" gorm:"not null"`
	Status      string    `json:"status" gorm:"size:16;not null;index:idx_shop_payment_pending_expiry,priority:1"`
	Started     bool      `json:"started" gorm:"not null"`
	PayDataType string    `json:"pay_data_type,omitempty" gorm:"size:16;not null"`
	PayData     string    `json:"pay_data,omitempty" gorm:"type:text;not null"`
	ExpiresAt   time.Time `json:"-" gorm:"not null;index:idx_shop_payment_pending_expiry,priority:2"`
}

type ShopOrderItem struct {
	ID             int64               `json:"-" gorm:"primaryKey"`
	ShopOrderID    int64               `json:"-" gorm:"not null;index"`
	ProductID      int64               `json:"-" gorm:"not null;index"`
	Product        ShopProduct         `json:"-" gorm:"constraint:OnDelete:RESTRICT"`
	VariantID      *int64              `json:"-" gorm:"index"`
	Variant        *ShopProductVariant `json:"-" gorm:"constraint:OnDelete:RESTRICT"`
	VariantNameZH  string              `json:"variant_name_zh,omitempty" gorm:"size:120"`
	VariantNameEN  string              `json:"variant_name_en,omitempty" gorm:"size:120"`
	SKU            string              `json:"sku" gorm:"size:64;not null"`
	NameZH         string              `json:"name_zh" gorm:"size:160;not null"`
	NameEN         string              `json:"name_en" gorm:"size:160;not null"`
	UnitPriceCents int64               `json:"unit_price_cents" gorm:"not null"`
	Quantity       int                 `json:"quantity" gorm:"not null"`
}
