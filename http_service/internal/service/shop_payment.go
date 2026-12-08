/*
 * 商城付款狀態。
 * 1. 在發出支付請求前保存付款嘗試並保留庫存。
 * 2. 以已核實的異步通知及查詢結果更新付款及履約。
 * 3. 只在未發起支付或網關確認終止後回補庫存。
 */
package service

import (
	"context"
	"net/url"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"ajoliving_web/http_service/internal/errcode"
	"ajoliving_web/http_service/internal/model"
)

// 1. PaymentChannels reports the checkout methods available to the storefront.
func (s *ShopService) PaymentChannels() []string {
	return s.paymentConfig.AvailableChannels()
}

// 2. StartOrCheckShopPayment starts one attempt or refreshes the member's existing payment.
func (s *ShopService) StartOrCheckShopPayment(ctx context.Context, buyerID int64, publicID string) (model.ShopOrder, error) {
	return s.startOrCheckShopPayment(ctx, shopBuyer{memberID: buyerID}, publicID)
}

func (s *ShopService) startOrCheckShopPayment(ctx context.Context, buyer shopBuyer, publicID string) (model.ShopOrder, error) {
	var order model.ShopOrder
	var expiresIn int64
	err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := shopOrderForUpdate(buyer.scope(tx)).Where("public_id = ?", publicID).Take(&order).Error; err != nil {
			return shopNotFound(err)
		}
		if order.Payment == nil {
			return shopConflict("shop order does not use online payment")
		}
		if order.Payment.Status != model.ShopPaymentPending {
			return nil
		}
		if order.Status != model.ShopOrderPlaced {
			return shopConflict("shop order does not accept payment")
		}
		remaining := order.Payment.ExpiresAt.Sub(s.now())
		if !order.Payment.Started && remaining <= 0 {
			return s.closeUnstartedShopPayment(tx, &order)
		}
		if !s.paymentConfig.Enabled {
			return shopConflict("shop online payment is unavailable")
		}
		if order.Payment.Started {
			return nil
		}
		if _, err := s.shopPaymentChannel(order.Payment); err != nil {
			return err
		}
		// 2.1 Record the attempt before crossing the network boundary.
		if err := tx.Model(order.Payment).Update("started", true).Error; err != nil {
			return err
		}
		order.Payment.Started = true
		expiresIn = int64((remaining + time.Second - 1) / time.Second)
		return nil
	})
	if err != nil || order.Payment.Status != model.ShopPaymentPending {
		return order, err
	}
	if expiresIn == 0 {
		return s.reconcileShopPayment(ctx, order, !s.now().Before(order.Payment.ExpiresAt))
	}

	data, err := s.createShopGatewayPayment(ctx, order, expiresIn)
	if err != nil {
		return order, err
	}
	order, err = s.saveShopPaymentInstructions(ctx, order.ID, data)
	if err != nil || order.Payment.Status != model.ShopPaymentPending {
		return order, err
	}
	state, _ := shopGatewayInt(data["orderState"])
	if state > 1 {
		// 2.2 Unified order does not return verified monetary fields.
		return s.reconcileShopPayment(ctx, order, false)
	}
	return order, nil
}

// 3. saveShopPaymentInstructions persists gateway instructions after the create response is verified.
func (s *ShopService) saveShopPaymentInstructions(ctx context.Context, orderID int64, data map[string]any) (model.ShopOrder, error) {
	var order model.ShopOrder
	err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := shopOrderForUpdate(tx).Take(&order, orderID).Error; err != nil {
			return shopNotFound(err)
		}
		payment := order.Payment
		if payment == nil {
			return shopConflict("shop online payment is unavailable")
		}
		gatewayRef := paymentStringValue(data["payOrderId"])
		state, validState := shopGatewayInt(data["orderState"])
		if !validShopGatewayReference(gatewayRef) || (payment.GatewayRef != nil && *payment.GatewayRef != gatewayRef) ||
			paymentStringValue(data["mchOrderNo"]) != payment.MerchantRef || !validState || state < 0 || state > 6 {
			return errcode.New(errcode.CodeValidationError, "shop payment response does not match the order")
		}
		if payment.Status != model.ShopPaymentPending {
			return nil
		}

		var kind, content string
		if state <= 1 {
			var err error
			kind, content, err = shopGatewayPayData(data["payDataType"], data["payData"])
			if err != nil {
				return err
			}
		}
		if err := tx.Model(payment).Updates(map[string]any{"gateway_ref": gatewayRef, "pay_data_type": kind, "pay_data": content}).Error; err != nil {
			return err
		}
		payment.GatewayRef, payment.PayDataType, payment.PayData = &gatewayRef, kind, content
		return nil
	})
	return order, err
}

// 4. HandleShopPaymentNotify applies an authenticated EasyLink form notification.
func (s *ShopService) HandleShopPaymentNotify(ctx context.Context, raw string) error {
	values, err := url.ParseQuery(raw)
	if err != nil {
		return errcode.New(errcode.CodeValidationError, "invalid shop payment notification")
	}
	data := make(map[string]any, len(values))
	for name, fields := range values {
		if len(fields) != 1 {
			return errcode.New(errcode.CodeValidationError, "invalid shop payment notification")
		}
		data[name] = fields[0]
	}
	if paymentStringValue(data["mchRefundNo"]) != "" {
		return errcode.New(errcode.CodeValidationError, "unexpected refund notification")
	}

	merchantRef := paymentStringValue(data["mchOrderNo"])
	if len(merchantRef) != 30 || merchantRef[:4] != "SHOP" {
		return errcode.New(errcode.CodeValidationError, "invalid shop payment reference")
	}
	var payment model.ShopPayment
	if err := s.db.WithContext(ctx).Where("merchant_ref = ?", merchantRef).Take(&payment).Error; err != nil {
		return shopNotFound(err)
	}
	channel, err := s.shopPaymentChannel(&payment)
	if err != nil {
		return err
	}
	if !paymentVerifySignature(data, paymentStringValue(data["sign"]), channel.AppSecret) {
		return errcode.New(errcode.CodeValidationError, "invalid shop payment signature")
	}
	_, err = s.applyShopPaymentProof(ctx, payment.ShopOrderID, data)
	return err
}

// 5. reconcileShopPayment queries EasyLink and confirms the outcome of a requested close.
func (s *ShopService) reconcileShopPayment(ctx context.Context, order model.ShopOrder, closeIfPending bool) (model.ShopOrder, error) {
	if !s.paymentConfig.Enabled {
		return order, shopConflict("shop online payment is unavailable")
	}
	query := func(current model.ShopOrder) (model.ShopOrder, error) {
		data, err := s.requestShopGateway(ctx, shopEasyLinkQueryPath, current.Payment, nil)
		if err != nil {
			return current, err
		}
		return s.applyShopPaymentProof(ctx, current.ID, data)
	}
	order, err := query(order)
	if err != nil || !closeIfPending || order.Payment.Status != model.ShopPaymentPending {
		return order, err
	}

	_, closeErr := s.requestShopGateway(ctx, shopEasyLinkClosePath, order.Payment, nil)
	// 5.1 Query even when the close reply was lost or a payment won the race.
	order, err = query(order)
	if err != nil {
		return order, err
	}
	if order.Payment.Status == model.ShopPaymentPending {
		return order, closeErr
	}
	return order, nil
}

// 6. applyShopPaymentProof validates authoritative transaction data under the order lock.
func (s *ShopService) applyShopPaymentProof(ctx context.Context, orderID int64, data map[string]any) (model.ShopOrder, error) {
	var order model.ShopOrder
	err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := shopOrderForUpdate(tx).Take(&order, orderID).Error; err != nil {
			return shopNotFound(err)
		}
		payment := order.Payment
		if payment == nil {
			return shopConflict("shop online payment is unavailable")
		}
		gatewayRef, state, err := shopGatewayTransaction(order, data)
		if err != nil {
			return err
		}
		if payment.Status == model.ShopPaymentRefunded {
			return nil
		}
		if state == 5 || (state == 2 &&
			payment.Status != model.ShopPaymentPaid &&
			(payment.Status != model.ShopPaymentPending || order.Status != model.ShopOrderPlaced)) {
			return shopConflict("shop payment requires manual reconciliation")
		}
		if payment.Status != model.ShopPaymentPending {
			return nil
		}
		if state <= 1 {
			if payment.GatewayRef == nil {
				payment.GatewayRef = &gatewayRef
				return tx.Model(payment).Update("gateway_ref", gatewayRef).Error
			}
			return nil
		}
		if state == 2 {
			if err := updateShopPayment(tx, payment, model.ShopPaymentPaid, &gatewayRef); err != nil {
				return err
			}
			paidAt := s.now().UTC()
			if err := tx.Model(&order).Update("paid_at", paidAt).Error; err != nil {
				return err
			}
			order.PaidAt = &paidAt
			return nil
		}
		status := model.ShopPaymentClosed
		if state == 3 {
			status = model.ShopPaymentFailed
		}
		if err := updateShopPayment(tx, payment, status, &gatewayRef); err != nil {
			return err
		}
		return s.cancelShopOrder(tx, &order)
	})
	return order, err
}

// 7. shopOrderForUpdate serializes payment and fulfilment writes on the order.
func shopOrderForUpdate(tx *gorm.DB) *gorm.DB {
	return tx.Clauses(clause.Locking{Strength: "UPDATE"}).
		Preload("Items", func(db *gorm.DB) *gorm.DB { return db.Order("id") }).Preload("Payment").
		Preload("Refunds", func(db *gorm.DB) *gorm.DB { return db.Order("id") })
}

// 8. updateShopPayment sets a terminal state and clears obsolete payment instructions.
func updateShopPayment(tx *gorm.DB, payment *model.ShopPayment, status string, ref *string) error {
	changes := map[string]any{"status": status, "pay_data_type": "", "pay_data": ""}
	if ref != nil {
		changes["gateway_ref"] = *ref
	}
	if err := tx.Model(payment).Updates(changes).Error; err != nil {
		return err
	}
	payment.Status, payment.PayDataType, payment.PayData = status, "", ""
	if ref != nil {
		payment.GatewayRef = ref
	}
	return nil
}

// 9. closeUnstartedShopPayment releases an expired or cancelled reservation without contacting EasyLink.
func (s *ShopService) closeUnstartedShopPayment(tx *gorm.DB, order *model.ShopOrder) error {
	if err := updateShopPayment(tx, order.Payment, model.ShopPaymentClosed, nil); err != nil {
		return err
	}
	return s.cancelShopOrder(tx, order)
}

// 10. RunShopPaymentExpiry reconciles expired reservations on the application lifecycle.
func (s *ShopService) RunShopPaymentExpiry(ctx context.Context) {
	if !s.paymentConfig.Enabled {
		return
	}
	ticker := time.NewTicker(30 * time.Second)
	defer ticker.Stop()
	for {
		s.expireShopPayments(ctx)
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

// 11. expireShopPayments checks each overdue pending payment without starving later orders.
func (s *ShopService) expireShopPayments(ctx context.Context) {
	var lastID int64
	for ctx.Err() == nil {
		var batch []model.ShopPayment
		if err := s.db.WithContext(ctx).
			Where("status = ? AND expires_at <= ? AND id > ?", model.ShopPaymentPending, s.now().UTC(), lastID).
			Order("id").Limit(25).Find(&batch).Error; err != nil || len(batch) == 0 {
			return
		}
		for _, payment := range batch {
			s.expireShopPayment(ctx, payment.ShopOrderID)
			lastID = payment.ID
		}
	}
}

// 12. expireShopPayment closes one reservation only after authoritative proof.
func (s *ShopService) expireShopPayment(ctx context.Context, orderID int64) {
	var order model.ShopOrder
	var needsGatewayClose bool
	err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := shopOrderForUpdate(tx).Take(&order, orderID).Error; err != nil {
			return err
		}
		if order.Payment == nil || order.Payment.Status != model.ShopPaymentPending ||
			order.Status != model.ShopOrderPlaced || s.now().Before(order.Payment.ExpiresAt) {
			return nil
		}
		if order.Payment.Started {
			needsGatewayClose = true
			return nil
		}
		return s.closeUnstartedShopPayment(tx, &order)
	})
	if err == nil && needsGatewayClose {
		_, _ = s.reconcileShopPayment(ctx, order, true)
	}
}
