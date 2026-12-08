// Shop order placement, inventory updates, and fulfilment transitions.
package service

import (
	"context"
	"math"
	"slices"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"ajoliving_web/http_service/internal/errcode"
	"ajoliving_web/http_service/internal/model"
	"ajoliving_web/http_service/internal/utils"
)

func (s *ShopService) PlaceOrder(ctx context.Context, buyerID int64, input ShopCheckout) (model.ShopOrder, error) {
	if buyerID < 1 {
		return model.ShopOrder{}, shopNotFound(gorm.ErrRecordNotFound)
	}
	return s.placeOrder(ctx, shopBuyer{memberID: buyerID}, input)
}

func (s *ShopService) placeOrder(ctx context.Context, buyer shopBuyer, input ShopCheckout) (model.ShopOrder, error) {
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
			PublicID: utils.NewPublicID(), MerchantID: merchant.ID, BuyerID: buyer.memberID, GuestTokenHash: buyer.guestHash,
			RequestKey: input.RequestKey, RequestHash: hash, Status: model.ShopOrderPlaced, PaymentMethod: model.ShopPaymentCOD,
			Recipient: input.Recipient, Phone: input.Phone, Address: input.Address, Fulfilment: input.Fulfilment,
		}
		if order.Fulfilment == "" {
			order.Fulfilment = model.ShopDelivery
		}
		if input.PaymentChannel != "" {
			order.PaymentMethod = model.ShopPaymentEasyLink
		}
		res := tx.Clauses(clause.OnConflict{
			Columns: []clause.Column{{Name: "buyer_id"}, {Name: "request_key"}}, DoNothing: true,
		}).Create(&order)
		if res.Error != nil {
			return res.Error
		}
		if res.RowsAffected == 0 {
			order = model.ShopOrder{}
			err := tx.Preload("Items", func(db *gorm.DB) *gorm.DB { return db.Order("id") }).Preload("Payment").
				Preload("Refunds", func(db *gorm.DB) *gorm.DB { return db.Order("id") }).
				Where("buyer_id = ? AND request_key = ?", buyer.memberID, input.RequestKey).Take(&order).Error
			if err != nil {
				return err
			}
			if order.RequestHash != hash || order.GuestTokenHash != buyer.guestHash {
				return errcode.New(errcode.CodeIdempotencyConflict, "order request key was already used")
			}
			return nil
		}
		if buyer.guestHash != "" && (!s.paymentConfig.Enabled || input.PaymentChannel == "") {
			return errcode.New(errcode.CodeValidationError, "guest checkout requires online payment")
		}

		// Product rows are visited in public ID order so overlapping carts lock in a consistent order.
		items := make([]model.ShopOrderItem, 0, len(input.Items))
		for _, item := range input.Items {
			var product model.ShopProduct
			find := tx.Where("public_id = ? AND merchant_id = ? AND published = ?", item.ProductID, merchant.ID, true)
			if err := find.Clauses(clause.Locking{Strength: "UPDATE"}).Take(&product).Error; err != nil {
				return shopNotFound(err)
			}
			snapshot, err := reserveShopOrderItem(tx, product, order.ID, item)
			if err != nil {
				return err
			}
			order.TotalCents += snapshot.UnitPriceCents * int64(item.Quantity)
			items = append(items, snapshot)
		}
		settings, err := shopFulfilmentSettings(tx)
		if err != nil {
			return err
		}
		subtotal := order.TotalCents
		if err := s.resolveShopFulfilment(settings, &order, input); err != nil {
			return err
		}
		if err := s.applyShopPoints(tx, &order, input, subtotal); err != nil {
			return err
		}
		if order.TotalCents == 0 {
			paidAt := s.now().UTC()
			order.PaymentMethod, order.PaidAt = model.ShopPaymentPoints, &paidAt
		} else if s.paymentConfig.Enabled {
			if !slices.Contains(s.PaymentChannels(), input.PaymentChannel) {
				return errcode.New(errcode.CodeValidationError, "select an available shop payment channel")
			}
		} else if input.PaymentChannel != "" {
			return errcode.New(errcode.CodeValidationError, "shop online payment is unavailable")
		}
		if err := tx.Create(&items).Error; err != nil {
			return err
		}
		if err := tx.Model(&order).Updates(map[string]any{
			"total_cents": order.TotalCents, "shipping_fee_cents": order.ShippingFeeCents,
			"points_used": order.PointsUsed, "points_discount_cents": order.PointsDiscount, "reward_points": order.RewardPoints,
			"payment_method": order.PaymentMethod, "paid_at": order.PaidAt,
			"address": order.Address, "pickup_code": order.PickupCode, "pickup_name": order.PickupName, "pickup_name_en": order.PickupNameEN,
		}).Error; err != nil {
			return err
		}
		order.Items = items
		if order.PaymentMethod == model.ShopPaymentEasyLink {
			channel := s.paymentConfig.Channels[input.PaymentChannel]
			if order.TotalCents < 1 || order.TotalCents > math.MaxInt32 {
				return errcode.New(errcode.CodeValidationError, "shop payment amount is outside the supported range")
			}
			order.Payment = &model.ShopPayment{
				ShopOrderID: order.ID, MerchantRef: "SHOP" + order.PublicID,
				Channel: input.PaymentChannel, MerchantNo: channel.MerchantNo, AppID: channel.AppID,
				GatewayURL: s.paymentConfig.GatewayURL, AmountCents: order.TotalCents,
				Status: model.ShopPaymentPending, ExpiresAt: s.now().Add(s.paymentConfig.Expiry).UTC(),
			}
			if err := tx.Create(order.Payment).Error; err != nil {
				return err
			}
		}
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
	return (shopBuyer{memberID: buyerID}).scope(query)
}

func (s *ShopService) Orders(ctx context.Context, staff bool, buyerID int64, page int) (ShopPage[model.ShopOrder], error) {
	result := ShopPage[model.ShopOrder]{Items: []model.ShopOrder{}}
	query := s.orderQuery(ctx, staff, buyerID)
	if err := query.Count(&result.Total).Error; err != nil {
		return result, err
	}
	err := query.Preload("Items", func(db *gorm.DB) *gorm.DB { return db.Order("id") }).
		Preload("Payment", func(db *gorm.DB) *gorm.DB { return db.Omit("PayData", "PayDataType") }).
		Preload("Refunds", func(db *gorm.DB) *gorm.DB { return db.Order("id") }).
		Order("id DESC").Offset(shopPageOffset(page)).Limit(shopPageSize).Find(&result.Items).Error
	if staff {
		for i := range result.Items {
			showShopStaffPaymentDetails(&result.Items[i])
		}
	}
	return result, err
}

func (s *ShopService) Order(ctx context.Context, buyerID int64, publicID string) (model.ShopOrder, error) {
	return s.loadShopOrder(ctx, shopBuyer{memberID: buyerID}, publicID)
}

func (s *ShopService) loadShopOrder(ctx context.Context, buyer shopBuyer, publicID string) (model.ShopOrder, error) {
	var order model.ShopOrder
	err := buyer.scope(s.db.WithContext(ctx)).Preload("Items", func(db *gorm.DB) *gorm.DB { return db.Order("id") }).Preload("Payment").
		Preload("Refunds", func(db *gorm.DB) *gorm.DB { return db.Order("id") }).
		Where("public_id = ?", publicID).Take(&order).Error
	return order, shopNotFound(err)
}

func (s *ShopService) UpdateOrder(ctx context.Context, staff bool, buyerID int64, publicID, status, tracking string) (model.ShopOrder, error) {
	return s.updateShopOrder(ctx, staff, shopBuyer{memberID: buyerID}, publicID, status, tracking)
}

func (s *ShopService) updateShopOrder(ctx context.Context, staff bool, buyer shopBuyer, publicID, status, tracking string) (model.ShopOrder, error) {
	var order model.ShopOrder
	var needsGatewayClose bool
	if status != model.ShopOrderCancelled && (!staff || (status != model.ShopOrderShipped && status != model.ShopOrderDelivered &&
		status != model.ShopOrderReadyPickup && status != model.ShopOrderCollected)) {
		return order, errcode.New(errcode.CodeValidationError, "invalid order status")
	}
	if status == model.ShopOrderShipped && !shopText(tracking, 120) {
		return order, errcode.New(errcode.CodeValidationError, "tracking reference is required")
	}

	err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		query := buyer.scope(tx)
		if staff {
			query = (&ShopService{db: tx}).orderQuery(ctx, true, buyer.memberID)
		}
		err := shopOrderForUpdate(query).Where("public_id = ?", publicID).Take(&order).Error
		if err != nil {
			return shopNotFound(err)
		}
		if order.Status == status && (status != model.ShopOrderShipped || order.Tracking == tracking) {
			return nil
		}
		oldStatus := model.ShopOrderPlaced
		storePickup := order.Fulfilment == model.ShopStorePickup
		if (storePickup && (status == model.ShopOrderShipped || status == model.ShopOrderDelivered)) ||
			(!storePickup && (status == model.ShopOrderReadyPickup || status == model.ShopOrderCollected)) {
			return shopConflict("order uses a different fulfilment method")
		}
		switch status {
		case model.ShopOrderDelivered:
			oldStatus = model.ShopOrderShipped
		case model.ShopOrderCollected:
			oldStatus = model.ShopOrderReadyPickup
		case model.ShopOrderCancelled:
			if order.Status == model.ShopOrderReadyPickup {
				oldStatus = model.ShopOrderReadyPickup
			}
		}
		if order.Status != oldStatus {
			return shopConflict("order status has changed")
		}

		if status == model.ShopOrderCancelled {
			if order.PaymentMethod == model.ShopPaymentEasyLink {
				if order.Payment == nil || order.PaidAt != nil {
					return shopConflict("online payment cannot be cancelled")
				}
				switch order.Payment.Status {
				case model.ShopPaymentPending:
					if order.Payment.Started {
						needsGatewayClose = true
						return nil
					}
					return s.closeUnstartedShopPayment(tx, &order)
				case model.ShopPaymentClosed, model.ShopPaymentFailed:
					// 1.1 An already confirmed unpaid state may safely release the stock.
				default:
					return shopConflict("online payment cannot be cancelled")
				}
			}
			return s.cancelShopOrder(tx, &order)
		}

		if order.PaymentMethod == model.ShopPaymentEasyLink {
			if order.Payment == nil || order.PaidAt == nil || (order.Payment.Status != model.ShopPaymentPaid &&
				!(order.Payment.Status == model.ShopPaymentRefunded && status == model.ShopOrderDelivered)) {
				return shopConflict("shop order payment has not been confirmed")
			}
		}
		if len(order.Refunds) > 0 && order.Refunds[len(order.Refunds)-1].Status == model.ShopRefundPending {
			return shopConflict("shop order refund is pending")
		}
		changes := map[string]any{"status": status}
		if status == model.ShopOrderShipped {
			changes["tracking"] = tracking
			order.Tracking = tracking
		}
		if (status == model.ShopOrderDelivered || status == model.ShopOrderCollected) && order.PaymentMethod == model.ShopPaymentCOD {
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
		order.Status = status
		if status == model.ShopOrderDelivered || status == model.ShopOrderCollected {
			return s.grantShopReward(tx, &order)
		}
		return nil
	})
	if err == nil && needsGatewayClose {
		order, err = s.reconcileShopPayment(ctx, order, true)
		if err != nil || order.Status != model.ShopOrderCancelled {
			return order, shopConflict("online payment could not be closed")
		}
	}
	if staff {
		showShopStaffPaymentDetails(&order)
	}
	return order, err
}

func showShopStaffPaymentDetails(order *model.ShopOrder) {
	if payment := order.Payment; payment != nil {
		payment.PayData, payment.PayDataType = "", ""
		order.PaymentMerchantRef = payment.MerchantRef
	}
	for i := range order.Refunds {
		refund := &order.Refunds[i]
		if refund.Method == model.ShopRefundManual {
			refund.StaffNote = refund.Reason
		}
	}
}

// 2. cancelShopOrder releases reserved stock within the order lock transaction.
func (s *ShopService) cancelShopOrder(tx *gorm.DB, order *model.ShopOrder) error {
	res := tx.Model(order).Where("status IN ?", []string{model.ShopOrderPlaced, model.ShopOrderReadyPickup}).Update("status", model.ShopOrderCancelled)
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected != 1 {
		return shopConflict("order status has changed")
	}
	for _, item := range order.Items {
		changes := map[string]any{"revision": gorm.Expr("revision + 1")}
		if item.VariantID == nil {
			changes["stock"] = gorm.Expr("stock + ?", item.Quantity)
		}
		res := tx.Model(&model.ShopProduct{}).Where("id = ? AND merchant_id = ?", item.ProductID, order.MerchantID).Updates(changes)
		if res.Error != nil {
			return res.Error
		}
		if res.RowsAffected != 1 {
			return shopConflict("order inventory is unavailable")
		}
		if item.VariantID != nil {
			res := tx.Model(&model.ShopProductVariant{}).
				Where("id = ? AND product_id = ? AND merchant_id = ?", *item.VariantID, item.ProductID, order.MerchantID).
				Update("stock", gorm.Expr("stock + ?", item.Quantity))
			if res.Error != nil {
				return res.Error
			}
			if res.RowsAffected != 1 {
				return shopConflict("order inventory is unavailable")
			}
		}
	}
	order.Status = model.ShopOrderCancelled
	return s.creditOrderPoints(tx, order, order.PointsUsed, shopPointsReturn)
}
