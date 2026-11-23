// Shop catalogue and transactional order fulfilment.
package service

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"ajoliving_web/http_service/internal/errcode"
	"ajoliving_web/http_service/internal/model"
	"ajoliving_web/http_service/internal/utils"
)

const shopMerchantCode = "ajo"
const shopPageSize = 24

var (
	shopSKU        = regexp.MustCompile(`^[A-Z0-9][A-Z0-9._-]{0,63}$`)
	shopRequestKey = regexp.MustCompile(`^[A-Za-z0-9_-]{16,64}$`)
	shopPhone      = regexp.MustCompile(`^(\+852)?[0-9]{8}$`)
)

type ShopService struct{ db *gorm.DB }

func NewShopService(db *gorm.DB) *ShopService { return &ShopService{db: db} }

type ShopPage[T any] struct {
	Items []T   `json:"items"`
	Total int64 `json:"total"`
}

type ShopCategory struct {
	CategoryZH string `json:"category_zh"`
	CategoryEN string `json:"category_en"`
}

type ShopCatalogue struct {
	ShopPage[model.ShopProduct]
	Categories []ShopCategory `json:"categories"`
}

type ShopProductInput struct {
	SKU           string `json:"sku"`
	NameZH        string `json:"name_zh"`
	NameEN        string `json:"name_en"`
	CategoryZH    string `json:"category_zh"`
	CategoryEN    string `json:"category_en"`
	DescriptionZH string `json:"description_zh"`
	DescriptionEN string `json:"description_en"`
	ImageURL      string `json:"image_url"`
	PriceCents    int64  `json:"price_cents"`
	Stock         int    `json:"stock"`
	Published     bool   `json:"published"`
	Revision      int64  `json:"revision"`
}

type ShopCheckoutItem struct {
	ProductID      string `json:"product_id"`
	Quantity       int    `json:"quantity"`
	UnitPriceCents int64  `json:"unit_price_cents"`
}

type ShopCheckout struct {
	RequestKey string             `json:"request_key"`
	Recipient  string             `json:"recipient"`
	Phone      string             `json:"phone"`
	Address    string             `json:"address"`
	Items      []ShopCheckoutItem `json:"items"`
}

func shopPageOffset(page int) int {
	if page < 1 || page > 10000 {
		page = 1
	}
	return (page - 1) * shopPageSize
}

func (s *ShopService) products(ctx context.Context) *gorm.DB {
	merchants := s.db.Model(&model.ShopMerchant{}).Select("id").Where("kind = ?", model.ShopMerchantFirstParty)
	return s.db.WithContext(ctx).Model(&model.ShopProduct{}).Where("merchant_id IN (?)", merchants)
}

func (s *ShopService) Catalogue(ctx context.Context, staff bool, search, category string, page int) (ShopCatalogue, error) {
	result := ShopCatalogue{
		ShopPage:   ShopPage[model.ShopProduct]{Items: []model.ShopProduct{}},
		Categories: []ShopCategory{},
	}
	query := s.products(ctx)
	if !staff {
		query = query.Where("published = ?", true)
		if err := s.products(ctx).Where("published = ?", true).
			Distinct("category_zh", "category_en").Order("category_en, category_zh").Find(&result.Categories).Error; err != nil {
			return result, err
		}
	}
	if category != "" {
		query = query.Where("category_en = ?", category)
	}
	if search = strings.TrimSpace(search); search != "" {
		if utf8.RuneCountInString(search) > 120 {
			return result, errcode.New(errcode.CodeValidationError, "search is too long")
		}
		pattern := "%" + strings.NewReplacer("!", "!!", "%", "!%", "_", "!_").Replace(strings.ToLower(search)) + "%"
		query = query.Where("(LOWER(name_zh) LIKE ? ESCAPE '!' OR LOWER(name_en) LIKE ? ESCAPE '!' OR LOWER(sku) LIKE ? ESCAPE '!')", pattern, pattern, pattern)
	}
	if err := query.Count(&result.Total).Error; err != nil {
		return result, err
	}
	err := query.Order("id DESC").Offset(shopPageOffset(page)).Limit(shopPageSize).Find(&result.Items).Error
	return result, err
}

func (s *ShopService) Product(ctx context.Context, publicID string) (model.ShopProduct, error) {
	var product model.ShopProduct
	err := s.products(ctx).Where("public_id = ? AND published = ?", publicID, true).Take(&product).Error
	return product, shopNotFound(err)
}

func (s *ShopService) SaveProduct(ctx context.Context, publicID string, input ShopProductInput) (model.ShopProduct, error) {
	product := model.ShopProduct{}
	if err := input.normalize(); err != nil {
		return product, err
	}
	db := s.db.WithContext(ctx)
	if publicID == "" {
		err := db.Transaction(func(tx *gorm.DB) error {
			merchant := model.ShopMerchant{Code: shopMerchantCode, Name: "AJO Living", Kind: model.ShopMerchantFirstParty}
			if err := tx.Clauses(clause.OnConflict{Columns: []clause.Column{{Name: "code"}}, DoNothing: true}).Create(&merchant).Error; err != nil {
				return err
			}
			if err := tx.Where("code = ? AND kind = ?", shopMerchantCode, model.ShopMerchantFirstParty).Take(&merchant).Error; err != nil {
				return err
			}
			product = model.ShopProduct{
				PublicID: utils.NewPublicID(), MerchantID: merchant.ID, SKU: input.SKU,
				NameZH: input.NameZH, NameEN: input.NameEN, CategoryZH: input.CategoryZH, CategoryEN: input.CategoryEN,
				DescriptionZH: input.DescriptionZH, DescriptionEN: input.DescriptionEN, ImageURL: input.ImageURL,
				PriceCents: input.PriceCents, Stock: input.Stock, Published: input.Published, Revision: 1,
			}
			res := tx.Clauses(clause.OnConflict{Columns: []clause.Column{{Name: "merchant_id"}, {Name: "sku"}}, DoNothing: true}).Create(&product)
			if res.Error == nil && res.RowsAffected == 0 {
				return shopConflict("sku already exists")
			}
			return res.Error
		})
		return product, err
	}

	// A checkout or another editor may have changed the stock since this form was opened.
	if input.Revision < 1 {
		return product, errcode.New(errcode.CodeValidationError, "product revision is required")
	}
	err := db.Transaction(func(tx *gorm.DB) error {
		merchant := tx.Model(&model.ShopMerchant{}).Select("id").Where("code = ? AND kind = ?", shopMerchantCode, model.ShopMerchantFirstParty)
		query := tx.Model(&model.ShopProduct{}).Where("public_id = ? AND merchant_id IN (?)", publicID, merchant)
		if err := query.Session(&gorm.Session{}).Take(&product).Error; err != nil {
			return shopNotFound(err)
		}
		if product.SKU != input.SKU {
			return errcode.New(errcode.CodeValidationError, "sku cannot be edited")
		}
		res := query.Where("revision = ?", input.Revision).Updates(map[string]any{
			"name_zh": input.NameZH, "name_en": input.NameEN,
			"category_zh": input.CategoryZH, "category_en": input.CategoryEN,
			"description_zh": input.DescriptionZH, "description_en": input.DescriptionEN,
			"image_url": input.ImageURL, "price_cents": input.PriceCents,
			"stock": input.Stock, "published": input.Published, "revision": gorm.Expr("revision + 1"),
		})
		if res.Error == nil && res.RowsAffected == 0 {
			return shopConflict("product has changed")
		}
		if res.Error != nil {
			return res.Error
		}
		return tx.Take(&product, product.ID).Error
	})
	return product, err
}

func (input *ShopProductInput) normalize() error {
	input.SKU = strings.ToUpper(strings.TrimSpace(input.SKU))
	input.NameZH, input.NameEN = strings.TrimSpace(input.NameZH), strings.TrimSpace(input.NameEN)
	input.CategoryZH, input.CategoryEN = strings.TrimSpace(input.CategoryZH), strings.TrimSpace(input.CategoryEN)
	input.DescriptionZH, input.DescriptionEN = strings.TrimSpace(input.DescriptionZH), strings.TrimSpace(input.DescriptionEN)
	input.ImageURL = strings.TrimSpace(input.ImageURL)
	if !shopSKU.MatchString(input.SKU) || !shopText(input.NameZH, 160) || !shopText(input.NameEN, 160) ||
		!shopText(input.CategoryZH, 80) || !shopText(input.CategoryEN, 80) ||
		!shopDescription(input.DescriptionZH) || !shopDescription(input.DescriptionEN) ||
		input.PriceCents < 1 || input.PriceCents > 10000000 || input.Stock < 0 || input.Stock > 1000000 {
		return errcode.New(errcode.CodeValidationError, "invalid product fields")
	}
	if input.ImageURL != "" {
		u, err := url.Parse(input.ImageURL)
		if err != nil || u.Scheme != "https" || u.Hostname() == "" || u.User != nil || len(input.ImageURL) > 512 {
			return errcode.New(errcode.CodeValidationError, "image must be a valid HTTPS URL")
		}
	}
	return nil
}

func shopText(value string, max int) bool {
	return value != "" && utf8.RuneCountInString(value) <= max && !strings.ContainsAny(value, "\x00\r\n")
}

func shopDescription(value string) bool {
	return utf8.RuneCountInString(value) <= 4000 && !strings.ContainsRune(value, 0)
}

func shopNotFound(err error) error {
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return errcode.New(errcode.CodeNotFound, "shop resource not found")
	}
	return err
}

func shopConflict(message string) error {
	return errcode.New(errcode.CodeShopConflict, message)
}

func (input *ShopCheckout) normalize() (string, error) {
	input.Recipient = strings.TrimSpace(input.Recipient)
	input.Address = strings.TrimSpace(input.Address)
	input.Phone = strings.NewReplacer(" ", "", "-", "").Replace(strings.TrimSpace(input.Phone))
	if !shopRequestKey.MatchString(input.RequestKey) || !shopText(input.Recipient, 80) ||
		!shopText(input.Address, 300) || !shopPhone.MatchString(input.Phone) ||
		len(input.Items) == 0 || len(input.Items) > 24 {
		return "", errcode.New(errcode.CodeValidationError, "invalid checkout details")
	}
	input.Phone = "+852" + strings.TrimPrefix(input.Phone, "+852")
	input.Items = slices.Clone(input.Items)
	slices.SortFunc(input.Items, func(a, b ShopCheckoutItem) int { return strings.Compare(a.ProductID, b.ProductID) })
	for index, item := range input.Items {
		if len(item.ProductID) != 26 || item.Quantity < 1 || item.Quantity > 99 ||
			item.UnitPriceCents < 1 || (index > 0 && input.Items[index-1].ProductID == item.ProductID) {
			return "", errcode.New(errcode.CodeValidationError, "invalid checkout item")
		}
	}
	body, err := json.Marshal(input)
	if err != nil {
		return "", err
	}
	hash := sha256.Sum256(body)
	return hex.EncodeToString(hash[:]), nil
}
