/*
 * 商城好易聯協議。
 * 1. 根據商城訂單及渠道憑據建立簽名請求。
 * 2. 驗證網關回應與異步支付通知的交易資料。
 */
package service

import (
	"context"
	"net/url"
	"strconv"
	"strings"

	"ajoliving_web/http_service/internal/config"
	"ajoliving_web/http_service/internal/errcode"
	"ajoliving_web/http_service/internal/model"
)

const (
	shopEasyLinkUnifyPath = "/api/pay/unifiedOrder"
	shopEasyLinkQueryPath = "/api/pay/query"
	shopEasyLinkClosePath = "/api/pay/close"
)

// 1. shopPaymentChannel checks that current credentials still match the original payment application.
func (s *ShopService) shopPaymentChannel(payment *model.ShopPayment) (config.ShopEasyLinkChannelConfig, error) {
	channel := s.paymentConfig.Channels[payment.Channel]
	if channel.MerchantNo != payment.MerchantNo || channel.AppID != payment.AppID ||
		payment.GatewayURL != s.paymentConfig.GatewayURL || channel.AppSecret == "" {
		return channel, errcode.New(errcode.CodeInternalError, "shop payment application is unavailable")
	}
	return channel, nil
}

// 2. requestShopGateway signs a shop request and validates signed response data.
func (s *ShopService) requestShopGateway(ctx context.Context, path string, payment *model.ShopPayment, fields map[string]any) (map[string]any, error) {
	channel, err := s.shopPaymentChannel(payment)
	if err != nil {
		return nil, err
	}

	payload := map[string]any{
		"mchNo": payment.MerchantNo, "appId": payment.AppID,
		"mchOrderNo": payment.MerchantRef,
		"reqTime":    s.now().UnixMilli(), "version": "1.0", "signType": "MD5",
	}
	for key, value := range fields {
		payload[key] = value
	}
	payload["sign"] = paymentSignPayload(payload, channel.AppSecret)

	response, err := postEasyLinkGateway(ctx, s.paymentClient, payment.GatewayURL, path, payload)
	if err != nil {
		return nil, err
	}
	code, validCode := shopGatewayInt(response["code"])
	data, validData := response["data"].(map[string]any)
	if !validCode || code != 0 || !validData || len(data) == 0 ||
		!paymentVerifySignature(data, paymentStringValue(response["sign"]), channel.AppSecret) {
		return nil, errcode.New(errcode.CodeInternalError, "shop payment gateway response could not be verified")
	}
	return data, nil
}

// 3. createShopGatewayPayment requests payment instructions for a reserved order.
func (s *ShopService) createShopGatewayPayment(ctx context.Context, order model.ShopOrder, expiresIn int64) (map[string]any, error) {
	payment := order.Payment
	fields := map[string]any{
		"wayCode": payment.Channel, "amount": payment.AmountCents, "currency": "HKD",
		"subject": "SmartClub", "body": "SmartClub " + order.PublicID,
		"notifyUrl": s.paymentConfig.NotifyURL, "expiredTime": expiresIn,
	}
	if !strings.HasSuffix(payment.Channel, "_QR") {
		path := "/shop/orders/"
		if order.BuyerID == 0 {
			path = "/shop/guest-orders/"
		}
		fields["returnUrl"] = s.paymentConfig.ReturnBaseURL + path + order.PublicID + "?payment=return"
	}
	if extra := s.paymentConfig.Channels[payment.Channel].ChannelExtra; extra != "" {
		fields["channelExtra"] = extra
	}
	return s.requestShopGateway(ctx, shopEasyLinkUnifyPath, payment, fields)
}

// 4. shopGatewayInt accepts only losslessly parsed gateway integers.
func shopGatewayInt(value any) (int64, bool) {
	number, err := strconv.ParseInt(paymentStringValue(value), 10, 64)
	return number, err == nil
}

// 5. shopGatewayTransaction verifies the immutable transaction fields returned by query or notification.
func shopGatewayTransaction(order model.ShopOrder, data map[string]any) (string, int64, error) {
	payment := order.Payment
	amount, validAmount := shopGatewayInt(data["amount"])
	state, validState := shopGatewayInt(data["state"])
	gatewayRef := paymentStringValue(data["payOrderId"])
	if !payment.Started || payment.AmountCents != order.TotalCents || !validAmount || amount != payment.AmountCents ||
		!validState || state < 0 || state > 6 || paymentStringValue(data["currency"]) != "HKD" ||
		paymentStringValue(data["mchNo"]) != payment.MerchantNo || paymentStringValue(data["appId"]) != payment.AppID ||
		paymentStringValue(data["mchOrderNo"]) != payment.MerchantRef || paymentStringValue(data["wayCode"]) != payment.Channel ||
		!validShopGatewayReference(gatewayRef) || (payment.GatewayRef != nil && *payment.GatewayRef != gatewayRef) {
		return "", 0, errcode.New(errcode.CodeValidationError, "shop payment details do not match the order")
	}
	return gatewayRef, state, nil
}

// 6. validShopGatewayReference validates the gateway's textual transaction identifier.
func validShopGatewayReference(value string) bool {
	return len(value) > 0 && len(value) <= 30 && strings.TrimSpace(value) == value && !strings.ContainsAny(value, "\x00\r\n")
}

// 7. shopGatewayPayData accepts only payment instructions supported by the storefront.
func shopGatewayPayData(typeValue, dataValue any) (string, string, error) {
	content := paymentStringValue(dataValue)
	kind := ""
	if content == "" || len(content) > 8192 {
		return "", "", errcode.New(errcode.CodeInternalError, "shop payment instructions are unavailable")
	}
	switch strings.ToLower(paymentStringValue(typeValue)) {
	case "payurl", "codeimgurl":
		target, err := url.Parse(content)
		if err != nil || target.Scheme != "https" || target.Hostname() == "" || target.User != nil {
			return "", "", errcode.New(errcode.CodeInternalError, "shop payment instructions contain an invalid URL")
		}
		kind = "payUrl"
		if strings.EqualFold(paymentStringValue(typeValue), "codeImgUrl") {
			kind = "codeImgUrl"
		}
	case "codeurl":
		kind = "codeUrl"
		// 7.1 The storefront locally encodes this opaque payment value as a QR code.
	default:
		return "", "", errcode.New(errcode.CodeInternalError, "shop payment instructions are unsupported")
	}
	return kind, content, nil
}
