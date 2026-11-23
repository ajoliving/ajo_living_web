// Regression coverage for inventory and shop order state.
package service

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"

	"gorm.io/driver/sqlite"
	"gorm.io/gorm"

	"ajoliving_web/http_service/internal/errcode"
	"ajoliving_web/http_service/internal/model"
)

func newShopTestService(t *testing.T) *ShopService {
	t.Helper()
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	raw, err := db.DB()
	if err != nil {
		t.Fatal(err)
	}
	raw.SetMaxOpenConns(1)
	t.Cleanup(func() { _ = raw.Close() })
	if err := db.AutoMigrate(&model.ShopMerchant{}, &model.ShopProduct{}, &model.ShopOrder{}, &model.ShopOrderItem{}); err != nil {
		t.Fatal(err)
	}
	return NewShopService(db)
}

func shopTestProduct(sku string, stock int) ShopProductInput {
	return ShopProductInput{
		SKU: sku, NameZH: "濾水壺", NameEN: "Water filter jug", CategoryZH: "家居用品", CategoryEN: "Home",
		PriceCents: 12990, Stock: stock, Published: true,
	}
}

func requireShopCode(t *testing.T, err error, code string) {
	t.Helper()
	var appErr *errcode.AppError
	if !errors.As(err, &appErr) || appErr.Code != code {
		t.Fatalf("expected %s, got %v", code, err)
	}
}

func TestShopCatalogueAndStockRevision(t *testing.T) {
	s := newShopTestService(t)
	ctx := context.Background()
	input := shopTestProduct("FILTER", 3)
	input.Published = false
	p, err := s.SaveProduct(ctx, "", input)
	if err != nil {
		t.Fatal(err)
	}
	_, err = s.Product(ctx, p.PublicID)
	requireShopCode(t, err, errcode.CodeNotFound)

	_, err = s.SaveProduct(ctx, "", input)
	requireShopCode(t, err, errcode.CodeShopConflict)
	input.Revision, input.Published = p.Revision, true
	p, err = s.SaveProduct(ctx, p.PublicID, input)
	if err != nil || p.Revision != 2 || !p.Published {
		t.Fatalf("publish: %+v, %v", p, err)
	}
	_, err = s.SaveProduct(ctx, p.PublicID, input)
	requireShopCode(t, err, errcode.CodeShopConflict)

	result, err := s.Catalogue(ctx, false, "filter", "Home", 1)
	if err != nil || result.Total != 1 || len(result.Items) != 1 || len(result.Categories) != 1 {
		t.Fatalf("catalogue: %+v, %v", result, err)
	}
	result, err = s.Catalogue(ctx, false, "%", "", 1)
	if err != nil || result.Total != 0 {
		t.Fatalf("literal wildcard: %+v, %v", result, err)
	}
}

func TestShopOrderLifecycleAndReplay(t *testing.T) {
	s := newShopTestService(t)
	ctx := context.Background()
	input := shopTestProduct("FILTER", 3)
	product, err := s.SaveProduct(ctx, "", input)
	if err != nil {
		t.Fatal(err)
	}
	checkout := ShopCheckout{
		RequestKey: "checkout_replay_001", Recipient: "Test Recipient", Phone: "2123 4567", Address: "Test address",
		Items: []ShopCheckoutItem{{ProductID: product.PublicID, Quantity: 2, UnitPriceCents: input.PriceCents}},
	}
	order, err := s.PlaceOrder(ctx, 42, checkout)
	if err != nil || order.Status != model.ShopOrderPlaced || order.TotalCents != 25980 || order.Phone != "+85221234567" || len(order.Items) != 1 {
		t.Fatalf("checkout: %+v, %v", order, err)
	}
	retry, err := s.PlaceOrder(ctx, 42, checkout)
	if err != nil || retry.PublicID != order.PublicID {
		t.Fatalf("checkout replay: %+v, %v", retry, err)
	}
	changed := checkout
	changed.Address = "New address"
	_, err = s.PlaceOrder(ctx, 42, changed)
	requireShopCode(t, err, errcode.CodeIdempotencyConflict)
	_, err = s.Order(ctx, 43, order.PublicID)
	requireShopCode(t, err, errcode.CodeNotFound)
	_, err = s.UpdateOrder(ctx, false, 42, order.PublicID, model.ShopOrderShipped, "TEST")
	requireShopCode(t, err, errcode.CodeValidationError)
	p, err := s.Product(ctx, product.PublicID)
	if err != nil || p.Stock != 1 {
		t.Fatalf("reserved stock: %+v, %v", p, err)
	}

	cancelled, err := s.UpdateOrder(ctx, false, 42, order.PublicID, model.ShopOrderCancelled, "")
	if err != nil || cancelled.Status != model.ShopOrderCancelled {
		t.Fatalf("cancellation: %+v, %v", cancelled, err)
	}
	if _, err := s.UpdateOrder(ctx, false, 42, order.PublicID, model.ShopOrderCancelled, ""); err != nil {
		t.Fatal(err)
	}
	p, err = s.Product(ctx, product.PublicID)
	if err != nil || p.Stock != 3 {
		t.Fatalf("restored stock: %+v, %v", p, err)
	}

	checkout.RequestKey = "checkout_replay_002"
	order, err = s.PlaceOrder(ctx, 42, checkout)
	if err != nil {
		t.Fatal(err)
	}
	_, err = s.UpdateOrder(ctx, true, 99, order.PublicID, model.ShopOrderDelivered, "")
	requireShopCode(t, err, errcode.CodeShopConflict)
	shipped, err := s.UpdateOrder(ctx, true, 99, order.PublicID, model.ShopOrderShipped, "TEST-1")
	if err != nil || shipped.Tracking != "TEST-1" || shipped.PaidAt != nil {
		t.Fatalf("dispatch: %+v, %v", shipped, err)
	}
	_, err = s.UpdateOrder(ctx, false, 42, order.PublicID, model.ShopOrderCancelled, "")
	requireShopCode(t, err, errcode.CodeShopConflict)
	delivered, err := s.UpdateOrder(ctx, true, 99, order.PublicID, model.ShopOrderDelivered, "")
	if err != nil || delivered.Status != model.ShopOrderDelivered || delivered.PaidAt == nil {
		t.Fatalf("delivery: %+v, %v", delivered, err)
	}
}

func TestShopCheckoutRollsBackEarlierLines(t *testing.T) {
	s := newShopTestService(t)
	ctx := context.Background()
	var products []model.ShopProduct
	for _, sku := range []string{"A", "B"} {
		p, err := s.SaveProduct(ctx, "", shopTestProduct(sku, 2))
		if err != nil {
			t.Fatal(err)
		}
		products = append(products, p)
	}
	slices.SortFunc(products, func(a, b model.ShopProduct) int { return strings.Compare(a.PublicID, b.PublicID) })
	checkout := ShopCheckout{
		RequestKey: "checkout_rollback_001", Recipient: "Test Recipient", Phone: "21234567", Address: "Test address",
		Items: []ShopCheckoutItem{
			{ProductID: products[0].PublicID, Quantity: 1, UnitPriceCents: products[0].PriceCents},
			{ProductID: products[1].PublicID, Quantity: 3, UnitPriceCents: products[1].PriceCents},
		},
	}
	_, err := s.PlaceOrder(ctx, 42, checkout)
	requireShopCode(t, err, errcode.CodeShopConflict)
	checkout.Items[1].Quantity = 1
	checkout.Items[1].UnitPriceCents--
	_, err = s.PlaceOrder(ctx, 42, checkout)
	requireShopCode(t, err, errcode.CodeShopConflict)
	product, err := s.Product(ctx, products[0].PublicID)
	if err != nil || product.Stock != 2 || product.Revision != products[0].Revision {
		t.Fatalf("stock was changed by a failed checkout: %+v, %v", product, err)
	}
	orders, err := s.Orders(ctx, false, 42, 1)
	if err != nil || orders.Total != 0 {
		t.Fatalf("failed order was persisted: %+v, %v", orders, err)
	}
}
