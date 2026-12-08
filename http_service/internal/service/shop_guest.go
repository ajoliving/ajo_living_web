// Order-scoped authorization for guest checkout.
package service

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"regexp"

	"gorm.io/gorm"

	"ajoliving_web/http_service/internal/errcode"
	"ajoliving_web/http_service/internal/model"
)

var shopGuestToken = regexp.MustCompile(`^[a-f0-9]{64}$`)

type shopBuyer struct {
	memberID  int64
	guestHash string
}

func guestShopBuyer(token string) shopBuyer {
	if !shopGuestToken.MatchString(token) {
		return shopBuyer{}
	}
	hash := sha256.Sum256([]byte(token))
	return shopBuyer{guestHash: hex.EncodeToString(hash[:])}
}

func (b shopBuyer) scope(query *gorm.DB) *gorm.DB {
	if b.memberID > 0 {
		return query.Where("buyer_id = ?", b.memberID)
	}
	if b.guestHash != "" {
		return query.Where("buyer_id = 0 AND guest_token_hash = ?", b.guestHash)
	}
	return query.Where("1 = 0")
}

func (s *ShopService) PlaceGuestOrder(ctx context.Context, token string, input ShopCheckout) (model.ShopOrder, error) {
	buyer := guestShopBuyer(token)
	if buyer.guestHash == "" {
		return model.ShopOrder{}, errcode.New(errcode.CodeValidationError, "guest order key is required")
	}
	return s.placeOrder(ctx, buyer, input)
}

func (s *ShopService) GuestOrder(ctx context.Context, token, publicID string) (model.ShopOrder, error) {
	return s.loadShopOrder(ctx, guestShopBuyer(token), publicID)
}

func (s *ShopService) GuestPayment(ctx context.Context, token, publicID string) (model.ShopOrder, error) {
	return s.startOrCheckShopPayment(ctx, guestShopBuyer(token), publicID)
}

func (s *ShopService) CancelGuestOrder(ctx context.Context, token, publicID string) (model.ShopOrder, error) {
	return s.updateShopOrder(ctx, false, guestShopBuyer(token), publicID, model.ShopOrderCancelled, "")
}
