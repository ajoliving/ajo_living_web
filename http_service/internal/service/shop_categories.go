// Merchant catalogue classifications and hierarchical browsing.
package service

import (
	"context"
	"strings"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"ajoliving_web/http_service/internal/errcode"
	"ajoliving_web/http_service/internal/model"
	"ajoliving_web/http_service/internal/utils"
)

type ShopCategoryInput struct {
	NameZH              string  `json:"name_zh"`
	NameEN              string  `json:"name_en"`
	ParentID            string  `json:"parent_id"`
	SortOrder           int     `json:"sort_order"`
	SmartClubCategoryID *string `json:"smartclub_category_id"`
}

type ShopCategoryNode struct {
	model.ShopCategory
	ParentPublicID string `json:"parent_id,omitempty"`
}

// shopCatalogueCategories limits the public tree to branches with published products.
func (s *ShopService) shopCatalogueCategories(ctx context.Context, staff bool) ([]model.ShopCategory, []ShopCategoryNode, error) {
	result := []ShopCategoryNode{}
	db := s.db.WithContext(ctx)
	merchants := db.Model(&model.ShopMerchant{}).Select("id").Where("code = ? AND kind = ?", shopMerchantCode, model.ShopMerchantFirstParty)
	var categories []model.ShopCategory
	if err := db.Where("merchant_id IN (?)", merchants).Order("sort_order, id").Find(&categories).Error; err != nil {
		return nil, result, err
	}
	byID := make(map[int64]model.ShopCategory, len(categories))
	for _, category := range categories {
		byID[category.ID] = category
	}
	visible := make(map[int64]bool, len(categories))
	if !staff && len(categories) > 0 {
		var direct []int64
		if err := db.Table("shop_product_categories AS link").Distinct("link.shop_category_id").
			Joins("JOIN shop_products AS product ON product.id = link.shop_product_id").
			Where("product.published = ? AND product.merchant_id IN (?)", true, merchants).
			Pluck("link.shop_category_id", &direct).Error; err != nil {
			return nil, result, err
		}
		for _, id := range direct {
			for id != 0 && !visible[id] {
				visible[id] = true
				category := byID[id]
				if category.ParentID == nil {
					break
				}
				id = *category.ParentID
			}
		}
	}
	for _, category := range categories {
		if !staff && !visible[category.ID] {
			continue
		}
		node := ShopCategoryNode{ShopCategory: category}
		if category.ParentID != nil {
			node.ParentPublicID = byID[*category.ParentID].PublicID
		}
		result = append(result, node)
	}
	return categories, result, nil
}

// shopCategoryBranch includes all descendants for a parent's catalogue filter.
func shopCategoryBranch(categories []model.ShopCategory, publicID string) []int64 {
	children := make(map[int64][]int64, len(categories))
	var root int64
	for _, category := range categories {
		if category.PublicID == publicID {
			root = category.ID
		}
		if category.ParentID != nil {
			children[*category.ParentID] = append(children[*category.ParentID], category.ID)
		}
	}
	if root == 0 {
		return nil
	}
	ids := []int64{root}
	seen := map[int64]bool{root: true}
	for i := 0; i < len(ids); i++ {
		for _, child := range children[ids[i]] {
			if !seen[child] {
				seen[child] = true
				ids = append(ids, child)
			}
		}
	}
	return ids
}

// SaveCategory edits one category and serializes parent changes for the merchant.
func (s *ShopService) SaveCategory(ctx context.Context, publicID string, input ShopCategoryInput) (ShopCategoryNode, error) {
	result := ShopCategoryNode{}
	input.NameZH, input.NameEN = strings.TrimSpace(input.NameZH), strings.TrimSpace(input.NameEN)
	if !shopText(input.NameZH, 80) || (input.NameEN != "" && !shopText(input.NameEN, 80)) ||
		input.SortOrder < 0 || input.SortOrder > 100000 || (input.ParentID != "" && !shopPublicID.MatchString(input.ParentID)) {
		return result, errcode.New(errcode.CodeValidationError, "invalid category fields")
	}
	legacyID, err := cleanShopSourceID(input.SmartClubCategoryID)
	if err != nil {
		return result, err
	}
	err = s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		merchant, err := lockShopMerchant(tx)
		if err != nil {
			return err
		}
		category := model.ShopCategory{PublicID: utils.NewPublicID(), MerchantID: merchant.ID}
		if publicID != "" {
			if err := tx.Where("public_id = ? AND merchant_id = ?", publicID, merchant.ID).Take(&category).Error; err != nil {
				return shopNotFound(err)
			}
		}
		category.ParentID = nil
		if input.ParentID != "" {
			var parent model.ShopCategory
			if err := tx.Where("public_id = ? AND merchant_id = ?", input.ParentID, merchant.ID).Take(&parent).Error; err != nil {
				return shopNotFound(err)
			}
			selectedParentID := parent.ID
			category.ParentID = &selectedParentID
			seen := map[int64]bool{category.ID: true}
			for {
				if seen[parent.ID] {
					return shopConflict("category parent creates a cycle")
				}
				if parent.ParentID == nil {
					break
				}
				seen[parent.ID] = true
				parentID := *parent.ParentID
				parent = model.ShopCategory{}
				if err := tx.Where("id = ? AND merchant_id = ?", parentID, merchant.ID).Take(&parent).Error; err != nil {
					return err
				}
			}
		}
		if legacyID != nil {
			if category.SmartClubCategoryID != nil && *category.SmartClubCategoryID != *legacyID {
				return shopConflict("smartclub category id is already assigned")
			}
			var conflict int64
			if err := tx.Model(&model.ShopCategory{}).Where("smart_club_category_id = ? AND id <> ?", *legacyID, category.ID).Count(&conflict).Error; err != nil {
				return err
			}
			if conflict != 0 {
				return shopConflict("smartclub category id is already assigned")
			}
			category.SmartClubCategoryID = legacyID
		}
		category.NameZH, category.NameEN, category.SortOrder = input.NameZH, input.NameEN, input.SortOrder
		if err := tx.Omit(clause.Associations).Save(&category).Error; err != nil {
			return err
		}
		result = ShopCategoryNode{ShopCategory: category, ParentPublicID: input.ParentID}
		return nil
	})
	return result, err
}

// shopProductCategories resolves assignments within the product's merchant.
func shopProductCategories(tx *gorm.DB, merchantID int64, ids []string) ([]model.ShopCategory, error) {
	categories := []model.ShopCategory{}
	if len(ids) == 0 {
		return categories, nil
	}
	if err := tx.Where("merchant_id = ? AND public_id IN ?", merchantID, ids).Order("sort_order, id").Find(&categories).Error; err != nil {
		return nil, err
	}
	if len(categories) != len(ids) {
		return nil, errcode.New(errcode.CodeValidationError, "invalid product categories")
	}
	return categories, nil
}
