/*
 * 商城好易聯設定測試。
 * 1. 驗證商城沿用 AJO 收款渠道並自行設定回調。
 * 2. 驗證渠道資料不完整或環境不匹配時拒絕啟用。
 */
package config

import (
	"slices"
	"testing"
)

func TestSharedShopEasyLinkChannelSelection(t *testing.T) {
	t.Setenv("APP_ENV", "testing")
	t.Setenv("APP_PUBLIC_BASE_URL", "https://test.example.org")
	t.Setenv("APP_API_PUBLIC_BASE_URL", "https://test.example.org")
	t.Setenv("EASYLINK_ENV", "production")
	t.Setenv("EASYLINK_BASE_URL", defaultPaymentGatewayBaseURL("production"))
	t.Setenv("EASYLINK_MCH_NO", "ajo-shared-merchant")
	t.Setenv("EASYLINK_WX_H5_APP_ID", "ajo-shared-wechat-h5")
	t.Setenv("EASYLINK_WX_H5_APP_SECRET", "example-h5-secret")
	t.Setenv("EASYLINK_WX_QR_APP_ID", "")
	t.Setenv("EASYLINK_WX_QR_APP_SECRET", "")
	t.Setenv("AJO_EASYLINK_ENV", "")
	t.Setenv("SHOP_EASYLINK_CHANNELS", "")
	if config := Load().ShopEasyLink; config.Enabled || len(config.AvailableChannels()) != 0 {
		t.Fatal("shared credentials must not enable checkout without selecting channels")
	}
	t.Setenv("SHOP_EASYLINK_CHANNELS", "WX_H5")

	app := Load()
	wechat := app.ShopEasyLink.Channels["WX_H5"]
	if app.shopEasyLinkChannelError != nil || wechat.MerchantNo != "ajo-shared-merchant" || wechat.AppID != "ajo-shared-wechat-h5" {
		t.Fatal("SmartClub did not use the existing AJO merchant and channel application")
	}
	if app.ShopEasyLink.validate("production") != nil || app.ShopEasyLink.validate("testing") == nil {
		t.Fatal("a production AJO collection channel must only be usable in production")
	}

	t.Setenv("SHOP_EASYLINK_CHANNELS", "WX_H5,TERMINAL")
	if Load().shopEasyLinkChannelError == nil {
		t.Fatal("unsupported payment channels must be rejected")
	}
	t.Setenv("SHOP_EASYLINK_CHANNELS", "WX_H5,WX_QR")
	app = Load()
	if app.ShopEasyLink.validate("production") == nil {
		t.Fatal("a QR channel with only fallback H5 credentials must be rejected")
	}
	t.Setenv("EASYLINK_WX_QR_APP_ID", "ajo-shared-wechat-qr")
	t.Setenv("EASYLINK_WX_QR_APP_SECRET", "example-qr-secret")
	app = Load()
	if err := app.ShopEasyLink.validate("production"); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(app.ShopEasyLink.AvailableChannels(), []string{"WX_H5", "WX_QR"}) {
		t.Fatal("only approved and configured AJO collection channels should be offered")
	}

	t.Setenv("SHOP_EASYLINK_CHANNELS", "WX_H5")
	t.Setenv("AJO_EASYLINK_ENV", "sandbox")
	t.Setenv("AJO_EASYLINK_MCH_NO", "ajo-shared-test-merchant")
	t.Setenv("AJO_EASYLINK_WX_H5_APP_ID", "ajo-shared-test-app")
	t.Setenv("AJO_EASYLINK_WX_H5_APP_SECRET", "")
	if Load().ShopEasyLink.validate("testing") == nil {
		t.Fatal("the sandbox profile must not borrow a production app secret")
	}
	t.Setenv("AJO_EASYLINK_WX_H5_APP_SECRET", "example-sandbox-secret")
	app = Load()
	if err := app.ShopEasyLink.validate("testing"); err != nil {
		t.Fatal(err)
	}
	if app.ShopEasyLink.Channels["WX_H5"].MerchantNo != "ajo-shared-test-merchant" ||
		app.ShopEasyLink.GatewayURL != defaultPaymentGatewayBaseURL("sandbox") ||
		app.PaymentMerchantNo != "ajo-shared-merchant" || app.PaymentGatewayEnv != "production" ||
		app.ShopEasyLink.NotifyURL != "https://test.example.org/api/v1/shop/payments/easylink/notify" {
		t.Fatal("sandbox checkout must use the test merchant and keep the wallet gateway and callback scope")
	}
	t.Setenv("SHOP_EASYLINK_NOTIFY_BASE_URL", "http://test.example.org")
	if Load().ShopEasyLink.validate("testing") == nil {
		t.Fatal("shop callback base must be HTTPS")
	}
}
