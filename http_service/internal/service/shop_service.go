// Shop catalogue and transactional order fulfilment.
package service

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"ajoliving_web/http_service/internal/config"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"ajoliving_web/http_service/internal/errcode"
	"ajoliving_web/http_service/internal/model"
	"ajoliving_web/http_service/internal/utils"
)

const shopMerchantCode = "ajo"
const shopPageSize = 24

var (
	shopSKU            = regexp.MustCompile(`^[A-Z0-9][A-Z0-9._-]{0,63}$`)
	shopRequestKey     = regexp.MustCompile(`^[A-Za-z0-9_-]{16,64}$`)
	shopPhone          = regexp.MustCompile(`^(\+852)?[0-9]{8}$`)
	shopPublicID       = regexp.MustCompile(`^[0-9A-HJKMNP-TV-Z]{26}$`)
	smartClubProductID = regexp.MustCompile(`^[1-9][0-9]{0,17}$`)
)

type ShopService struct {
	db            *gorm.DB
	paymentConfig config.ShopEasyLinkConfig
	paymentClient *http.Client
	now           func() time.Time
	sfPickup      *ShopSFPickupCatalogue
}

func NewShopService(db *gorm.DB) *ShopService {
	return &ShopService{db: db, now: time.Now}
}

// NewShopServiceWithRuntime adds the independently configured shop gateway.
func NewShopServiceWithRuntime(runtime *Runtime) *ShopService {
	service := NewShopService(runtime.DB)
	if runtime.Config == nil {
		return service
	}
	service.paymentConfig = runtime.Config.ShopEasyLink
	service.sfPickup = runtime.ShopSFPickup
	if service.sfPickup == nil {
		service.sfPickup = NewShopSFPickupCatalogue(runtime.Config.ShopSFPickupPoints)
	}
	service.paymentClient = &http.Client{
		Timeout: service.paymentConfig.Timeout,
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
	if runtime.Now != nil {
		service.now = runtime.Now
	}
	return service
}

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
	Categories   []ShopCategory     `json:"categories"`
	CategoryTree []ShopCategoryNode `json:"category_tree"`
	Brands       []string           `json:"brands,omitempty"`
}

type ShopCatalogueFilter struct {
	Brand    string `form:"brand"`
	MinPrice *int64 `form:"min_price_cents"`
	MaxPrice *int64 `form:"max_price_cents"`
	InStock  bool   `form:"in_stock"`
	Sort     string `form:"sort"`
}

type ShopProductInput struct {
	SKU                string                    `json:"sku"`
	NameZH             string                    `json:"name_zh"`
	NameEN             string                    `json:"name_en"`
	CategoryZH         string                    `json:"category_zh"`
	CategoryEN         string                    `json:"category_en"`
	DescriptionZH      string                    `json:"description_zh"`
	DescriptionEN      string                    `json:"description_en"`
	ImageURL           string                    `json:"image_url"`
	PriceCents         int64                     `json:"price_cents"`
	Stock              int                       `json:"stock"`
	Published          bool                      `json:"published"`
	Revision           int64                     `json:"revision"`
	Details            *model.ShopProductDetails `json:"details"`
	SmartClubProductID *string                   `json:"smartclub_product_id"`
	CategoryIDs        *[]string                 `json:"category_ids"`
	Variants           *[]ShopVariantInput       `json:"variants"`
}

type ShopCheckoutItem struct {
	ProductID      string `json:"product_id"`
	VariantID      string `json:"variant_id,omitempty"`
	Quantity       int    `json:"quantity"`
	UnitPriceCents int64  `json:"unit_price_cents"`
}

type ShopCheckout struct {
	RequestKey       string             `json:"request_key"`
	Recipient        string             `json:"recipient"`
	Phone            string             `json:"phone"`
	Address          string             `json:"address"`
	Items            []ShopCheckoutItem `json:"items"`
	PaymentChannel   string             `json:"payment_channel,omitempty"`
	Fulfilment       string             `json:"fulfilment,omitempty"`
	PickupCode       string             `json:"pickup_code,omitempty"`
	ShippingFeeCents *int64             `json:"shipping_fee_cents,omitempty"`
	PointsUsed       int64              `json:"points_used,omitempty"`
	PointsDiscount   *int64             `json:"points_discount_cents,omitempty"`
	RewardPoints     *int64             `json:"reward_points,omitempty"`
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
	return s.CatalogueFiltered(ctx, staff, search, category, page, ShopCatalogueFilter{})
}

func (s *ShopService) CatalogueFiltered(ctx context.Context, staff bool, search, category string, page int, filter ShopCatalogueFilter) (ShopCatalogue, error) {
	result := ShopCatalogue{
		ShopPage:   ShopPage[model.ShopProduct]{Items: []model.ShopProduct{}},
		Categories: []ShopCategory{},
	}
	categories, tree, err := s.shopCatalogueCategories(ctx, staff)
	if err != nil {
		return result, err
	}
	result.CategoryTree = tree
	query := s.products(ctx)
	if !staff {
		query = query.Where("published = ?", true)
		categorized := s.db.Table("shop_product_categories").Select("shop_product_id")
		if err := s.products(ctx).Where("published = ? AND id NOT IN (?)", true, categorized).
			Distinct("category_zh", "category_en").Order("category_en, category_zh").Find(&result.Categories).Error; err != nil {
			return result, err
		}
		if err := s.products(ctx).Where("published = ? AND TRIM(brand) <> ''", true).
			Distinct("TRIM(brand)").Order("TRIM(brand)").Pluck("TRIM(brand)", &result.Brands).Error; err != nil {
			return result, err
		}
	}
	if categoryID, structured := strings.CutPrefix(category, "id:"); structured {
		branch := shopCategoryBranch(categories, categoryID)
		members := s.db.Table("shop_product_categories").Select("shop_product_id").Where("shop_category_id IN ?", branch)
		query = query.Where("id IN (?)", members)
	} else if category != "" {
		query = query.Where("(category_en = ? OR (category_en = '' AND category_zh = ?))", category, category)
	}
	if search = strings.TrimSpace(search); search != "" {
		if utf8.RuneCountInString(search) > 120 {
			return result, errcode.New(errcode.CodeValidationError, "search is too long")
		}
		pattern := "%" + strings.NewReplacer("!", "!!", "%", "!%", "_", "!_").Replace(strings.ToLower(search)) + "%"
		query = query.Where("(LOWER(name_zh) LIKE ? ESCAPE '!' OR LOWER(name_en) LIKE ? ESCAPE '!' OR LOWER(sku) LIKE ? ESCAPE '!' OR LOWER(brand) LIKE ? ESCAPE '!' OR LOWER(model_number) LIKE ? ESCAPE '!')", pattern, pattern, pattern, pattern, pattern)
	}
	query, err = filter.apply(s.db, query, staff)
	if err != nil {
		return result, err
	}
	if err := query.Count(&result.Total).Error; err != nil {
		return result, err
	}
	selectColumns := "shop_products.*"
	if !staff || filter.Sort == "sold_desc" {
		sales := s.db.Table("shop_order_items AS item").Select("item.product_id, SUM(item.quantity) AS quantity").
			Joins("JOIN shop_orders AS sale ON sale.id = item.shop_order_id").
			Where("sale.paid_at IS NOT NULL AND sale.status <> ?", model.ShopOrderCancelled).
			Where("NOT EXISTS (SELECT 1 FROM shop_refunds WHERE shop_order_id = sale.id AND status = ?)", model.ShopRefundSucceeded).
			Group("item.product_id")
		query = query.Joins("LEFT JOIN (?) AS catalogue_sales ON catalogue_sales.product_id = shop_products.id", sales)
		selectColumns += ", COALESCE(catalogue_sales.quantity, 0) AS sold_count"
		if filter.Sort == "sold_desc" {
			query = query.Order("sold_count DESC")
		}
	}
	err = shopProductAssociations(query).Select(selectColumns).Order("shop_products.id DESC").Offset(shopPageOffset(page)).Limit(shopPageSize).Find(&result.Items).Error
	for i := range result.Items {
		presentShopProduct(&result.Items[i], staff)
	}
	return result, err
}

func (f ShopCatalogueFilter) apply(db, query *gorm.DB, staff bool) (*gorm.DB, error) {
	f.Brand = strings.TrimSpace(f.Brand)
	if utf8.RuneCountInString(f.Brand) > 120 {
		return nil, errcode.New(errcode.CodeValidationError, "brand is too long")
	}
	for _, price := range []*int64{f.MinPrice, f.MaxPrice} {
		if price != nil && (*price < 0 || *price > 10000000) {
			return nil, errcode.New(errcode.CodeValidationError, "price filter is out of range")
		}
	}
	if f.MinPrice != nil && f.MaxPrice != nil && *f.MinPrice > *f.MaxPrice {
		return nil, errcode.New(errcode.CodeValidationError, "minimum price exceeds maximum price")
	}
	switch f.Sort {
	case "", "newest", "price_asc", "price_desc", "sold_desc":
	default:
		return nil, errcode.New(errcode.CodeValidationError, "invalid catalogue sort")
	}
	if f.Brand != "" {
		query = query.Where("TRIM(brand) = ?", f.Brand)
	}
	price, stock := "shop_products.price_cents", "shop_products.stock"
	sortByPrice := f.Sort == "price_asc" || f.Sort == "price_desc"
	if !staff && (f.InStock || f.MinPrice != nil || f.MaxPrice != nil || sortByPrice) {
		// Match the public card: prefer the cheapest available variant, then the cheapest active variant.
		variants := db.Model(&model.ShopProductVariant{}).Select(`product_id,
			MIN(CASE WHEN active AND stock > 0 THEN price_cents END) AS available_price,
			MIN(CASE WHEN active THEN price_cents END) AS active_price,
			SUM(CASE WHEN active THEN stock ELSE 0 END) AS active_stock`).Group("product_id")
		query = query.Joins("LEFT JOIN (?) AS catalogue_variants ON catalogue_variants.product_id = shop_products.id", variants)
		price = "COALESCE(catalogue_variants.available_price, catalogue_variants.active_price, shop_products.price_cents)"
		stock = "COALESCE(catalogue_variants.active_stock, shop_products.stock)"
	}
	if f.InStock {
		query = query.Where(stock + " > 0")
	}
	if f.MinPrice != nil {
		query = query.Where(price+" >= ?", *f.MinPrice)
	}
	if f.MaxPrice != nil {
		query = query.Where(price+" <= ?", *f.MaxPrice)
	}
	if sortByPrice {
		direction := " ASC"
		if f.Sort == "price_desc" {
			direction = " DESC"
		}
		query = query.Order(price + direction)
	}
	return query, nil
}

func (s *ShopService) Product(ctx context.Context, publicID string) (model.ShopProduct, error) {
	var product model.ShopProduct
	err := shopProductAssociations(s.products(ctx)).Where("public_id = ? AND published = ?", publicID, true).Take(&product).Error
	presentShopProduct(&product, false)
	return product, shopNotFound(err)
}

func (s *ShopService) RecordProductView(ctx context.Context, publicID string) error {
	result := s.products(ctx).Where("public_id = ? AND published = ?", publicID, true).
		UpdateColumn("view_count", gorm.Expr("view_count + 1"))
	if result.Error == nil && result.RowsAffected == 0 {
		return shopNotFound(gorm.ErrRecordNotFound)
	}
	return result.Error
}

// ResolveSmartClubProduct resolves a public legacy link without exposing unpublished products.
func (s *ShopService) ResolveSmartClubProduct(ctx context.Context, legacyID string) (string, error) {
	if !smartClubProductID.MatchString(legacyID) {
		return "", shopNotFound(gorm.ErrRecordNotFound)
	}
	var product model.ShopProduct
	err := s.products(ctx).Select("public_id").Where("smart_club_product_id = ? AND published = ?", legacyID, true).Take(&product).Error
	return product.PublicID, shopNotFound(err)
}

func (s *ShopService) SaveProduct(ctx context.Context, publicID string, input ShopProductInput) (model.ShopProduct, error) {
	product := model.ShopProduct{}
	if err := input.normalize(); err != nil {
		return product, err
	}
	if publicID != "" && input.Revision < 1 {
		return product, errcode.New(errcode.CodeValidationError, "product revision is required")
	}
	err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		merchant, err := lockShopMerchant(tx)
		if err != nil {
			return err
		}
		var categories []model.ShopCategory
		if input.CategoryIDs != nil {
			categories, err = shopProductCategories(tx, merchant.ID, *input.CategoryIDs)
			if err != nil {
				return err
			}
			if len(categories) > 0 {
				input.CategoryZH, input.CategoryEN = categories[0].NameZH, categories[0].NameEN
			}
		}
		if publicID == "" {
			var skuCount int64
			if err := tx.Model(&model.ShopProductVariant{}).Where("merchant_id = ? AND sku = ?", merchant.ID, input.SKU).Count(&skuCount).Error; err != nil {
				return err
			}
			if skuCount != 0 {
				return shopConflict("sku already exists")
			}
			product = model.ShopProduct{
				PublicID: utils.NewPublicID(), MerchantID: merchant.ID, SKU: input.SKU,
				NameZH: input.NameZH, NameEN: input.NameEN, CategoryZH: input.CategoryZH, CategoryEN: input.CategoryEN,
				DescriptionZH: input.DescriptionZH, DescriptionEN: input.DescriptionEN, ImageURL: input.ImageURL,
				PriceCents: input.PriceCents, Stock: input.Stock, Published: input.Published, Revision: 1,
				SmartClubProductID: input.SmartClubProductID,
			}
			if input.Details != nil {
				product.Details = *input.Details
			}
			res := tx.Clauses(clause.OnConflict{DoNothing: true}).Create(&product)
			if res.Error == nil && res.RowsAffected == 0 {
				if err := checkSmartClubProductID(tx, input.SmartClubProductID, 0); err != nil {
					return err
				}
				return shopConflict("sku already exists")
			}
			if res.Error != nil {
				return res.Error
			}
		} else if err := updateShopProduct(tx, &product, merchant.ID, publicID, input); err != nil {
			return err
		}
		if input.CategoryIDs != nil {
			if err := tx.Model(&product).Association("Categories").Replace(categories); err != nil {
				return err
			}
		}
		if input.Variants != nil {
			if err := saveShopProductVariants(tx, product, *input.Variants); err != nil {
				return err
			}
		}
		return shopProductAssociations(tx).Take(&product, product.ID).Error
	})
	presentShopProduct(&product, true)
	return product, err
}

// lockShopMerchant serializes catalogue changes that span multiple product and category rows.
func lockShopMerchant(tx *gorm.DB) (model.ShopMerchant, error) {
	merchant := model.ShopMerchant{Code: shopMerchantCode, Name: "SmartClub", Kind: model.ShopMerchantFirstParty}
	if err := tx.Clauses(clause.OnConflict{Columns: []clause.Column{{Name: "code"}}, DoNothing: true}).Create(&merchant).Error; err != nil {
		return merchant, err
	}
	err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
		Where("code = ? AND kind = ?", shopMerchantCode, model.ShopMerchantFirstParty).Take(&merchant).Error
	return merchant, err
}

// updateShopProduct rejects edits based on an obsolete inventory revision.
func updateShopProduct(tx *gorm.DB, product *model.ShopProduct, merchantID int64, publicID string, input ShopProductInput) error {
	query := tx.Model(&model.ShopProduct{}).Where("public_id = ? AND merchant_id = ?", publicID, merchantID)
	if err := query.Session(&gorm.Session{}).Take(product).Error; err != nil {
		return shopNotFound(err)
	}
	if product.SKU != input.SKU {
		return errcode.New(errcode.CodeValidationError, "sku cannot be edited")
	}
	updates := map[string]any{
		"name_zh": input.NameZH, "name_en": input.NameEN,
		"category_zh": input.CategoryZH, "category_en": input.CategoryEN,
		"description_zh": input.DescriptionZH, "description_en": input.DescriptionEN,
		"image_url": input.ImageURL, "price_cents": input.PriceCents,
		"stock": input.Stock, "published": input.Published, "revision": gorm.Expr("revision + 1"),
	}
	if input.Details != nil {
		updates["brand"] = input.Details.Brand
		updates["model_number"] = input.Details.ModelNumber
		updates["compare_at_price_cents"] = input.Details.CompareAtPriceCents
		updates["warranty_zh"] = input.Details.WarrantyZH
		updates["warranty_en"] = input.Details.WarrantyEN
		updates["gallery_urls"] = input.Details.GalleryURLs
	}
	if input.SmartClubProductID != nil {
		if product.SmartClubProductID != nil && *product.SmartClubProductID != *input.SmartClubProductID {
			return shopConflict("smartclub product id is already assigned")
		}
		if err := checkSmartClubProductID(tx, input.SmartClubProductID, product.ID); err != nil {
			return err
		}
		updates["smart_club_product_id"] = *input.SmartClubProductID
	}
	res := query.Where("revision = ?", input.Revision).Updates(updates)
	if res.Error == nil && res.RowsAffected == 0 {
		return shopConflict("product has changed")
	}
	if res.Error != nil {
		return res.Error
	}
	return nil
}

func checkSmartClubProductID(tx *gorm.DB, legacyID *string, currentID int64) error {
	if legacyID == nil {
		return nil
	}
	var match model.ShopProduct
	err := tx.Select("id").Where("smart_club_product_id = ? AND id <> ?", *legacyID, currentID).Take(&match).Error
	if err == nil {
		return shopConflict("smartclub product id is already assigned")
	}
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil
	}
	return err
}

func (input *ShopProductInput) normalize() error {
	input.SKU = strings.ToUpper(strings.TrimSpace(input.SKU))
	input.NameZH, input.NameEN = strings.TrimSpace(input.NameZH), strings.TrimSpace(input.NameEN)
	input.CategoryZH, input.CategoryEN = strings.TrimSpace(input.CategoryZH), strings.TrimSpace(input.CategoryEN)
	input.DescriptionZH, input.DescriptionEN = strings.TrimSpace(input.DescriptionZH), strings.TrimSpace(input.DescriptionEN)
	input.ImageURL = strings.TrimSpace(input.ImageURL)
	assignedCategories := input.CategoryIDs != nil && len(*input.CategoryIDs) > 0
	if input.CategoryIDs != nil {
		ids := *input.CategoryIDs
		seen := make(map[string]bool, len(ids))
		if len(ids) > 64 {
			return errcode.New(errcode.CodeValidationError, "too many product categories")
		}
		for _, id := range ids {
			if !shopPublicID.MatchString(id) || seen[id] {
				return errcode.New(errcode.CodeValidationError, "invalid product categories")
			}
			seen[id] = true
		}
	}
	if input.Variants != nil {
		if err := normalizeShopVariants(*input.Variants); err != nil {
			return err
		}
		if input.PriceCents == 0 && len(*input.Variants) > 0 {
			input.PriceCents = (*input.Variants)[0].PriceCents
		}
	}
	if !shopSKU.MatchString(input.SKU) || !shopText(input.NameZH, 160) ||
		(input.NameEN != "" && !shopText(input.NameEN, 160)) ||
		(!assignedCategories && !shopText(input.CategoryZH, 80)) || (input.CategoryEN != "" && !shopText(input.CategoryEN, 80)) ||
		!shopDescription(input.DescriptionZH) || !shopDescription(input.DescriptionEN) ||
		input.PriceCents < 1 || input.PriceCents > 10000000 || input.Stock < 0 || input.Stock > 1000000 {
		return errcode.New(errcode.CodeValidationError, "invalid product fields")
	}
	if input.ImageURL != "" && !validShopImage(input.ImageURL) {
		return errcode.New(errcode.CodeValidationError, "image must be a valid HTTPS URL")
	}
	legacyID, err := cleanShopSourceID(input.SmartClubProductID)
	if err != nil {
		return err
	}
	input.SmartClubProductID = legacyID
	if input.Details != nil {
		return input.normalizeDetails()
	}
	return nil
}

func cleanShopSourceID(value *string) (*string, error) {
	if value == nil || strings.TrimSpace(*value) == "" {
		return nil, nil
	}
	id := strings.TrimSpace(*value)
	if !smartClubProductID.MatchString(id) {
		return nil, errcode.New(errcode.CodeValidationError, "invalid SmartClub source id")
	}
	return &id, nil
}

func (input *ShopProductInput) normalizeDetails() error {
	details := *input.Details
	details.Brand = strings.TrimSpace(details.Brand)
	details.ModelNumber = strings.TrimSpace(details.ModelNumber)
	details.WarrantyZH = strings.TrimSpace(details.WarrantyZH)
	details.WarrantyEN = strings.TrimSpace(details.WarrantyEN)
	if (details.Brand != "" && !shopText(details.Brand, 120)) ||
		(details.ModelNumber != "" && !shopText(details.ModelNumber, 120)) ||
		!shopDescription(details.WarrantyZH) || !shopDescription(details.WarrantyEN) ||
		details.CompareAtPriceCents < 0 || details.CompareAtPriceCents > 10000000 ||
		(details.CompareAtPriceCents > 0 && details.CompareAtPriceCents <= input.PriceCents) || len(details.GalleryURLs) > 12 {
		return errcode.New(errcode.CodeValidationError, "invalid product details")
	}
	details.GalleryURLs = nil
	for _, raw := range input.Details.GalleryURLs {
		image := strings.TrimSpace(raw)
		if image == "" || image == input.ImageURL || slices.Contains(details.GalleryURLs, image) {
			continue
		}
		if !validShopImage(image) {
			return errcode.New(errcode.CodeValidationError, "image must be a valid HTTPS URL")
		}
		details.GalleryURLs = append(details.GalleryURLs, image)
	}
	input.Details = &details
	return nil
}

func validShopImage(image string) bool {
	u, err := url.Parse(image)
	return err == nil && u.Scheme == "https" && u.Hostname() != "" && u.User == nil && len(image) <= 512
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
	input.PaymentChannel = strings.ToUpper(strings.TrimSpace(input.PaymentChannel))
	input.Fulfilment = strings.TrimSpace(input.Fulfilment)
	input.PickupCode = strings.ToUpper(strings.TrimSpace(input.PickupCode))
	if !shopRequestKey.MatchString(input.RequestKey) || !shopText(input.Recipient, 80) ||
		!shopPhone.MatchString(input.Phone) ||
		len(input.Items) == 0 || len(input.Items) > 24 {
		return "", errcode.New(errcode.CodeValidationError, "invalid checkout details")
	}
	switch input.Fulfilment {
	case "", model.ShopDelivery:
		if !shopText(input.Address, 300) || input.PickupCode != "" {
			return "", errcode.New(errcode.CodeValidationError, "invalid delivery details")
		}
	case model.ShopStorePickup, model.ShopSFPickup:
		input.Address = ""
		if (input.Fulfilment == model.ShopSFPickup) != (input.PickupCode != "") || len(input.PickupCode) > 32 {
			return "", errcode.New(errcode.CodeValidationError, "invalid pickup location")
		}
	default:
		return "", errcode.New(errcode.CodeValidationError, "invalid fulfilment method")
	}
	if input.ShippingFeeCents != nil && (*input.ShippingFeeCents < 0 || *input.ShippingFeeCents > 100000) {
		return "", errcode.New(errcode.CodeValidationError, "invalid shipping fee")
	}
	if input.PointsUsed < 0 || (input.PointsUsed > 0 && input.PointsDiscount == nil) {
		return "", errcode.New(errcode.CodeValidationError, "invalid points redemption")
	}
	input.Phone = "+852" + strings.TrimPrefix(input.Phone, "+852")
	input.Items = slices.Clone(input.Items)
	slices.SortFunc(input.Items, func(a, b ShopCheckoutItem) int {
		if a.ProductID != b.ProductID {
			return strings.Compare(a.ProductID, b.ProductID)
		}
		return strings.Compare(a.VariantID, b.VariantID)
	})
	for index, item := range input.Items {
		var duplicate bool
		if index > 0 {
			previous := input.Items[index-1]
			duplicate = previous.ProductID == item.ProductID && previous.VariantID == item.VariantID
		}
		if len(item.ProductID) != 26 || item.Quantity < 1 || item.Quantity > 99 ||
			(item.VariantID != "" && !shopPublicID.MatchString(item.VariantID)) || item.UnitPriceCents < 1 || duplicate {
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
