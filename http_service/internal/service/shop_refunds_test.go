package service

import (
	"context"
	"net/http"
	"testing"

	"ajoliving_web/http_service/internal/errcode"
	"ajoliving_web/http_service/internal/model"
)

func TestRecordShopRefundClosesLegacyAttemptAndRestoresStockOnce(t *testing.T) {
	ctx := context.Background()
	var order model.ShopOrder
	s, _ := newShopPayTest(t, func(path string, _ map[string]any, _ *http.Request) map[string]any {
		if path != shopEasyLinkUnifyPath {
			t.Fatalf("unexpected gateway call for manual refund: %s", path)
		}
		return map[string]any{
			"mchOrderNo": order.Payment.MerchantRef, "payOrderId": "payment-1", "orderState": 1,
			"payDataType": "codeUrl", "payData": "https://example.org/pay",
		}
	})
	product, err := s.SaveProduct(ctx, "", shopTestProduct("REFUND-TEST", 3))
	if err != nil {
		t.Fatal(err)
	}
	order = placeShopPayTestOrder(t, s, product, "shop_refund_order01", "ALI_QR")
	_, err = s.RecordShopRefund(ctx, 7, order.PublicID, "")
	requireShopCode(t, err, errcode.CodeShopConflict)
	if _, err := s.StartOrCheckShopPayment(ctx, 42, order.PublicID); err != nil {
		t.Fatal(err)
	}
	payBody := shopGatewayNotifyBody(s, order, shopGatewayProof(order, "payment-1", 2))
	if err := s.HandleShopPaymentNotify(ctx, payBody); err != nil {
		t.Fatal(err)
	}

	legacy := model.ShopRefund{
		ShopOrderID: order.ID, StaffID: 3, RequestKey: "old_refund_attempt", MerchantRef: "REFD01M8VC00Y59AT1V7MY4MYECYQ3",
		Status: model.ShopRefundPending, Reason: "Old API attempt", AmountCents: order.TotalCents,
	}
	if err := s.db.Create(&legacy).Error; err != nil {
		t.Fatal(err)
	}
	_, err = s.UpdateOrder(ctx, true, 7, order.PublicID, model.ShopOrderShipped, "TRACK")
	requireShopCode(t, err, errcode.CodeShopConflict)
	_, err = s.RecordShopRefund(ctx, 0, order.PublicID, "")
	requireShopCode(t, err, errcode.CodeAuthForbidden)

	channels := s.paymentConfig
	s.paymentConfig.Enabled = false
	for i := range 2 {
		refunded, err := s.RecordShopRefund(ctx, int64(7+i), order.PublicID, "Receipt 42")
		if err != nil || refunded.Status != model.ShopOrderCancelled || refunded.Payment.Status != model.ShopPaymentRefunded ||
			refunded.PaidAt == nil || refunded.PaymentMerchantRef != order.Payment.MerchantRef || len(refunded.Refunds) != 2 {
			t.Fatalf("manual refund failed: %+v, %v", refunded, err)
		}
		if refunded.Refunds[0].Status != model.ShopRefundClosed || refunded.Refunds[0].ID != legacy.ID {
			t.Fatalf("legacy attempt was not closed: %+v", refunded.Refunds[0])
		}
		entry := refunded.Refunds[1]
		if entry.Status != model.ShopRefundSucceeded || entry.AmountCents != order.TotalCents || entry.StaffID != 7 ||
			entry.StaffNote != "Receipt 42" || entry.Method != model.ShopRefundManual || entry.CompletedAt == nil {
			t.Fatalf("unexpected manual refund audit: %+v", entry)
		}
	}
	s.paymentConfig = channels
	if err := s.HandleShopPaymentNotify(ctx, payBody); err != nil {
		t.Fatalf("late paid callback: %v", err)
	}

	refunded, err := s.Order(ctx, 42, order.PublicID)
	if err != nil || refunded.Payment.Status != model.ShopPaymentRefunded || refunded.PaymentMerchantRef != "" || refunded.Refunds[1].StaffNote != "" {
		t.Fatalf("customer order: %+v, %v", refunded, err)
	}
	current, err := s.Product(ctx, product.PublicID)
	if err != nil || current.Stock != 3 {
		t.Fatalf("stock was not restored exactly once: %+v, %v", current, err)
	}
}

func TestRecordShopRefundKeepsFulfilledCashOrderAndStock(t *testing.T) {
	ctx := context.Background()
	s := newShopTestService(t)
	product, err := s.SaveProduct(ctx, "", shopTestProduct("REFUND-CASH-TEST", 2))
	if err != nil {
		t.Fatal(err)
	}
	order, err := s.PlaceOrder(ctx, 42, ShopCheckout{
		RequestKey: "shop_refund_cod_01", Recipient: "Member", Address: "Hong Kong", Phone: "23456789",
		Items: []ShopCheckoutItem{{ProductID: product.PublicID, Quantity: 1, UnitPriceCents: product.PriceCents}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.UpdateOrder(ctx, true, 7, order.PublicID, model.ShopOrderShipped, "SF123"); err != nil {
		t.Fatal(err)
	}
	_, err = s.RecordShopRefund(ctx, 7, order.PublicID, "")
	requireShopCode(t, err, errcode.CodeShopConflict)
	if _, err := s.UpdateOrder(ctx, true, 7, order.PublicID, model.ShopOrderDelivered, ""); err != nil {
		t.Fatal(err)
	}
	refunded, err := s.RecordShopRefund(ctx, 7, order.PublicID, "")
	if err != nil || refunded.Status != model.ShopOrderDelivered || refunded.Tracking != "SF123" ||
		refunded.PaidAt == nil || len(refunded.Refunds) != 1 || refunded.Refunds[0].Status != model.ShopRefundSucceeded {
		t.Fatalf("unexpected refund after delivery: %+v, %v", refunded, err)
	}
	current, err := s.Product(ctx, product.PublicID)
	if err != nil || current.Stock != 1 {
		t.Fatalf("refund changed shipped stock: %+v, %v", current, err)
	}
}
