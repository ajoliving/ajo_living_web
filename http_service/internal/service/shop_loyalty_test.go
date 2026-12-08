package service

import (
	"context"
	"testing"

	"gorm.io/gorm"

	"ajoliving_web/http_service/internal/errcode"
	"ajoliving_web/http_service/internal/model"
)

func seedShopPoints(t *testing.T, s *ShopService, buyer, amount int64) {
	t.Helper()
	ctx := context.Background()
	if err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		_, err := s.shopWallet().CreditPointsWithTx(ctx, tx, WalletCreditParams{UserID: buyer, Amount: amount, SourceType: WalletSourceOperatorGrant})
		return err
	}); err != nil {
		t.Fatal(err)
	}
}

func expectShopPointsBalance(t *testing.T, s *ShopService, buyer, want int64) {
	t.Helper()
	loyalty, err := s.Loyalty(context.Background(), buyer)
	if err != nil || loyalty.Balance != want {
		t.Fatalf("wallet balance = %d, want %d, error %v", loyalty.Balance, want, err)
	}
}

func TestShopLoyaltyRedeemsRewardsAndReversesARefund(t *testing.T) {
	s, ctx := newShopTestService(t), context.Background()
	const buyer = int64(42)
	settings, err := s.LoyaltySettings(ctx)
	if err != nil || settings.PointsPerHKD != 100 || settings.RewardPerHKD != 10 {
		t.Fatalf("default loyalty rates: %+v, %v", settings, err)
	}
	seedShopPoints(t, s, buyer, 2000)
	product, err := s.SaveProduct(ctx, "", shopTestProduct("REWARD", 4))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.SaveProduct(ctx, "", shopTestProduct("NEWER", 3)); err != nil {
		t.Fatal(err)
	}
	if err := s.RecordProductView(ctx, product.PublicID); err != nil {
		t.Fatal(err)
	}
	if _, err := s.SaveFulfilment(ctx, model.ShopFulfilmentSettings{DeliveryFeeCents: 300, FreeShippingMinCents: 20000}); err != nil {
		t.Fatal(err)
	}
	fee, discount, reward := int64(300), int64(1000), int64(1199)
	input := ShopCheckout{RequestKey: "loyalty-order-checkout", Recipient: "Test Recipient", Phone: "21234567", Address: "Test address",
		ShippingFeeCents: &fee, PointsUsed: 1000, PointsDiscount: &discount, RewardPoints: &reward,
		Items: []ShopCheckoutItem{{ProductID: product.PublicID, Quantity: 1, UnitPriceCents: product.PriceCents}}}
	order, err := s.PlaceOrder(ctx, buyer, input)
	if err != nil || order.TotalCents != 12290 || order.RewardPoints != reward || order.RewardGrantedAt != nil {
		t.Fatalf("order totals: %+v, %v", order, err)
	}
	if replay, err := s.PlaceOrder(ctx, buyer, input); err != nil || replay.ID != order.ID {
		t.Fatalf("request replay changed the order: %v", err)
	}
	expectShopPointsBalance(t, s, buyer, 1000)
	if _, err := s.SaveLoyaltySettings(ctx, model.ShopLoyaltySettings{PointsPerHKD: 20, RewardPerHKD: 2}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.UpdateOrder(ctx, true, 99, order.PublicID, model.ShopOrderShipped, "TEST123"); err != nil {
		t.Fatal(err)
	}
	delivered, err := s.UpdateOrder(ctx, true, 99, order.PublicID, model.ShopOrderDelivered, "")
	if err != nil || delivered.RewardGrantedAt == nil {
		t.Fatalf("reward was not issued at delivery: %v", err)
	}
	if _, err := s.UpdateOrder(ctx, true, 99, order.PublicID, model.ShopOrderDelivered, ""); err != nil {
		t.Fatal(err)
	}
	expectShopPointsBalance(t, s, buyer, 2199)
	result, err := s.CatalogueFiltered(ctx, false, "", "", 1, ShopCatalogueFilter{Sort: "sold_desc"})
	if err != nil || len(result.Items) != 2 || result.Items[0].PublicID != product.PublicID || result.Items[0].SoldCount != 1 || result.Items[0].ViewCount != 1 {
		t.Fatalf("sold and viewed product order: %+v, %v", result, err)
	}
	if err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		_, err := s.shopWallet().SpendPointsWithTx(ctx, tx, WalletSpendParams{UserID: buyer, Amount: 2199})
		return err
	}); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 2; i++ {
		refunded, err := s.RecordShopRefund(ctx, 99, order.PublicID, "test refund")
		if err != nil || len(refunded.Refunds) != 1 || refunded.Refunds[0].AmountCents != 12290 {
			t.Fatalf("cash and points refund: %+v, %v", refunded.Refunds, err)
		}
	}
	expectShopPointsBalance(t, s, buyer, -199)
	result, err = s.CatalogueFiltered(ctx, false, "", "", 1, ShopCatalogueFilter{Sort: "sold_desc"})
	if err != nil || len(result.Items) != 2 || result.Items[0].SKU != "NEWER" || result.Items[1].SoldCount != 0 {
		t.Fatalf("refunded sale remained in catalogue sales: %+v, %v", result, err)
	}
}

func TestShopLoyaltyReturnsPointsAfterCancellationOrPaymentExpiry(t *testing.T) {
	s, clock := newShopPayTest(t, nil)
	ctx := context.Background()
	const buyer = int64(42)
	seedShopPoints(t, s, buyer, 5000)
	input := shopTestProduct("POINTSONLY", 2)
	input.PriceCents = 5000
	product, err := s.SaveProduct(ctx, "", input)
	if err != nil {
		t.Fatal(err)
	}
	discount := int64(5000)
	checkout := ShopCheckout{RequestKey: "fully-redeemed-order", Recipient: "Test Recipient", Phone: "21234567", Address: "Test address",
		PointsUsed: 5000, PointsDiscount: &discount, Items: []ShopCheckoutItem{{ProductID: product.PublicID, Quantity: 1, UnitPriceCents: 5000}}}
	order, err := s.PlaceOrder(ctx, buyer, checkout)
	if err != nil || order.PaymentMethod != model.ShopPaymentPoints || order.Payment != nil || order.TotalCents != 0 || order.PaidAt == nil {
		t.Fatalf("points-only checkout: %+v, %v", order, err)
	}
	expectShopPointsBalance(t, s, buyer, 0)
	if _, err = s.UpdateOrder(ctx, false, buyer, order.PublicID, model.ShopOrderCancelled, ""); err != nil {
		t.Fatal(err)
	}
	expectShopPointsBalance(t, s, buyer, 5000)
	discount = 1001
	checkout.RequestKey, checkout.PointsUsed, checkout.PaymentChannel = "partially-redeemed-order", 1000, "ALI_QR"
	_, err = s.PlaceOrder(ctx, buyer, checkout)
	requireShopCode(t, err, errcode.CodeShopConflict)
	expectShopPointsBalance(t, s, buyer, 5000)
	discount = 1000
	order, err = s.PlaceOrder(ctx, buyer, checkout)
	if err != nil || order.Payment == nil || order.Payment.AmountCents != 4000 {
		t.Fatalf("mixed online checkout: %+v, %v", order, err)
	}
	expectShopPointsBalance(t, s, buyer, 4000)
	*clock = clock.Add(s.paymentConfig.Expiry)
	s.expireShopPayment(ctx, order.ID)
	expectShopPointsBalance(t, s, buyer, 5000)
	order, err = s.Order(ctx, buyer, order.PublicID)
	if err != nil || order.Status != model.ShopOrderCancelled {
		t.Fatalf("expired order was not cancelled: %v", err)
	}
}
