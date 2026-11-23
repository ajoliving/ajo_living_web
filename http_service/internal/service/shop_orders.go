// Shop order placement, inventory updates, and fulfilment transitions.
package service

import (
	"context"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"ajoliving_web/http_service/internal/errcode"
	"ajoliving_web/http_service/internal/model"
	"ajoliving_web/http_service/internal/utils"
)

func (s *ShopService) PlaceOrder(ctx context.Context, buyerID int64, input ShopCheckout) (model.ShopOrder, error) {
	var order model.ShopOrder
	hash, err := input.normalize()
	if err != nil {
		return order, err
	}

	err = s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var merchant model.ShopMerchant
		if err := tx.Where("code = ? AND kind = ?", shopMerchantCode, model.ShopMerchantFirstParty).Take(&merchant).Error; err != nil {
			return shopNotFound(err)
		}
		order = model.ShopOrder{
			PublicID: utils.NewPublicID(), MerchantID: merchant.ID, BuyerID: buyerID,
			RequestKey: input.RequestKey, RequestHash: hash, Status: model.ShopOrderPlaced, PaymentMethod: model.ShopPaymentCOD,
			Recipient: input.Recipient, Phone: input.Phone, Address: input.Address,
		}
		res := tx.Clauses(clause.OnConflict{
			Columns: []clause.Column{{Name: "buyer_id"}, {Name: "request_key"}}, DoNothing: true,
		}).Create(&order)
		if res.Error != nil {
			return res.Error
		}
		if res.RowsAffected == 0 {
			order = model.ShopOrder{}
			err := tx.Preload("Items", func(db *gorm.DB) *gorm.DB { return db.Order("id") }).
				Where("buyer_id = ? AND request_key = ?", buyerID, input.RequestKey).Take(&order).Error
			if err != nil {
				return err
			}
			if order.RequestHash != hash {
				return errcode.New(errcode.CodeIdempotencyConflict, "order request key was already used")
			}
			return nil
		}

		// Product rows are visited in public ID order so overlapping carts lock in a consistent order.
		items := make([]model.ShopOrderItem, 0, len(input.Items))
		for _, item := range input.Items {
			var product model.ShopProduct
			find := tx.Where("public_id = ? AND merchant_id = ? AND published = ?", item.ProductID, merchant.ID, true)
			if err := find.Clauses(clause.Locking{Strength: "UPDATE"}).Take(&product).Error; err != nil {
				return shopNotFound(err)
			}
			if product.PriceCents != item.UnitPriceCents {
				return shopConflict("product price has changed")
			}
			update := tx.Model(&model.ShopProduct{}).
				Where("id = ? AND revision = ? AND stock >= ?", product.ID, product.Revision, item.Quantity).
				Updates(map[string]any{"stock": gorm.Expr("stock - ?", item.Quantity), "revision": gorm.Expr("revision + 1")})
			if update.Error != nil {
				return update.Error
			}
			if update.RowsAffected != 1 {
				return shopConflict("product stock is insufficient")
			}
			order.TotalCents += product.PriceCents * int64(item.Quantity)
			items = append(items, model.ShopOrderItem{
				ShopOrderID: order.ID, ProductID: product.ID, SKU: product.SKU,
				NameZH: product.NameZH, NameEN: product.NameEN,
				UnitPriceCents: product.PriceCents, Quantity: item.Quantity,
			})
		}
		if err := tx.Create(&items).Error; err != nil {
			return err
		}
		if err := tx.Model(&order).Update("total_cents", order.TotalCents).Error; err != nil {
			return err
		}
		order.Items = items
		return nil
	})
	return order, err
}

func (s *ShopService) orderQuery(ctx context.Context, staff bool, buyerID int64) *gorm.DB {
	query := s.db.WithContext(ctx).Model(&model.ShopOrder{})
	if staff {
		merchant := s.db.Model(&model.ShopMerchant{}).Select("id").Where("code = ? AND kind = ?", shopMerchantCode, model.ShopMerchantFirstParty)
		return query.Where("merchant_id IN (?)", merchant)
	}
	return query.Where("buyer_id = ?", buyerID)
}

func (s *ShopService) Orders(ctx context.Context, staff bool, buyerID int64, page int) (ShopPage[model.ShopOrder], error) {
	result := ShopPage[model.ShopOrder]{Items: []model.ShopOrder{}}
	query := s.orderQuery(ctx, staff, buyerID)
	if err := query.Count(&result.Total).Error; err != nil {
		return result, err
	}
	err := query.Preload("Items", func(db *gorm.DB) *gorm.DB { return db.Order("id") }).
		Order("id DESC").Offset(shopPageOffset(page)).Limit(shopPageSize).Find(&result.Items).Error
	return result, err
}

func (s *ShopService) Order(ctx context.Context, buyerID int64, publicID string) (model.ShopOrder, error) {
	var order model.ShopOrder
	err := s.orderQuery(ctx, false, buyerID).Preload("Items", func(db *gorm.DB) *gorm.DB { return db.Order("id") }).
		Where("public_id = ?", publicID).Take(&order).Error
	return order, shopNotFound(err)
}

func (s *ShopService) UpdateOrder(ctx context.Context, staff bool, buyerID int64, publicID, status, tracking string) (model.ShopOrder, error) {
	var order model.ShopOrder
	if status != model.ShopOrderCancelled && (!staff || (status != model.ShopOrderShipped && status != model.ShopOrderDelivered)) {
		return order, errcode.New(errcode.CodeValidationError, "invalid order status")
	}
	if status == model.ShopOrderShipped && !shopText(tracking, 120) {
		return order, errcode.New(errcode.CodeValidationError, "tracking reference is required")
	}

	err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		query := (&ShopService{db: tx}).orderQuery(ctx, staff, buyerID)
		err := query.Clauses(clause.Locking{Strength: "UPDATE"}).
			Preload("Items", func(db *gorm.DB) *gorm.DB { return db.Order("id") }).
			Where("public_id = ?", publicID).Take(&order).Error
		if err != nil {
			return shopNotFound(err)
		}
		if order.Status == status && (status != model.ShopOrderShipped || order.Tracking == tracking) {
			return nil
		}
		oldStatus := model.ShopOrderPlaced
		if status == model.ShopOrderDelivered {
			oldStatus = model.ShopOrderShipped
		}
		if order.Status != oldStatus {
			return shopConflict("order status has changed")
		}

		changes := map[string]any{"status": status}
		if status == model.ShopOrderShipped {
			changes["tracking"] = tracking
			order.Tracking = tracking
		}
		if status == model.ShopOrderDelivered {
			paidAt := time.Now().UTC()
			changes["paid_at"] = paidAt
			order.PaidAt = &paidAt
		}
		res := tx.Model(&order).Where("status = ?", oldStatus).Updates(changes)
		if res.Error != nil {
			return res.Error
		}
		if res.RowsAffected != 1 {
			return shopConflict("order status has changed")
		}
		if status == model.ShopOrderCancelled {
			for _, item := range order.Items {
				res := tx.Model(&model.ShopProduct{}).Where("id = ? AND merchant_id = ?", item.ProductID, order.MerchantID).
					Updates(map[string]any{"stock": gorm.Expr("stock + ?", item.Quantity), "revision": gorm.Expr("revision + 1")})
				if res.Error != nil {
					return res.Error
				}
				if res.RowsAffected != 1 {
					return shopConflict("order inventory is unavailable")
				}
			}
		}
		order.Status = status
		return nil
	})
	return order, err
}
