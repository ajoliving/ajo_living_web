package service

import (
	"context"
	"errors"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"ajoliving_web/http_service/internal/errcode"
	"ajoliving_web/http_service/internal/model"
)

const (
	shopWalletModule  = "smartclub"
	shopPointsSpend   = "shop_points_spend"
	shopPointsReward  = "shop_points_reward"
	shopPointsReturn  = "shop_points_return"
	shopRewardReverse = "shop_reward_reverse"
)

type ShopLoyalty struct {
	model.ShopLoyaltySettings
	Balance int64 `json:"balance"`
}

func shopLoyaltySettings(tx *gorm.DB) (model.ShopLoyaltySettings, error) {
	var settings model.ShopLoyaltySettings
	err := tx.Take(&settings, 1).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return model.ShopLoyaltySettings{ID: 1, PointsPerHKD: 100, RewardPerHKD: 10}, nil
	}
	return settings, err
}

func (s *ShopService) LoyaltySettings(ctx context.Context) (model.ShopLoyaltySettings, error) {
	return shopLoyaltySettings(s.db.WithContext(ctx))
}

func (s *ShopService) SaveLoyaltySettings(ctx context.Context, settings model.ShopLoyaltySettings) (model.ShopLoyaltySettings, error) {
	settings.ID = 1
	if settings.PointsPerHKD < 1 || settings.PointsPerHKD > 10000 || settings.RewardPerHKD < 0 || settings.RewardPerHKD > 10000 {
		return settings, errcode.New(errcode.CodeValidationError, "invalid shop points rates")
	}
	err := s.db.WithContext(ctx).Clauses(clause.OnConflict{UpdateAll: true}).Create(&settings).Error
	return settings, err
}

func (s *ShopService) Loyalty(ctx context.Context, buyerID int64) (ShopLoyalty, error) {
	settings, err := s.LoyaltySettings(ctx)
	result := ShopLoyalty{ShopLoyaltySettings: settings}
	if err != nil {
		return result, err
	}
	var account model.WalletAccount
	err = s.db.WithContext(ctx).Select("balance").Where("user_id = ?", buyerID).Take(&account).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		err = nil
	}
	result.Balance = account.Balance
	return result, err
}

func (s *ShopService) applyShopPoints(tx *gorm.DB, order *model.ShopOrder, input ShopCheckout, subtotal int64) error {
	if order.BuyerID == 0 {
		if input.PointsUsed != 0 || input.PointsDiscount != nil || input.RewardPoints != nil {
			return errcode.New(errcode.CodeValidationError, "sign in to use AJO points")
		}
		return nil
	}
	settings, err := shopLoyaltySettings(tx)
	if err != nil {
		return err
	}
	if input.PointsUsed > subtotal*settings.PointsPerHKD/100 {
		return shopConflict("shop points amount has changed")
	}
	cents := input.PointsUsed * 100
	discount := cents / settings.PointsPerHKD
	if cents%settings.PointsPerHKD != 0 || (input.PointsDiscount != nil && *input.PointsDiscount != discount) {
		return shopConflict("shop points amount has changed")
	}
	reward := (subtotal - discount) * settings.RewardPerHKD / 100
	if input.RewardPoints != nil && *input.RewardPoints != reward {
		return shopConflict("shop points amount has changed")
	}
	order.PointsUsed, order.PointsDiscount, order.RewardPoints = input.PointsUsed, discount, reward
	order.TotalCents -= discount
	if order.PointsUsed == 0 {
		return nil
	}
	_, err = s.shopWallet().SpendPointsWithTx(tx.Statement.Context, tx, WalletSpendParams{
		UserID: order.BuyerID, Amount: order.PointsUsed, SourceType: shopWalletModule, BizModule: shopWalletModule, ActionType: shopPointsSpend,
		IdempotencyKey: shopPointsSpend + ":" + order.PublicID, Note: order.PublicID,
	})
	return err
}

func (s *ShopService) shopWallet() *WalletService {
	return NewWalletService(&Runtime{DB: s.db, Now: s.now})
}

func (s *ShopService) creditOrderPoints(tx *gorm.DB, order *model.ShopOrder, amount int64, action string) error {
	if amount == 0 {
		return nil
	}
	_, err := s.shopWallet().CreditPointsWithTx(tx.Statement.Context, tx, WalletCreditParams{
		UserID: order.BuyerID, Amount: amount, SourceType: shopWalletModule, BizModule: shopWalletModule, ActionType: action,
		IdempotencyKey: action + ":" + order.PublicID, Note: order.PublicID,
	})
	return err
}

func (s *ShopService) grantShopReward(tx *gorm.DB, order *model.ShopOrder) error {
	if order.PaidAt == nil || order.RewardPoints == 0 || order.RewardGrantedAt != nil || len(order.Refunds) != 0 {
		return nil
	}
	if err := s.creditOrderPoints(tx, order, order.RewardPoints, shopPointsReward); err != nil {
		return err
	}
	grantedAt := s.now().UTC()
	order.RewardGrantedAt = &grantedAt
	return tx.Model(order).Update("reward_granted_at", grantedAt).Error
}

func (s *ShopService) reverseShopReward(tx *gorm.DB, order *model.ShopOrder) error {
	if order.RewardGrantedAt == nil || order.RewardPoints == 0 {
		return nil
	}
	// A settled refund must claw back its reward even if the customer spent it already.
	_, err := s.shopWallet().debitPointsWithTx(tx.Statement.Context, tx, WalletSpendParams{
		UserID: order.BuyerID, Amount: order.RewardPoints, SourceType: shopWalletModule, BizModule: shopWalletModule, ActionType: shopRewardReverse,
		IdempotencyKey: shopRewardReverse + ":" + order.PublicID, Note: order.PublicID,
	}, true)
	return err
}
