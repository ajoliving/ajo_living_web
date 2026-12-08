/*
 * 商城好易聯設定測試。
 * 1. 驗證商城渠道獨立讀取憑據並自行設定回調。
 * 2. 驗證渠道資料不完整或環境不匹配時拒絕啟用。
 */
package config

import (
	"slices"
	"testing"
)

// 1. TestShopEasyLinkConfiguration verifies the opt-in and source boundaries.
func TestShopEasyLinkConfiguration(t *testing.T) {
	for _, channel := range shopEasyLinkChannels {
		for _, suffix := range []string{"_MCH_NO", "_APP_ID", "_APP_SECRET", "_CHANNEL_EXTRA"} {
			t.Setenv("SHOP_EASYLINK_"+channel+suffix, "")
		}
	}
	t.Setenv("EASYLINK_MCH_NO", "wallet-merchant")
	t.Setenv("EASYLINK_H5_APP_ID", "wallet-app")
	t.Setenv("EASYLINK_H5_APP_SECRET", "sample-not-a-secret")
	t.Setenv("SHOP_EASYLINK_NOTIFY_BASE_URL", "")
	t.Setenv("SHOP_EASYLINK_RETURN_BASE_URL", "")
	t.Setenv("SHOP_EASYLINK_TIMEOUT_MS", "")
	t.Setenv("SHOP_EASYLINK_EXPIRED_SECONDS", "")
	t.Setenv("SHOP_EASYLINK_ENV", "")
	t.Setenv("SHOP_EASYLINK_ENABLED", "")

	read := func() ShopEasyLinkConfig {
		return loadShopEasyLink("https://web.example.org", "https://api.example.org/")
	}
	cfg := read()
	if cfg.Enabled || len(cfg.AvailableChannels()) != 0 || cfg.validate("development") != nil {
		t.Fatal("shop payment should be disabled by default")
	}

	t.Setenv("SHOP_EASYLINK_ENABLED", "true")
	if err := read().validate("test"); err == nil {
		t.Fatal("wallet credentials must not enable shop payment")
	}
	t.Setenv("SHOP_EASYLINK_WX_H5_MCH_NO", "shop-wechat")
	t.Setenv("SHOP_EASYLINK_WX_H5_APP_ID", "wechat-app")
	t.Setenv("SHOP_EASYLINK_WX_H5_APP_SECRET", "sample-wechat")
	t.Setenv("SHOP_EASYLINK_ALI_QR_MCH_NO", "shop-alipay")
	if err := read().validate("test"); err == nil {
		t.Fatal("partially configured shop channel must be rejected")
	}
	t.Setenv("SHOP_EASYLINK_ALI_QR_APP_ID", "alipay-app")
	t.Setenv("SHOP_EASYLINK_ALI_QR_APP_SECRET", "sample-alipay")
	cfg = read()
	if err := cfg.validate("test"); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(cfg.AvailableChannels(), []string{"WX_H5", "ALI_QR"}) ||
		cfg.NotifyURL != "https://api.example.org/api/v1/shop/payments/easylink/notify" ||
		cfg.ReturnBaseURL != "https://web.example.org" ||
		cfg.GatewayURL != "https://ts-api-pay.gnete.com.hk" ||
		cfg.Channels["WX_H5"].MerchantNo == cfg.Channels["ALI_QR"].MerchantNo {
		t.Fatal("shop channel or URL configuration did not preserve scope")
	}

	t.Setenv("SHOP_EASYLINK_ENV", "production")
	if err := read().validate("staging"); err == nil {
		t.Fatal("non-production shop cannot use the production gateway")
	}
	t.Setenv("SHOP_EASYLINK_ENV", "staging")
	if err := read().validate("staging"); err == nil {
		t.Fatal("an unknown shop gateway environment must not silently select sandbox")
	}
	t.Setenv("SHOP_EASYLINK_ENV", "sandbox")
	t.Setenv("SHOP_EASYLINK_NOTIFY_BASE_URL", "http://localhost:8080")
	if err := read().validate("test"); err == nil {
		t.Fatal("shop callback base must be HTTPS")
	}
}
