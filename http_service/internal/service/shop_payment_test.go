/*
 * 商城好易聯流程測試。
 * 1. 驗證付款發起、身份及金額核對、付款與履約分離。
 * 2. 驗證付款重入及逾時庫存處置。
 */
package service

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"ajoliving_web/http_service/internal/config"
	"ajoliving_web/http_service/internal/errcode"
	"ajoliving_web/http_service/internal/model"
)

type shopGatewayTestTransport func(*http.Request) (*http.Response, error)

func (f shopGatewayTestTransport) RoundTrip(request *http.Request) (*http.Response, error) {
	return f(request)
}

// 1. newShopPayTest sets up a fake HTTPS gateway transport with isolated channel apps.
func newShopPayTest(t *testing.T, response func(string, map[string]any, *http.Request) map[string]any) (*ShopService, *time.Time) {
	t.Helper()
	start := time.Date(2026, 11, 25, 3, 15, 0, 0, time.UTC)
	cfg := &config.Config{
		ShopEasyLink: config.ShopEasyLinkConfig{
			Enabled: true, GatewayURL: "https://test-gateway.example.org",
			Timeout: time.Second, Expiry: 5 * time.Minute,
			NotifyURL:     "https://api.example.org/api/v1/shop/payments/easylink/notify",
			ReturnBaseURL: "https://web.example.org",
			Channels: map[string]config.ShopEasyLinkChannelConfig{
				"ALI_QR": {
					MerchantNo: "test-merchant-qr",
					PaymentChannelConfig: config.PaymentChannelConfig{
						AppID: "app-qr", AppSecret: "fake-secret-qr",
					},
				},
				"WX_H5": {
					MerchantNo: "test-merchant-h5",
					PaymentChannelConfig: config.PaymentChannelConfig{
						AppID: "app-h5", AppSecret: "fake-secret-h5",
					},
				},
			},
		},
	}
	service := NewShopServiceWithRuntime(&Runtime{DB: newShopTestService(t).db, Config: cfg, Now: func() time.Time { return start }})
	service.paymentClient.Transport = shopGatewayTestTransport(func(request *http.Request) (*http.Response, error) {
		var body map[string]any
		if err := json.NewDecoder(request.Body).Decode(&body); err != nil {
			t.Errorf("decode shop gateway request: %v", err)
			return nil, err
		}
		var secret string
		for _, channel := range cfg.ShopEasyLink.Channels {
			if body["mchNo"] == channel.MerchantNo && body["appId"] == channel.AppID {
				secret = channel.AppSecret
			}
		}
		if request.URL.Scheme != "https" || len(paymentStringValue(body["mchOrderNo"])) != 30 ||
			request.URL.Host != "test-gateway.example.org" || secret == "" ||
			!paymentVerifySignature(body, paymentStringValue(body["sign"]), secret) {
			t.Error("unexpected or unsigned shop gateway request")
		}
		data := response(request.URL.Path, body, request)
		if data == nil {
			return nil, io.ErrUnexpectedEOF
		}
		raw, err := json.Marshal(map[string]any{"code": 0, "data": data, "sign": paymentSignPayload(data, secret)})
		if err != nil {
			return nil, err
		}
		return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(string(raw)))}, nil
	})
	return service, &start
}

// 2. placeShopPayTestOrder reserves one unit via the normal checkout entry point.
func placeShopPayTestOrder(t *testing.T, service *ShopService, product model.ShopProduct, requestKey, channel string) model.ShopOrder {
	t.Helper()
	order, err := service.PlaceOrder(context.Background(), 42, ShopCheckout{
		RequestKey: requestKey, Recipient: "Member", Address: "Hong Kong", Phone: "23456789", PaymentChannel: channel,
		Items: []ShopCheckoutItem{{ProductID: product.PublicID, Quantity: 1, UnitPriceCents: product.PriceCents}},
	})
	if err != nil || order.Payment == nil {
		t.Fatalf("place online shop order: %v", err)
	}
	return order
}

// 3. shopGatewayProof produces authoritative fake gateway data for a payment.
func shopGatewayProof(order model.ShopOrder, gatewayRef string, state int64) map[string]any {
	return map[string]any{
		"payOrderId": gatewayRef, "mchOrderNo": order.Payment.MerchantRef, "wayCode": order.Payment.Channel,
		"mchNo": order.Payment.MerchantNo, "appId": order.Payment.AppID, "amount": order.TotalCents, "currency": "HKD", "state": state,
	}
}

// 4. shopGatewayNotifyBody signs a fake form callback.
func shopGatewayNotifyBody(service *ShopService, order model.ShopOrder, data map[string]any) string {
	fields := url.Values{}
	for key, value := range data {
		fields.Set(key, paymentStringValue(value))
	}
	fields.Set("sign", paymentSignPayload(data, service.paymentConfig.Channels[order.Payment.Channel].AppSecret))
	return fields.Encode()
}

// 5. TestShopPaymentProofAndFulfilment verifies authorization, monetary evidence, and paid-only dispatch.
func TestShopPaymentProofAndFulfilment(t *testing.T) {
	ctx := context.Background()
	var order model.ShopOrder
	service, now := newShopPayTest(t, func(path string, payload map[string]any, _ *http.Request) map[string]any {
		if path != shopEasyLinkUnifyPath || payload["wayCode"] != "WX_H5" || paymentInt64Value(payload["amount"]) != order.TotalCents ||
			payload["notifyUrl"] != "https://api.example.org/api/v1/shop/payments/easylink/notify" ||
			payload["returnUrl"] != "https://web.example.org/shop/orders/"+order.PublicID+"?payment=return" {
			t.Errorf("unexpected shop gateway create request: %s", path)
		}
		return map[string]any{"mchOrderNo": order.Payment.MerchantRef, "payOrderId": "gateway-1", "orderState": 1,
			"payDataType": "payurl", "payData": "https://gateway.example.org/pay/1"}
	})
	product, err := service.SaveProduct(ctx, "", shopTestProduct("PAYMENT-PROOF", 2))
	if err != nil {
		t.Fatal(err)
	}
	order = placeShopPayTestOrder(t, service, product, "payment-proof-request-12", "WX_H5")
	if order.Status != model.ShopOrderPlaced || order.PaymentMethod != model.ShopPaymentEasyLink || order.Payment.Started || order.PaidAt != nil {
		t.Fatal("checkout must reserve without confirming payment")
	}
	_, err = service.StartOrCheckShopPayment(ctx, 999, order.PublicID)
	requireShopCode(t, err, errcode.CodeNotFound)
	_, err = service.UpdateOrder(ctx, true, 0, order.PublicID, model.ShopOrderShipped, "courier")
	requireShopCode(t, err, errcode.CodeShopConflict)

	order, err = service.StartOrCheckShopPayment(ctx, 42, order.PublicID)
	if err != nil || !order.Payment.Started || order.Payment.PayDataType != "payUrl" || order.PaidAt != nil {
		t.Fatalf("payment start: %v", err)
	}
	for _, mismatch := range []struct{ name, value string }{
		{"amount", "1"}, {"currency", "USD"}, {"appId", "other-app"}, {"mchNo", "other-merchant"},
		{"wayCode", "ALI_QR"}, {"payOrderId", "unrelated"},
	} {
		proof := shopGatewayProof(order, "gateway-1", 2)
		proof[mismatch.name] = mismatch.value
		err := service.HandleShopPaymentNotify(ctx, shopGatewayNotifyBody(service, order, proof))
		requireShopCode(t, err, errcode.CodeValidationError)
	}
	proof := shopGatewayProof(order, "gateway-1", 2)
	notify := shopGatewayNotifyBody(service, order, proof)
	requireShopCode(t, service.HandleShopPaymentNotify(ctx, notify+"&amount=1"), errcode.CodeValidationError)
	if err := service.HandleShopPaymentNotify(ctx, notify); err != nil {
		t.Fatal(err)
	}
	paidAt := *now
	*now = now.Add(time.Minute)
	if err := service.HandleShopPaymentNotify(ctx, notify); err != nil {
		t.Fatal(err)
	}
	order, err = service.Order(ctx, 42, order.PublicID)
	if err != nil || order.Payment.Status != model.ShopPaymentPaid || order.PaidAt == nil || !order.PaidAt.Equal(paidAt) || order.Payment.PayData != "" {
		t.Fatalf("payment confirmation did not settle exactly once: %v", err)
	}
	_, err = service.UpdateOrder(ctx, false, 42, order.PublicID, model.ShopOrderCancelled, "")
	requireShopCode(t, err, errcode.CodeShopConflict)
	order, err = service.UpdateOrder(ctx, true, 0, order.PublicID, model.ShopOrderShipped, "courier")
	if err != nil {
		t.Fatal(err)
	}
	order, err = service.UpdateOrder(ctx, true, 0, order.PublicID, model.ShopOrderDelivered, "")
	if err != nil || order.PaidAt == nil || !order.PaidAt.Equal(paidAt) {
		t.Fatalf("online delivery must preserve payment timestamp: %v", err)
	}
}

// 6. TestShopPaymentStartsOnlyOnce verifies simultaneous retry safety around the gateway request.
func TestShopPaymentStartsOnlyOnce(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 4*time.Second)
	defer cancel()
	var order model.ShopOrder
	var starts atomic.Int32
	ready, release := make(chan struct{}), make(chan struct{})
	service, _ := newShopPayTest(t, func(path string, payload map[string]any, request *http.Request) map[string]any {
		if path == shopEasyLinkUnifyPath {
			if starts.Add(1) != 1 {
				t.Error("issued another unified order for the same reservation")
				return nil
			}
			if payload["returnUrl"] != nil {
				t.Error("QR payments must use server-side reconciliation")
			}
			close(ready)
			select {
			case <-release:
			case <-request.Context().Done():
				return nil
			}
			return map[string]any{"mchOrderNo": order.Payment.MerchantRef, "payOrderId": "gateway-2", "orderState": 1,
				"payDataType": "codeUrl", "payData": "test-qr-content"}
		}
		return shopGatewayProof(order, "gateway-2", 1)
	})
	product, err := service.SaveProduct(ctx, "", shopTestProduct("PAYMENT-RETRY", 2))
	if err != nil {
		t.Fatal(err)
	}
	order = placeShopPayTestOrder(t, service, product, "payment-retry-request-12", "ALI_QR")
	result := make(chan error, 1)
	go func() {
		_, err := service.StartOrCheckShopPayment(ctx, 42, order.PublicID)
		result <- err
	}()
	select {
	case <-ready:
	case err := <-result:
		t.Fatalf("gateway create did not begin: %v", err)
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	}
	retry, err := service.StartOrCheckShopPayment(ctx, 42, order.PublicID)
	close(release)
	if err != nil || retry.PaidAt != nil || retry.Payment.Status != model.ShopPaymentPending {
		t.Fatalf("simultaneous payment check: %v", err)
	}
	if initialErr := <-result; initialErr != nil {
		t.Fatal(initialErr)
	}
	current, err := service.Order(ctx, 42, order.PublicID)
	if err != nil || current.Payment.PayData != "test-qr-content" || starts.Load() != 1 {
		t.Fatalf("initial create did not preserve payment instructions: %v", err)
	}
}

// 7. TestShopPaymentExpiryRetainsUncertainStock releases inventory only after proven closure.
func TestShopPaymentExpiryRetainsUncertainStock(t *testing.T) {
	ctx := context.Background()
	var started model.ShopOrder
	queryState := int64(1)
	closeCalls := 0
	service, now := newShopPayTest(t, func(path string, _ map[string]any, _ *http.Request) map[string]any {
		if path == shopEasyLinkQueryPath {
			return shopGatewayProof(started, "gateway-3", queryState)
		}
		if path == shopEasyLinkClosePath {
			closeCalls++
		}
		return nil // 7.1 Simulate ambiguous create and close requests.
	})
	product, err := service.SaveProduct(ctx, "", shopTestProduct("PAYMENT-EXPIRY", 2))
	if err != nil {
		t.Fatal(err)
	}
	started = placeShopPayTestOrder(t, service, product, "payment-expiry-started-12", "ALI_QR")
	unstarted := placeShopPayTestOrder(t, service, product, "payment-expiry-reserved-12", "ALI_QR")
	_, err = service.StartOrCheckShopPayment(ctx, 42, started.PublicID)
	requireShopCode(t, err, errcode.CodeInternalError)
	_, err = service.UpdateOrder(ctx, false, 42, started.PublicID, model.ShopOrderCancelled, "")
	requireShopCode(t, err, errcode.CodeShopConflict)
	if closeCalls != 1 {
		t.Fatal("member cancellation must request and verify gateway closure")
	}

	*now = now.Add(6 * time.Minute)
	service.expireShopPayments(ctx)
	unstarted, err = service.Order(ctx, 42, unstarted.PublicID)
	if err != nil || unstarted.Status != model.ShopOrderCancelled || unstarted.Payment.Status != model.ShopPaymentClosed {
		t.Fatalf("expired unstarted reservation: %v", err)
	}
	product, err = service.Product(ctx, product.PublicID)
	if err != nil || product.Stock != 1 {
		t.Fatalf("uncertain started payment should remain reserved: %v", err)
	}
	if closeCalls != 2 {
		t.Fatal("expiry must attempt closure for a pending started payment")
	}

	queryState = 6
	service.expireShopPayments(ctx)
	service.expireShopPayments(ctx)
	product, err = service.Product(ctx, product.PublicID)
	if err != nil || product.Stock != 2 {
		t.Fatalf("signed closure did not release once: %v", err)
	}
	paidTooLate := shopGatewayProof(started, "gateway-3", 2)
	err = service.HandleShopPaymentNotify(ctx, shopGatewayNotifyBody(service, started, paidTooLate))
	requireShopCode(t, err, errcode.CodeShopConflict)
	current, err := service.Order(ctx, 42, started.PublicID)
	if err != nil || current.Status != model.ShopOrderCancelled || current.PaidAt != nil {
		t.Fatalf("contradictory payment proof must not revive a released order: %v", err)
	}
}

// 8. TestShopPaymentCreateRequiresMatchingQuery verifies that unified-order success is insufficient.
func TestShopPaymentCreateRequiresMatchingQuery(t *testing.T) {
	ctx := context.Background()
	var order model.ShopOrder
	queryAmount := int64(1)
	service, _ := newShopPayTest(t, func(path string, _ map[string]any, _ *http.Request) map[string]any {
		if path == shopEasyLinkUnifyPath {
			return map[string]any{"mchOrderNo": order.Payment.MerchantRef, "payOrderId": "gateway-4", "orderState": 2}
		}
		data := shopGatewayProof(order, "gateway-4", 2)
		data["amount"] = queryAmount
		return data
	})
	product, err := service.SaveProduct(ctx, "", shopTestProduct("PAYMENT-QUERY", 2))
	if err != nil {
		t.Fatal(err)
	}
	order = placeShopPayTestOrder(t, service, product, "payment-query-amount-12", "WX_H5")
	_, err = service.StartOrCheckShopPayment(ctx, 42, order.PublicID)
	requireShopCode(t, err, errcode.CodeValidationError)
	current, err := service.Order(ctx, 42, order.PublicID)
	if err != nil || current.Payment.Status != model.ShopPaymentPending || current.PaidAt != nil {
		t.Fatalf("unified-order success bypassed monetary reconciliation: %v", err)
	}
	queryAmount = order.TotalCents
	current, err = service.StartOrCheckShopPayment(ctx, 42, order.PublicID)
	if err != nil || current.Payment.Status != model.ShopPaymentPaid || current.PaidAt == nil {
		t.Fatalf("matching signed query should confirm payment: %v", err)
	}
}

// 9. TestShopPaymentAmountLimitRollsBackStock verifies the integer gateway amount bound.
func TestShopPaymentAmountLimitRollsBackStock(t *testing.T) {
	ctx := context.Background()
	service, _ := newShopPayTest(t, func(string, map[string]any, *http.Request) map[string]any {
		t.Error("over-limit order must not reach the gateway")
		return nil
	})
	products := make([]model.ShopProduct, 0, 3)
	for _, sku := range []string{"PAYMENT-LIMIT-1", "PAYMENT-LIMIT-2", "PAYMENT-LIMIT-3"} {
		input := shopTestProduct(sku, 100)
		input.PriceCents = 10000000
		product, err := service.SaveProduct(ctx, "", input)
		if err != nil {
			t.Fatal(err)
		}
		products = append(products, product)
	}
	checkout := ShopCheckout{RequestKey: "payment-limit-amount-12", Recipient: "Member", Address: "Hong Kong", Phone: "23456789", PaymentChannel: "ALI_QR"}
	for _, product := range products {
		checkout.Items = append(checkout.Items, ShopCheckoutItem{ProductID: product.PublicID, Quantity: 99, UnitPriceCents: product.PriceCents})
	}
	_, err := service.PlaceOrder(ctx, 42, checkout)
	requireShopCode(t, err, errcode.CodeValidationError)
	for _, product := range products {
		current, err := service.Product(ctx, product.PublicID)
		if err != nil || current.Stock != 100 {
			t.Fatalf("over-limit checkout changed stock: %v", err)
		}
	}
	orders, err := service.Orders(ctx, false, 42, 1)
	if err != nil || orders.Total != 0 {
		t.Fatalf("over-limit checkout created an order: %v", err)
	}
}

// 10. TestShopPaymentLegacyCheckoutReplay preserves existing COD orders when online payments are enabled.
func TestShopPaymentLegacyCheckoutReplay(t *testing.T) {
	ctx := context.Background()
	service, _ := newShopPayTest(t, func(string, map[string]any, *http.Request) map[string]any {
		t.Error("COD order must not reach the gateway")
		return nil
	})
	service.paymentConfig.Enabled = false
	product, err := service.SaveProduct(ctx, "", shopTestProduct("LEGACY-ONLINE-PAYMENT", 2))
	if err != nil {
		t.Fatal(err)
	}
	checkout := ShopCheckout{
		RequestKey: "payment-legacy-checkout-12", Recipient: "Member", Address: "Hong Kong", Phone: "23456789",
		Items: []ShopCheckoutItem{{ProductID: product.PublicID, Quantity: 1, UnitPriceCents: product.PriceCents}},
	}
	original, err := service.PlaceOrder(ctx, 42, checkout)
	if err != nil || original.PaymentMethod != model.ShopPaymentCOD {
		t.Fatalf("legacy checkout: %v", err)
	}

	service.paymentConfig.Enabled = true
	replay, err := service.PlaceOrder(ctx, 42, checkout)
	if err != nil || original.ID != replay.ID || replay.PaymentMethod != model.ShopPaymentCOD {
		t.Fatalf("legacy checkout replay after enabling payment: %v", err)
	}
	checkout.RequestKey = "payment-new-checkout-without-method"
	_, err = service.PlaceOrder(ctx, 42, checkout)
	requireShopCode(t, err, errcode.CodeValidationError)
}
