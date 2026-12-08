// Checkout coverage for guest authorization, tariff snapshots and SF destinations.
package service

import (
	"context"
	"net/http"
	"strings"
	"testing"

	"ajoliving_web/http_service/internal/config"
	"ajoliving_web/http_service/internal/errcode"
	"ajoliving_web/http_service/internal/model"
)

func TestShopGuestSFOrderIncludesShippingInGatewayAmount(t *testing.T) {
	ctx := context.Background()
	var order model.ShopOrder
	const pointCode = "TESTLOCKER"
	s, _ := newShopPayTest(t, func(path string, payload map[string]any, _ *http.Request) map[string]any {
		if path != shopEasyLinkUnifyPath || paymentInt64Value(payload["amount"]) != 13990 ||
			payload["returnUrl"] != "https://web.example.org/shop/guest-orders/"+order.PublicID+"?payment=return" {
			t.Fatalf("unexpected guest payment request for %s", path)
		}
		return map[string]any{"mchOrderNo": order.Payment.MerchantRef, "payOrderId": "gateway-guest", "orderState": 1,
			"payDataType": "payurl", "payData": "https://gateway.example.org/pay"}
	})
	s.sfPickup = NewShopSFPickupCatalogue([]config.ShopSFPickupPoint{{Code: pointCode, Type: "locker", NameZH: "測試櫃", AddressZH: "測試取件地址"}})
	_, err := s.SaveFulfilment(ctx, model.ShopFulfilmentSettings{DeliveryFeeCents: 1000, FreeShippingMinCents: 20000})
	if err != nil {
		t.Fatal(err)
	}
	product, err := s.SaveProduct(ctx, "", shopTestProduct("GUEST-TEST", 2))
	if err != nil {
		t.Fatal(err)
	}
	key, wrongKey := strings.Repeat("a", 64), strings.Repeat("b", 64)
	fee := int64(0)
	input := ShopCheckout{RequestKey: "guest_order_request_01", Recipient: "Guest", Phone: "23456789",
		Address: "Client supplied address", Fulfilment: model.ShopSFPickup, PickupCode: pointCode, ShippingFeeCents: &fee, PaymentChannel: "WX_H5",
		Items: []ShopCheckoutItem{{ProductID: product.PublicID, Quantity: 1, UnitPriceCents: 12990}},
	}
	_, err = s.PlaceGuestOrder(ctx, key, input)
	requireShopCode(t, err, errcode.CodeShopConflict)
	fee = 1000
	order, err = s.PlaceGuestOrder(ctx, key, input)
	if err != nil || order.PickupCode != pointCode || order.Address != "測試取件地址" || order.ShippingFeeCents != 1000 ||
		order.Payment == nil || order.TotalCents != 13990 || order.GuestTokenHash == key || order.GuestTokenHash == "" {
		t.Fatalf("guest checkout snapshot: %+v, %v", order, err)
	}
	_, err = s.PlaceGuestOrder(ctx, wrongKey, input)
	requireShopCode(t, err, errcode.CodeIdempotencyConflict)
	replay, err := s.PlaceGuestOrder(ctx, key, input)
	if err != nil || replay.PublicID != order.PublicID {
		t.Fatalf("guest checkout replay: %v", err)
	}
	_, err = s.Order(ctx, 0, order.PublicID)
	requireShopCode(t, err, errcode.CodeNotFound)
	_, err = s.GuestOrder(ctx, wrongKey, order.PublicID)
	requireShopCode(t, err, errcode.CodeNotFound)
	_, err = s.GuestPayment(ctx, wrongKey, order.PublicID)
	requireShopCode(t, err, errcode.CodeNotFound)
	_, err = s.CancelGuestOrder(ctx, wrongKey, order.PublicID)
	requireShopCode(t, err, errcode.CodeNotFound)
	payment, err := s.GuestPayment(ctx, key, order.PublicID)
	if err != nil || payment.Payment.PayDataType != "payUrl" {
		t.Fatalf("production-format H5 instructions: %+v, %v", payment, err)
	}
}

func TestShopStorePickupHandoverAndFreeShippingBoundary(t *testing.T) {
	ctx := context.Background()
	s := newShopTestService(t)
	_, err := s.SaveFulfilment(ctx, model.ShopFulfilmentSettings{DeliveryFeeCents: 1000, FreeShippingMinCents: 12990,
		StorePickupName: "測試店", StorePickupAddress: "測試門店地址"})
	if err != nil {
		t.Fatal(err)
	}
	product, err := s.SaveProduct(ctx, "", shopTestProduct("PICKUP-TEST", 2))
	if err != nil {
		t.Fatal(err)
	}
	base := ShopCheckout{RequestKey: "shipping_threshold_order", Recipient: "Member", Phone: "23456789", Address: "HK",
		Items: []ShopCheckoutItem{{ProductID: product.PublicID, Quantity: 1, UnitPriceCents: 12990}}}
	delivery, err := s.PlaceOrder(ctx, 42, base)
	if err != nil || delivery.ShippingFeeCents != 0 || delivery.TotalCents != 12990 || delivery.Fulfilment != model.ShopDelivery {
		t.Fatalf("free shipping threshold: %+v, %v", delivery, err)
	}
	base.RequestKey = "store_pickup_order_test"
	base.Fulfilment, base.Address = model.ShopStorePickup, ""
	pickup, err := s.PlaceOrder(ctx, 42, base)
	if err != nil || pickup.Address != "測試門店地址" || pickup.ShippingFeeCents != 0 {
		t.Fatalf("store pickup: %+v, %v", pickup, err)
	}
	_, err = s.UpdateOrder(ctx, true, 1, pickup.PublicID, model.ShopOrderShipped, "SF0123456789")
	requireShopCode(t, err, errcode.CodeShopConflict)
	ready, err := s.UpdateOrder(ctx, true, 1, pickup.PublicID, model.ShopOrderReadyPickup, "")
	if err != nil || ready.Status != model.ShopOrderReadyPickup || ready.PaidAt != nil {
		t.Fatalf("store pickup readiness: %+v, %v", ready, err)
	}
	collected, err := s.UpdateOrder(ctx, true, 1, pickup.PublicID, model.ShopOrderCollected, "")
	if err != nil || collected.Status != model.ShopOrderCollected || collected.PaidAt == nil {
		t.Fatalf("store pickup handover: %+v, %v", collected, err)
	}
}
