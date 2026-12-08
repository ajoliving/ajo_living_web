// Product variants, catalogue presentation, and inventory reservation.
package service

import (
	"strings"

	"gorm.io/gorm"

	"ajoliving_web/http_service/internal/errcode"
	"ajoliving_web/http_service/internal/model"
	"ajoliving_web/http_service/internal/utils"
)

type ShopVariantInput struct {
	ID                  string  `json:"id"`
	SKU                 string  `json:"sku"`
	NameZH              string  `json:"name_zh"`
	NameEN              string  `json:"name_en"`
	Barcode             string  `json:"barcode"`
	PriceCents          int64   `json:"price_cents"`
	CompareAtPriceCents int64   `json:"compare_at_price_cents"`
	Stock               int     `json:"stock"`
	Active              bool    `json:"active"`
	SmartClubVariantID  *string `json:"smartclub_variant_id"`
}

// normalizeShopVariants validates variants without making assumptions about source SKUs.
func normalizeShopVariants(items []ShopVariantInput) error {
	if len(items) > 48 {
		return errcode.New(errcode.CodeValidationError, "too many product variants")
	}
	skus := make(map[string]bool, len(items))
	ids := make(map[string]bool, len(items))
	for i := range items {
		item := &items[i]
		item.SKU = strings.ToUpper(strings.TrimSpace(item.SKU))
		item.NameZH, item.NameEN = strings.TrimSpace(item.NameZH), strings.TrimSpace(item.NameEN)
		item.Barcode = strings.TrimSpace(item.Barcode)
		if (item.ID != "" && (!shopPublicID.MatchString(item.ID) || ids[item.ID])) ||
			!shopSKU.MatchString(item.SKU) || skus[item.SKU] || !shopText(item.NameZH, 120) ||
			(item.NameEN != "" && !shopText(item.NameEN, 120)) || (item.Barcode != "" && !shopText(item.Barcode, 64)) ||
			item.PriceCents < 1 || item.PriceCents > 10000000 || item.CompareAtPriceCents < 0 ||
			item.CompareAtPriceCents > 10000000 || (item.CompareAtPriceCents != 0 && item.CompareAtPriceCents <= item.PriceCents) ||
			item.Stock < 0 || item.Stock > 1000000 {
			return errcode.New(errcode.CodeValidationError, "invalid product variant")
		}
		legacyID, err := cleanShopSourceID(item.SmartClubVariantID)
		if err != nil {
			return err
		}
		item.SmartClubVariantID = legacyID
		ids[item.ID], skus[item.SKU] = true, true
	}
	return nil
}

// saveShopProductVariants preserves existing IDs and stock references on historical orders.
func saveShopProductVariants(tx *gorm.DB, product model.ShopProduct, inputs []ShopVariantInput) error {
	if len(inputs) == 0 {
		return nil
	}
	var saved []model.ShopProductVariant
	if err := tx.Where("product_id = ?", product.ID).Find(&saved).Error; err != nil {
		return err
	}
	existing := make(map[string]model.ShopProductVariant, len(saved))
	for _, variant := range saved {
		existing[variant.PublicID] = variant
	}
	if len(existing) == 0 {
		var openOrders int64
		if err := tx.Model(&model.ShopOrderItem{}).
			Joins("JOIN shop_orders ON shop_orders.id = shop_order_items.shop_order_id").
			Where("shop_order_items.product_id = ? AND shop_orders.status IN ?", product.ID, []string{model.ShopOrderPlaced, model.ShopOrderShipped}).
			Count(&openOrders).Error; err != nil {
			return err
		}
		if openOrders != 0 {
			return shopConflict("product has unfulfilled orders")
		}
	}
	total := len(existing)
	for sortOrder, input := range inputs {
		variant := existing[input.ID]
		if input.ID != "" && variant.ID == 0 {
			return errcode.New(errcode.CodeValidationError, "invalid product variant")
		}
		if variant.ID == 0 {
			total++
			if total > 48 {
				return errcode.New(errcode.CodeValidationError, "too many product variants")
			}
			variant = model.ShopProductVariant{
				PublicID: utils.NewPublicID(), ProductID: product.ID, MerchantID: product.MerchantID, SKU: input.SKU,
			}
			var duplicates int64
			if err := tx.Model(&model.ShopProduct{}).Where("merchant_id = ? AND sku = ?", product.MerchantID, input.SKU).Count(&duplicates).Error; err != nil {
				return err
			}
			if duplicates != 0 {
				return shopConflict("sku already exists")
			}
			if err := tx.Model(&model.ShopProductVariant{}).Where("merchant_id = ? AND sku = ?", product.MerchantID, input.SKU).Count(&duplicates).Error; err != nil {
				return err
			}
			if duplicates != 0 {
				return shopConflict("sku already exists")
			}
		}
		if variant.SKU != input.SKU {
			return errcode.New(errcode.CodeValidationError, "variant sku cannot be edited")
		}
		if input.SmartClubVariantID != nil {
			if variant.SmartClubVariantID != nil && *variant.SmartClubVariantID != *input.SmartClubVariantID {
				return shopConflict("smartclub variant id is already assigned")
			}
			var duplicates int64
			if err := tx.Model(&model.ShopProductVariant{}).Where("smart_club_variant_id = ? AND id <> ?", *input.SmartClubVariantID, variant.ID).Count(&duplicates).Error; err != nil {
				return err
			}
			if duplicates != 0 {
				return shopConflict("smartclub variant id is already assigned")
			}
			variant.SmartClubVariantID = input.SmartClubVariantID
		}
		variant.NameZH, variant.NameEN, variant.Barcode = input.NameZH, input.NameEN, input.Barcode
		variant.PriceCents, variant.CompareAtPriceCents = input.PriceCents, input.CompareAtPriceCents
		variant.Stock, variant.Active, variant.SortOrder = input.Stock, input.Active, sortOrder
		if err := tx.Save(&variant).Error; err != nil {
			return err
		}
	}
	return nil
}

// shopProductAssociations loads the catalogue records in their saved display order.
func shopProductAssociations(query *gorm.DB) *gorm.DB {
	ordered := func(db *gorm.DB) *gorm.DB { return db.Order("sort_order, id") }
	return query.Preload("Categories", ordered).Preload("Variants", ordered)
}

// presentShopProduct reports the lowest available price and the sum of active variant stock.
func presentShopProduct(product *model.ShopProduct, staff bool) {
	product.HasVariants = len(product.Variants) > 0
	if len(product.Categories) > 0 {
		product.CategoryZH, product.CategoryEN = product.Categories[0].NameZH, product.Categories[0].NameEN
	}
	if staff || !product.HasVariants {
		return
	}
	product.Stock = 0
	product.Details.CompareAtPriceCents = 0
	active := make([]model.ShopProductVariant, 0, len(product.Variants))
	var lowest *model.ShopProductVariant
	for i := range product.Variants {
		variant := &product.Variants[i]
		if !variant.Active {
			continue
		}
		active = append(active, *variant)
		product.Stock += variant.Stock
		if lowest == nil || (variant.Stock > 0 && lowest.Stock == 0) ||
			((variant.Stock > 0) == (lowest.Stock > 0) && variant.PriceCents < lowest.PriceCents) {
			lowest = variant
		}
	}
	if lowest != nil {
		product.PriceCents = lowest.PriceCents
		product.Details.CompareAtPriceCents = lowest.CompareAtPriceCents
	}
	product.Variants = active
}

// reserveShopOrderItem prices and reserves the selected stock row under the product lock.
func reserveShopOrderItem(tx *gorm.DB, product model.ShopProduct, orderID int64, item ShopCheckoutItem) (model.ShopOrderItem, error) {
	snapshot := model.ShopOrderItem{
		ShopOrderID: orderID, ProductID: product.ID, SKU: product.SKU,
		NameZH: product.NameZH, NameEN: product.NameEN, UnitPriceCents: product.PriceCents, Quantity: item.Quantity,
	}
	stockQuery := tx.Model(&model.ShopProduct{}).Where("id = ?", product.ID)
	changes := map[string]any{"stock": gorm.Expr("stock - ?", item.Quantity), "revision": gorm.Expr("revision + 1")}
	if item.VariantID == "" {
		var variants int64
		if err := tx.Model(&model.ShopProductVariant{}).Where("product_id = ?", product.ID).Count(&variants).Error; err != nil {
			return snapshot, err
		}
		if variants > 0 {
			return snapshot, shopConflict("product option is required")
		}
	} else {
		var variant model.ShopProductVariant
		if err := tx.Where("public_id = ? AND product_id = ? AND merchant_id = ? AND active = ?", item.VariantID, product.ID, product.MerchantID, true).
			Take(&variant).Error; err != nil {
			return snapshot, shopNotFound(err)
		}
		snapshot.VariantID, snapshot.SKU, snapshot.UnitPriceCents = &variant.ID, variant.SKU, variant.PriceCents
		snapshot.VariantNameZH, snapshot.VariantNameEN = variant.NameZH, variant.NameEN
		stockQuery = tx.Model(&model.ShopProductVariant{}).Where("id = ?", variant.ID)
		delete(changes, "revision")
	}
	if snapshot.UnitPriceCents != item.UnitPriceCents {
		return snapshot, shopConflict("product price has changed")
	}
	res := stockQuery.Where("stock >= ?", item.Quantity).Updates(changes)
	if res.Error != nil {
		return snapshot, res.Error
	}
	if res.RowsAffected != 1 {
		return snapshot, shopConflict("product stock is insufficient")
	}
	if snapshot.VariantID != nil {
		if err := tx.Model(&model.ShopProduct{}).Where("id = ?", product.ID).Update("revision", gorm.Expr("revision + 1")).Error; err != nil {
			return snapshot, err
		}
	}
	return snapshot, nil
}
