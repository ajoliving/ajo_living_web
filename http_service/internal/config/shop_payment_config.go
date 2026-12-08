/*
 * 商城好易聯設定。
 * 1. 獨立讀取每個支付渠道的商戶及應用憑據。
 * 2. 驗證支付環境及商城公開網址。
 */
package config

import (
	"encoding/json"
	"fmt"
	"net/url"
	"os"
	"strings"
	"time"
)

var shopEasyLinkChannels = [...]string{"WX_H5", "WX_QR", "ALI_H5", "ALI_QR", "YSF_QR"}

type ShopEasyLinkChannelConfig struct {
	MerchantNo string
	PaymentChannelConfig
}

type ShopEasyLinkConfig struct {
	Enabled       bool
	Environment   string
	GatewayURL    string
	NotifyURL     string
	ReturnBaseURL string
	Timeout       time.Duration
	Expiry        time.Duration
	Channels      map[string]ShopEasyLinkChannelConfig
}

// 1. loadShopEasyLink reads only SHOP_EASYLINK settings and same-surface app origins.
func loadShopEasyLink(webOrigin, apiOrigin string) ShopEasyLinkConfig {
	returnOrigin := strings.TrimRight(strings.TrimSpace(getEnv("SHOP_EASYLINK_RETURN_BASE_URL", webOrigin)), "/")
	notifyOrigin := strings.TrimRight(strings.TrimSpace(getEnv("SHOP_EASYLINK_NOTIFY_BASE_URL", apiOrigin)), "/")

	cfg := ShopEasyLinkConfig{
		Enabled:       getBoolEnv("SHOP_EASYLINK_ENABLED", false),
		Environment:   strings.ToLower(strings.TrimSpace(getEnv("SHOP_EASYLINK_ENV", "sandbox"))),
		NotifyURL:     notifyOrigin + "/api/v1/shop/payments/easylink/notify",
		ReturnBaseURL: returnOrigin,
		Timeout:       time.Duration(getIntEnv("SHOP_EASYLINK_TIMEOUT_MS", 15000)) * time.Millisecond,
		Expiry:        time.Duration(getIntEnv("SHOP_EASYLINK_EXPIRED_SECONDS", 900)) * time.Second,
		Channels:      make(map[string]ShopEasyLinkChannelConfig),
	}
	cfg.GatewayURL = defaultPaymentGatewayBaseURL(cfg.Environment)

	for _, name := range shopEasyLinkChannels {
		prefix := "SHOP_EASYLINK_" + name
		channel := ShopEasyLinkChannelConfig{
			MerchantNo: strings.TrimSpace(os.Getenv(prefix + "_MCH_NO")),
			PaymentChannelConfig: PaymentChannelConfig{
				AppID:        strings.TrimSpace(os.Getenv(prefix + "_APP_ID")),
				AppSecret:    strings.TrimSpace(os.Getenv(prefix + "_APP_SECRET")),
				ChannelExtra: strings.TrimSpace(os.Getenv(prefix + "_CHANNEL_EXTRA")),
			},
		}
		if channel.MerchantNo != "" || channel.AppID != "" || channel.AppSecret != "" || channel.ChannelExtra != "" {
			cfg.Channels[name] = channel
		}
	}
	return cfg
}

// 2. AvailableChannels lists the configured checkout channels in display order.
func (c ShopEasyLinkConfig) AvailableChannels() []string {
	channels := make([]string, 0, len(c.Channels))
	if c.Enabled {
		for _, name := range shopEasyLinkChannels {
			channel := c.Channels[name]
			if channel.MerchantNo != "" && channel.AppID != "" && channel.AppSecret != "" {
				channels = append(channels, name)
			}
		}
	}
	return channels
}

// 3. validate checks the configuration before enabling checkout.
func (c ShopEasyLinkConfig) validate(appEnv string) error {
	if !c.Enabled {
		return nil
	}
	if c.Environment != "sandbox" && c.Environment != "production" {
		return fmt.Errorf("SHOP_EASYLINK_ENV must be sandbox or production")
	}
	gatewayProduction := c.GatewayURL == defaultPaymentGatewayBaseURL("production")
	if gatewayProduction && !strings.EqualFold(appEnv, "production") && !strings.EqualFold(appEnv, "prod") {
		return fmt.Errorf("production shop EasyLink requires a production application")
	}
	if len(c.AvailableChannels()) == 0 || len(c.AvailableChannels()) != len(c.Channels) {
		return fmt.Errorf("shop EasyLink requires complete credentials for each configured channel")
	}
	for _, name := range c.AvailableChannels() {
		channel := c.Channels[name]
		if len(channel.MerchantNo) > 30 || len(channel.AppID) > 24 {
			return fmt.Errorf("shop EasyLink merchant or application exceeds the limit for %s", name)
		}
		if channel.ChannelExtra != "" {
			var channelExtra map[string]any
			if len(channel.ChannelExtra) > 256 || json.Unmarshal([]byte(channel.ChannelExtra), &channelExtra) != nil || channelExtra == nil {
				return fmt.Errorf("invalid shop EasyLink channel extra for %s", name)
			}
		}
	}
	notify, err := url.Parse(c.NotifyURL)
	if err != nil || !isShopHTTPSURL(notify) || notify.Path != "/api/v1/shop/payments/easylink/notify" || len(c.NotifyURL) > 256 {
		return fmt.Errorf("shop EasyLink requires a public HTTPS API origin")
	}
	back, err := url.Parse(c.ReturnBaseURL)
	if err != nil || !isShopHTTPSURL(back) || back.Path != "" || len(c.ReturnBaseURL)+len("/shop/guest-orders/?payment=return")+26 > 256 {
		return fmt.Errorf("shop EasyLink requires a public HTTPS web origin")
	}
	if c.Timeout < time.Second || c.Timeout > time.Minute || c.Expiry < time.Minute || c.Expiry > time.Hour || c.Expiry <= c.Timeout {
		return fmt.Errorf("invalid shop EasyLink timeout or expiry")
	}
	return nil
}

// 4. isShopHTTPSURL checks a configured HTTPS URL without credentials or parameters.
func isShopHTTPSURL(value *url.URL) bool {
	return value.Scheme == "https" && value.Hostname() != "" && value.User == nil &&
		value.RawQuery == "" && !value.ForceQuery && value.Fragment == ""
}
