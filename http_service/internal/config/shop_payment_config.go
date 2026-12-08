/*
 * 商城好易聯設定。
 * 1. 依商城的啟用名單讀取 AJO 好易聯商戶和應用。
 * 2. 驗證支付環境及商城公開網址。
 */
package config

import (
	"encoding/json"
	"fmt"
	"net/url"
	"os"
	"slices"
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

// loadShopEasyLink selects the AJO collection channels enabled for SmartClub.
func loadShopEasyLink(app *Config) (ShopEasyLinkConfig, error) {
	enabledChannels := strings.TrimSpace(os.Getenv("SHOP_EASYLINK_CHANNELS"))
	returnOrigin := strings.TrimRight(strings.TrimSpace(getEnv("SHOP_EASYLINK_RETURN_BASE_URL", app.AppPublicBaseURL)), "/")
	notifyOrigin := strings.TrimRight(strings.TrimSpace(getEnv("SHOP_EASYLINK_NOTIFY_BASE_URL", app.AppAPIPublicBaseURL)), "/")
	cfg := ShopEasyLinkConfig{
		Enabled:       enabledChannels != "",
		NotifyURL:     notifyOrigin + "/api/v1/shop/payments/easylink/notify",
		ReturnBaseURL: returnOrigin,
		Timeout:       time.Duration(getIntEnv("SHOP_EASYLINK_TIMEOUT_MS", 15000)) * time.Millisecond,
		Expiry:        time.Duration(getIntEnv("SHOP_EASYLINK_EXPIRED_SECONDS", 900)) * time.Second,
	}
	if !cfg.Enabled {
		return cfg, nil
	}

	cfg.Channels = make(map[string]ShopEasyLinkChannelConfig)
	separateEnvironment := strings.TrimSpace(os.Getenv("AJO_EASYLINK_ENV"))
	cfg.Environment = strings.ToLower(firstConfigValue(separateEnvironment, getEnv("EASYLINK_ENV", "sandbox")))
	cfg.GatewayURL = defaultPaymentGatewayBaseURL(cfg.Environment)
	merchant := strings.TrimSpace(app.PaymentMerchantNo)
	if separateEnvironment != "" {
		merchant = strings.TrimSpace(os.Getenv("AJO_EASYLINK_MCH_NO"))
	} else if strings.TrimRight(strings.TrimSpace(app.PaymentGatewayBaseURL), "/") != cfg.GatewayURL {
		return cfg, fmt.Errorf("AJO EasyLink gateway URL does not match EASYLINK_ENV")
	}
	for _, name := range strings.Split(enabledChannels, ",") {
		name = strings.ToUpper(strings.TrimSpace(name))
		if !slices.Contains(shopEasyLinkChannels[:], name) {
			return cfg, fmt.Errorf("SHOP_EASYLINK_CHANNELS contains an unsupported channel")
		}
		if _, exists := cfg.Channels[name]; exists {
			return cfg, fmt.Errorf("SHOP_EASYLINK_CHANNELS repeats %s", name)
		}
		channel := app.PaymentChannelConfigs[name]
		if separateEnvironment != "" {
			prefix := "AJO_EASYLINK_" + name
			channel = PaymentChannelConfig{
				AppID:        strings.TrimSpace(os.Getenv(prefix + "_APP_ID")),
				AppSecret:    strings.TrimSpace(os.Getenv(prefix + "_APP_SECRET")),
				ChannelExtra: strings.TrimSpace(os.Getenv(prefix + "_CHANNEL_EXTRA")),
			}
		} else if name == "WX_QR" || name == "ALI_QR" {
			// The AJO merchant uses dedicated QR applications. The wallet's H5 fallback
			// must not supply credentials for these SmartClub channels.
			channel.AppID = strings.TrimSpace(os.Getenv("EASYLINK_" + name + "_APP_ID"))
			channel.AppSecret = strings.TrimSpace(os.Getenv("EASYLINK_" + name + "_APP_SECRET"))
		}
		cfg.Channels[name] = ShopEasyLinkChannelConfig{MerchantNo: merchant, PaymentChannelConfig: channel}
	}
	return cfg, nil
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
		return fmt.Errorf("EASYLINK_ENV or AJO_EASYLINK_ENV must be sandbox or production")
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
