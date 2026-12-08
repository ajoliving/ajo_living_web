// Atomic catalogue import from an approved SmartClub online-warehouse snapshot.
package service

import (
	"context"
	"errors"
	"fmt"
	"slices"

	"gorm.io/gorm"

	"ajoliving_web/http_service/internal/model"
)

type ShopAssetSnapshot struct {
	Source      string              `json:"source"`
	WarehouseID string              `json:"warehouse_id"`
	Categories  []ShopAssetCategory `json:"categories"`
	Products    []ShopAssetProduct  `json:"products"`
}

type ShopAssetCategory struct {
	SourceID       string `json:"source_category_id"`
	ParentSourceID string `json:"parent_source_category_id"`
	NameZH         string `json:"name_zh"`
	NameEN         string `json:"name_en"`
	SortOrder      int    `json:"sort_order"`
}

type ShopAssetProduct struct {
	SourceID          string           `json:"source_product_id"`
	CategorySourceIDs []string         `json:"category_source_ids"`
	Product           ShopProductInput `json:"product"`
}

type ShopAssetImportResult struct {
	CategoriesCreated int `json:"categories_created"`
	CategoriesFound   int `json:"categories_already_present"`
	ProductsCreated   int `json:"products_created"`
	ProductsFound     int `json:"products_already_present"`
	VariantsCreated   int `json:"variants_created"`
}

// ImportShopAssets creates the catalogue in one transaction without overwriting live stock on a replay.
func (s *ShopService) ImportShopAssets(ctx context.Context, snapshot ShopAssetSnapshot) (ShopAssetImportResult, error) {
	var result ShopAssetImportResult
	if snapshot.Source != "smartclub" || snapshot.WarehouseID != "1" || len(snapshot.Products) == 0 {
		return result, errors.New("expected a SmartClub asset snapshot for warehouse 1")
	}
	categories, err := orderShopAssetCategories(snapshot.Categories)
	if err != nil {
		return result, err
	}
	products := make(map[string]bool, len(snapshot.Products))
	variants := make(map[string]bool)
	prepared := slices.Clone(snapshot.Products)
	for i := range prepared {
		row := &prepared[i]
		if !smartClubProductID.MatchString(row.SourceID) || products[row.SourceID] {
			return result, fmt.Errorf("invalid or repeated source product ID at record %d", i+1)
		}
		products[row.SourceID] = true
		product := &row.Product
		if product.SmartClubProductID != nil || product.CategoryIDs != nil || product.Revision != 0 ||
			product.Stock != 0 || product.Variants == nil || len(*product.Variants) == 0 {
			return result, fmt.Errorf("product %s requires source variant stock and classification references", row.SourceID)
		}
		product.SKU = "SC-P-" + row.SourceID
		product.SmartClubProductID = &row.SourceID
		options := slices.Clone(*product.Variants)
		product.Variants = &options
		for j := range *product.Variants {
			variant := &(*product.Variants)[j]
			if variant.ID != "" || variant.SmartClubVariantID == nil || !smartClubProductID.MatchString(*variant.SmartClubVariantID) ||
				variants[*variant.SmartClubVariantID] {
				return result, fmt.Errorf("product %s has a missing or repeated source variant ID", row.SourceID)
			}
			variants[*variant.SmartClubVariantID] = true
			variant.SKU = "SC-V-" + *variant.SmartClubVariantID
		}
	}
	err = s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		merchant, err := lockShopMerchant(tx)
		if err != nil {
			return err
		}
		writer := NewShopService(tx)
		categoryIDs := make(map[string]string, len(categories))
		for _, category := range categories {
			var found model.ShopCategory
			lookup := tx.Where("smart_club_category_id = ?", category.SourceID).Limit(1).Find(&found)
			switch {
			case lookup.Error != nil:
				return lookup.Error
			case lookup.RowsAffected == 0:
				input := ShopCategoryInput{
					NameZH: category.NameZH, NameEN: category.NameEN, ParentID: categoryIDs[category.ParentSourceID],
					SortOrder: category.SortOrder, SmartClubCategoryID: &category.SourceID,
				}
				saved, err := writer.SaveCategory(ctx, "", input)
				if err != nil {
					return fmt.Errorf("category %s: %w", category.SourceID, err)
				}
				categoryIDs[category.SourceID] = saved.PublicID
				result.CategoriesCreated++
			case found.MerchantID != merchant.ID:
				return fmt.Errorf("category %s belongs to another merchant", category.SourceID)
			default:
				categoryIDs[category.SourceID] = found.PublicID
				result.CategoriesFound++
			}
		}
		for _, row := range prepared {
			input := row.Product
			ids := make([]string, 0, len(row.CategorySourceIDs))
			for _, sourceID := range row.CategorySourceIDs {
				if categoryIDs[sourceID] == "" {
					return fmt.Errorf("product %s refers to a category outside the snapshot", row.SourceID)
				}
				ids = append(ids, categoryIDs[sourceID])
			}
			input.CategoryIDs = &ids
			if err := input.normalize(); err != nil {
				return fmt.Errorf("product %s: %w", row.SourceID, err)
			}
			var found model.ShopProduct
			lookup := tx.Preload("Variants").Where("smart_club_product_id = ?", row.SourceID).Limit(1).Find(&found)
			switch {
			case lookup.Error != nil:
				return lookup.Error
			case lookup.RowsAffected == 0:
				if _, err := writer.SaveProduct(ctx, "", input); err != nil {
					return fmt.Errorf("product %s: %w", row.SourceID, err)
				}
				result.ProductsCreated++
				result.VariantsCreated += len(*input.Variants)
			default:
				if found.MerchantID != merchant.ID || found.SKU != input.SKU {
					return fmt.Errorf("source product %s already has a different AJO assignment", row.SourceID)
				}
				existing := make(map[string]string, len(found.Variants))
				for _, variant := range found.Variants {
					if variant.SmartClubVariantID != nil {
						existing[*variant.SmartClubVariantID] = variant.SKU
					}
				}
				for _, variant := range *input.Variants {
					if existing[*variant.SmartClubVariantID] != variant.SKU {
						return fmt.Errorf("source product %s already exists with a different variant assignment", row.SourceID)
					}
				}
				result.ProductsFound++
			}
		}
		return nil
	})
	if err != nil {
		return ShopAssetImportResult{}, err
	}
	return result, nil
}

// orderShopAssetCategories validates the source tree and places each parent ahead of its children.
func orderShopAssetCategories(input []ShopAssetCategory) ([]ShopAssetCategory, error) {
	byID := make(map[string]ShopAssetCategory, len(input))
	for i, category := range input {
		if !smartClubProductID.MatchString(category.SourceID) || byID[category.SourceID].SourceID != "" {
			return nil, fmt.Errorf("invalid or repeated source category ID at record %d", i+1)
		}
		byID[category.SourceID] = category
	}
	visiting := make(map[string]bool, len(input))
	ordered := make([]ShopAssetCategory, 0, len(input))
	var visit func(string) error
	visit = func(id string) error {
		if done, seen := visiting[id]; seen {
			if !done {
				return fmt.Errorf("category parent cycle at source category %s", id)
			}
			return nil
		}
		category, ok := byID[id]
		if !ok {
			return fmt.Errorf("source category %s is missing from the snapshot", id)
		}
		visiting[id] = false
		if category.ParentSourceID != "" {
			if err := visit(category.ParentSourceID); err != nil {
				return err
			}
		}
		visiting[id] = true
		ordered = append(ordered, category)
		return nil
	}
	for _, category := range input {
		if err := visit(category.SourceID); err != nil {
			return nil, err
		}
	}
	return ordered, nil
}
