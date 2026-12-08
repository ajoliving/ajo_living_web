// Staff record full refunds completed outside AJO.
package service

import (
	"context"
	"strings"

	"gorm.io/gorm"

	"ajoliving_web/http_service/internal/errcode"
	"ajoliving_web/http_service/internal/model"
	"ajoliving_web/http_service/internal/utils"
)

// RecordShopRefund preserves the original payment and updates the order and stock in one transaction.
func (s *ShopService) RecordShopRefund(ctx context.Context, staffID int64, publicID, note string) (model.ShopOrder, error) {
	var order model.ShopOrder
	note = strings.TrimSpace(note)
	if staffID <= 0 {
		return order, errcode.New(errcode.CodeAuthForbidden, "staff access is required")
	}
	if note != "" && !shopText(note, 64) {
		return order, errcode.New(errcode.CodeValidationError, "invalid refund note")
	}

	err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		query := (&ShopService{db: tx}).orderQuery(ctx, true, staffID)
		if err := shopOrderForUpdate(query).Where("public_id = ?", publicID).Take(&order).Error; err != nil {
			return shopNotFound(err)
		}
		for _, refund := range order.Refunds {
			if refund.Status == model.ShopRefundSucceeded {
				return nil
			}
		}
		if order.PaidAt == nil || (order.TotalCents <= 0 && order.PointsUsed <= 0) || order.Status == model.ShopOrderCancelled {
			return shopConflict("shop order cannot be refunded")
		}
		switch order.PaymentMethod {
		case model.ShopPaymentEasyLink:
			if order.Payment == nil || order.Payment.Status != model.ShopPaymentPaid || order.Payment.AmountCents != order.TotalCents {
				return shopConflict("shop order cannot be refunded")
			}
		case model.ShopPaymentCOD:
			if order.Status != model.ShopOrderDelivered && order.Status != model.ShopOrderCollected {
				return shopConflict("shop order cannot be refunded")
			}
		case model.ShopPaymentPoints:
			if order.TotalCents != 0 || order.PointsUsed <= 0 {
				return shopConflict("shop order cannot be refunded")
			}
		default:
			return shopConflict("shop order cannot be refunded")
		}

		completed := s.now().UTC()
		for i := range order.Refunds {
			refund := &order.Refunds[i]
			if refund.Status != model.ShopRefundPending {
				continue
			}
			refund.Status, refund.CompletedAt = model.ShopRefundClosed, &completed
			if err := tx.Model(refund).Updates(map[string]any{"status": refund.Status, "completed_at": completed}).Error; err != nil {
				return err
			}
		}
		key := utils.NewPublicID()
		refund := model.ShopRefund{
			ShopOrderID: order.ID, StaffID: staffID, RequestKey: key, MerchantRef: "REFD" + key,
			Reason: note, Method: model.ShopRefundManual, AmountCents: order.TotalCents,
			Status: model.ShopRefundSucceeded, CreatedAt: completed, CompletedAt: &completed,
		}
		if err := tx.Create(&refund).Error; err != nil {
			return err
		}
		order.Refunds = append(order.Refunds, refund)

		if order.PaymentMethod == model.ShopPaymentEasyLink {
			if err := updateShopPayment(tx, order.Payment, model.ShopPaymentRefunded, nil); err != nil {
				return err
			}
		}
		if order.Status == model.ShopOrderPlaced || order.Status == model.ShopOrderReadyPickup {
			return s.cancelShopOrder(tx, &order)
		}
		if err := s.creditOrderPoints(tx, &order, order.PointsUsed, shopPointsReturn); err != nil {
			return err
		}
		return s.reverseShopReward(tx, &order)
	})
	showShopStaffPaymentDetails(&order)
	return order, err
}
