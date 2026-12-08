// Shop delivery tariff, collection options and order destination snapshots.
package service

import (
	"context"
	"errors"
	"strings"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"ajoliving_web/http_service/internal/config"
	"ajoliving_web/http_service/internal/errcode"
	"ajoliving_web/http_service/internal/model"
)

type ShopFulfilmentOptions struct {
	model.ShopFulfilmentSettings
	SFPickupAvailable bool `json:"sf_pickup_available"`
}

func (s *ShopService) Fulfilment(ctx context.Context) (ShopFulfilmentOptions, error) {
	settings, err := shopFulfilmentSettings(s.db.WithContext(ctx))
	return ShopFulfilmentOptions{ShopFulfilmentSettings: settings, SFPickupAvailable: len(s.SFPickupPoints()) > 0}, err
}

func (s *ShopService) SFPickupPoints() []config.ShopSFPickupPoint {
	if s.sfPickup == nil {
		return []config.ShopSFPickupPoint{}
	}
	return *s.sfPickup.points.Load()
}

func (s *ShopService) SaveFulfilment(ctx context.Context, input model.ShopFulfilmentSettings) (ShopFulfilmentOptions, error) {
	input.ID = 1
	input.StorePickupName = strings.TrimSpace(input.StorePickupName)
	input.StorePickupAddress = strings.TrimSpace(input.StorePickupAddress)
	name, address := input.StorePickupName, input.StorePickupAddress
	if input.DeliveryFeeCents < 0 || input.DeliveryFeeCents > 100000 ||
		input.FreeShippingMinCents < 0 || input.FreeShippingMinCents > 10000000 ||
		(input.DeliveryFeeCents > 0 && input.FreeShippingMinCents == 0) ||
		(name != "" || address != "") && (!shopText(name, 160) || !shopText(address, 300)) {
		return ShopFulfilmentOptions{}, errcode.New(errcode.CodeValidationError, "invalid fulfilment settings")
	}
	err := s.db.WithContext(ctx).Clauses(clause.OnConflict{UpdateAll: true}).Create(&input).Error
	return ShopFulfilmentOptions{ShopFulfilmentSettings: input, SFPickupAvailable: len(s.SFPickupPoints()) > 0}, err
}

func shopFulfilmentSettings(tx *gorm.DB) (model.ShopFulfilmentSettings, error) {
	var settings model.ShopFulfilmentSettings
	err := tx.Take(&settings, 1).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return settings, nil
	}
	return settings, err
}

func (s *ShopService) resolveShopFulfilment(settings model.ShopFulfilmentSettings, order *model.ShopOrder, input ShopCheckout) error {
	switch order.Fulfilment {
	case model.ShopStorePickup:
		if settings.StorePickupAddress == "" {
			return shopConflict("shop pickup is unavailable")
		}
		order.Address, order.PickupName = settings.StorePickupAddress, settings.StorePickupName
	case model.ShopSFPickup:
		for _, point := range s.SFPickupPoints() {
			if point.Code == input.PickupCode {
				order.PickupCode, order.PickupName, order.PickupNameEN = point.Code, point.NameZH, point.NameEN
				order.Address = point.AddressZH
				break
			}
		}
		if order.PickupCode == "" {
			return shopConflict("sf pickup point is unavailable")
		}
	}
	if order.Fulfilment != model.ShopStorePickup && order.TotalCents < settings.FreeShippingMinCents {
		order.ShippingFeeCents = settings.DeliveryFeeCents
	}
	if (input.ShippingFeeCents != nil && *input.ShippingFeeCents != order.ShippingFeeCents) ||
		(input.ShippingFeeCents == nil && order.ShippingFeeCents != 0) {
		return shopConflict("shipping fee has changed")
	}
	order.TotalCents += order.ShippingFeeCents
	return nil
}
