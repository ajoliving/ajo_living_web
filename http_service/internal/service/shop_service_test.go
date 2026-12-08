// Regression coverage for inventory and shop order state.
package service

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"

	"gorm.io/driver/sqlite"
	"gorm.io/gorm"

	"ajoliving_web/http_service/internal/errcode"
	"ajoliving_web/http_service/internal/model"
)

func newShopTestService(t *testing.T) *ShopService {
	t.Helper()
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	raw, err := db.DB()
	if err != nil {
		t.Fatal(err)
	}
	raw.SetMaxOpenConns(1)
	t.Cleanup(func() { _ = raw.Close() })
	if err := db.AutoMigrate(&model.ShopMerchant{}, &model.ShopFulfilmentSettings{}, &model.ShopLoyaltySettings{}, &model.WalletAccount{}, &model.WalletTransaction{}, &model.ShopCategory{}, &model.ShopProduct{}, &model.ShopProductVariant{},
		&model.ShopOrder{}, &model.ShopOrderItem{}, &model.ShopPayment{}, &model.ShopRefund{}); err != nil {
		t.Fatal(err)
	}
	return NewShopService(db)
}

func shopTestProduct(sku string, stock int) ShopProductInput {
	return ShopProductInput{
		SKU: sku, NameZH: "濾水壺", NameEN: "Water filter jug", CategoryZH: "家居用品", CategoryEN: "Home",
		PriceCents: 12990, Stock: stock, Published: true,
	}
}

func requireShopCode(t *testing.T, err error, code string) {
	t.Helper()
	var appErr *errcode.AppError
	if !errors.As(err, &appErr) || appErr.Code != code {
		t.Fatalf("expected %s, got %v", code, err)
	}
}

func TestShopCatalogueAndStockRevision(t *testing.T) {
	s := newShopTestService(t)
	ctx := context.Background()
	input := shopTestProduct("FILTER", 3)
	input.Published = false
	p, err := s.SaveProduct(ctx, "", input)
	if err != nil {
		t.Fatal(err)
	}
	_, err = s.Product(ctx, p.PublicID)
	requireShopCode(t, err, errcode.CodeNotFound)

	_, err = s.SaveProduct(ctx, "", input)
	requireShopCode(t, err, errcode.CodeShopConflict)
	input.Revision, input.Published = p.Revision, true
	p, err = s.SaveProduct(ctx, p.PublicID, input)
	if err != nil || p.Revision != 2 || !p.Published {
		t.Fatalf("publish: %+v, %v", p, err)
	}
	_, err = s.SaveProduct(ctx, p.PublicID, input)
	requireShopCode(t, err, errcode.CodeShopConflict)

	result, err := s.Catalogue(ctx, false, "filter", "Home", 1)
	if err != nil || result.Total != 1 || len(result.Items) != 1 || len(result.Categories) != 1 {
		t.Fatalf("catalogue: %+v, %v", result, err)
	}
	result, err = s.Catalogue(ctx, false, "%", "", 1)
	if err != nil || result.Total != 0 {
		t.Fatalf("literal wildcard: %+v, %v", result, err)
	}
}

func TestShopCatalogueFiltersAndSortByPublicVariantPrice(t *testing.T) {
	s := newShopTestService(t)
	ctx := context.Background()
	withVariants := shopTestProduct("VARIANT", 0)
	withVariants.Details = &model.ShopProductDetails{Brand: "Example"}
	withVariants.Variants = &[]ShopVariantInput{
		{SKU: "SOLD-OUT", NameZH: "售罄", PriceCents: 1000, Active: true},
		{SKU: "AVAILABLE", NameZH: "有貨", PriceCents: 5000, Stock: 2, Active: true},
	}
	plain := shopTestProduct("PLAIN", 2)
	plain.PriceCents = 2500
	plain.Details = &model.ShopProductDetails{Brand: "Example"}
	hidden := shopTestProduct("HIDDEN", 2)
	hidden.Published = false
	hidden.Details = &model.ShopProductDetails{Brand: "Private"}
	for _, item := range []ShopProductInput{withVariants, plain, hidden} {
		if _, err := s.SaveProduct(ctx, "", item); err != nil {
			t.Fatal(err)
		}
	}
	result, err := s.CatalogueFiltered(ctx, false, "", "Home", 1, ShopCatalogueFilter{Brand: "Example", InStock: true, Sort: "price_asc"})
	if err != nil || result.Total != 2 || len(result.Items) != 2 || result.Items[0].SKU != "PLAIN" ||
		result.Items[1].PriceCents != 5000 || !slices.Equal(result.Brands, []string{"Example"}) {
		t.Fatalf("catalogue sorted by in-stock variant price: %+v, %v", result, err)
	}
	min, max := int64(3000), int64(5000)
	result, err = s.CatalogueFiltered(ctx, false, "", "", 1, ShopCatalogueFilter{MinPrice: &min, MaxPrice: &max, Sort: "price_desc"})
	if err != nil || result.Total != 1 || len(result.Items) != 1 || result.Items[0].SKU != "VARIANT" {
		t.Fatalf("catalogue filtered by in-stock variant price: %+v, %v", result, err)
	}
}

func TestShopSmartClubCatalogueDetailsAndLegacyLink(t *testing.T) {
	s := newShopTestService(t)
	ctx := context.Background()
	legacyID := "547"
	input := shopTestProduct("SMARTCLUB-TEST", 3)
	input.Published = false
	input.ImageURL = "https://media.example.test/cover.jpg"
	input.SmartClubProductID = &legacyID
	input.Details = &model.ShopProductDetails{
		Brand: " Sample brand ", ModelNumber: "SC-FILTER-002", CompareAtPriceCents: 15990,
		WarrantyZH: "原廠保養兩年", WarrantyEN: "Two-year warranty",
		GalleryURLs: []string{input.ImageURL, "https://media.example.test/side.jpg", "https://media.example.test/side.jpg"},
	}
	p, err := s.SaveProduct(ctx, "", input)
	if err != nil {
		t.Fatal(err)
	}
	_, err = s.ResolveSmartClubProduct(ctx, legacyID)
	requireShopCode(t, err, errcode.CodeNotFound)
	input.Revision = p.Revision
	input.Published = true
	input.Details.WarrantyEN = "Updated warranty"
	p, err = s.SaveProduct(ctx, p.PublicID, input)
	if err != nil {
		t.Fatal(err)
	}
	resolved, err := s.ResolveSmartClubProduct(ctx, legacyID)
	if err != nil || resolved != p.PublicID {
		t.Fatalf("legacy link: %s, %v", resolved, err)
	}
	result, err := s.Catalogue(ctx, false, "sc-filter-002", "", 1)
	if err != nil || result.Total != 1 || len(result.Items) != 1 {
		t.Fatalf("model search: %+v, %v", result, err)
	}
	details := result.Items[0].Details
	if details.Brand != "Sample brand" || details.CompareAtPriceCents != 15990 || details.WarrantyEN != "Updated warranty" ||
		!slices.Equal(details.GalleryURLs, []string{"https://media.example.test/side.jpg"}) {
		t.Fatalf("catalogue details: %+v", details)
	}

	oldClient := shopTestProduct(input.SKU, 8)
	oldClient.Revision = p.Revision
	updated, err := s.SaveProduct(ctx, p.PublicID, oldClient)
	if err != nil || updated.Stock != 8 || updated.Details.WarrantyEN != "Updated warranty" {
		t.Fatalf("older client update: %+v, %v", updated, err)
	}
	other := shopTestProduct("ANOTHER-SKU", 1)
	other.SmartClubProductID = &legacyID
	_, err = s.SaveProduct(ctx, "", other)
	requireShopCode(t, err, errcode.CodeShopConflict)
	changedID := "548"
	oldClient.SmartClubProductID = &changedID
	oldClient.Revision = updated.Revision
	_, err = s.SaveProduct(ctx, p.PublicID, oldClient)
	requireShopCode(t, err, errcode.CodeShopConflict)
}

func TestShopOrderLifecycleAndReplay(t *testing.T) {
	s := newShopTestService(t)
	ctx := context.Background()
	input := shopTestProduct("FILTER", 3)
	product, err := s.SaveProduct(ctx, "", input)
	if err != nil {
		t.Fatal(err)
	}
	checkout := ShopCheckout{
		RequestKey: "checkout_replay_001", Recipient: "Test Recipient", Phone: "2123 4567", Address: "Test address",
		Items: []ShopCheckoutItem{{ProductID: product.PublicID, Quantity: 2, UnitPriceCents: input.PriceCents}},
	}
	order, err := s.PlaceOrder(ctx, 42, checkout)
	if err != nil || order.Status != model.ShopOrderPlaced || order.TotalCents != 25980 || order.Phone != "+85221234567" || len(order.Items) != 1 {
		t.Fatalf("checkout: %+v, %v", order, err)
	}
	retry, err := s.PlaceOrder(ctx, 42, checkout)
	if err != nil || retry.PublicID != order.PublicID {
		t.Fatalf("checkout replay: %+v, %v", retry, err)
	}
	changed := checkout
	changed.Address = "New address"
	_, err = s.PlaceOrder(ctx, 42, changed)
	requireShopCode(t, err, errcode.CodeIdempotencyConflict)
	_, err = s.Order(ctx, 43, order.PublicID)
	requireShopCode(t, err, errcode.CodeNotFound)
	_, err = s.UpdateOrder(ctx, false, 42, order.PublicID, model.ShopOrderShipped, "TEST")
	requireShopCode(t, err, errcode.CodeValidationError)
	p, err := s.Product(ctx, product.PublicID)
	if err != nil || p.Stock != 1 {
		t.Fatalf("reserved stock: %+v, %v", p, err)
	}

	cancelled, err := s.UpdateOrder(ctx, false, 42, order.PublicID, model.ShopOrderCancelled, "")
	if err != nil || cancelled.Status != model.ShopOrderCancelled {
		t.Fatalf("cancellation: %+v, %v", cancelled, err)
	}
	if _, err := s.UpdateOrder(ctx, false, 42, order.PublicID, model.ShopOrderCancelled, ""); err != nil {
		t.Fatal(err)
	}
	p, err = s.Product(ctx, product.PublicID)
	if err != nil || p.Stock != 3 {
		t.Fatalf("restored stock: %+v, %v", p, err)
	}

	checkout.RequestKey = "checkout_replay_002"
	order, err = s.PlaceOrder(ctx, 42, checkout)
	if err != nil {
		t.Fatal(err)
	}
	_, err = s.UpdateOrder(ctx, true, 99, order.PublicID, model.ShopOrderDelivered, "")
	requireShopCode(t, err, errcode.CodeShopConflict)
	shipped, err := s.UpdateOrder(ctx, true, 99, order.PublicID, model.ShopOrderShipped, "TEST-1")
	if err != nil || shipped.Tracking != "TEST-1" || shipped.PaidAt != nil {
		t.Fatalf("dispatch: %+v, %v", shipped, err)
	}
	_, err = s.UpdateOrder(ctx, false, 42, order.PublicID, model.ShopOrderCancelled, "")
	requireShopCode(t, err, errcode.CodeShopConflict)
	delivered, err := s.UpdateOrder(ctx, true, 99, order.PublicID, model.ShopOrderDelivered, "")
	if err != nil || delivered.Status != model.ShopOrderDelivered || delivered.PaidAt == nil {
		t.Fatalf("delivery: %+v, %v", delivered, err)
	}
}

func TestShopCheckoutRollsBackEarlierLines(t *testing.T) {
	s := newShopTestService(t)
	ctx := context.Background()
	var products []model.ShopProduct
	for _, sku := range []string{"A", "B"} {
		p, err := s.SaveProduct(ctx, "", shopTestProduct(sku, 2))
		if err != nil {
			t.Fatal(err)
		}
		products = append(products, p)
	}
	slices.SortFunc(products, func(a, b model.ShopProduct) int { return strings.Compare(a.PublicID, b.PublicID) })
	checkout := ShopCheckout{
		RequestKey: "checkout_rollback_001", Recipient: "Test Recipient", Phone: "21234567", Address: "Test address",
		Items: []ShopCheckoutItem{
			{ProductID: products[0].PublicID, Quantity: 1, UnitPriceCents: products[0].PriceCents},
			{ProductID: products[1].PublicID, Quantity: 3, UnitPriceCents: products[1].PriceCents},
		},
	}
	_, err := s.PlaceOrder(ctx, 42, checkout)
	requireShopCode(t, err, errcode.CodeShopConflict)
	checkout.Items[1].Quantity = 1
	checkout.Items[1].UnitPriceCents--
	_, err = s.PlaceOrder(ctx, 42, checkout)
	requireShopCode(t, err, errcode.CodeShopConflict)
	product, err := s.Product(ctx, products[0].PublicID)
	if err != nil || product.Stock != 2 || product.Revision != products[0].Revision {
		t.Fatalf("stock was changed by a failed checkout: %+v, %v", product, err)
	}
	orders, err := s.Orders(ctx, false, 42, 1)
	if err != nil || orders.Total != 0 {
		t.Fatalf("failed order was persisted: %+v, %v", orders, err)
	}
}

func TestShopCategoryTreeAndMultipleAssignments(t *testing.T) {
	s := newShopTestService(t)
	ctx := context.Background()
	root, err := s.SaveCategory(ctx, "", ShopCategoryInput{NameZH: "家電", NameEN: "Appliances"})
	if err != nil {
		t.Fatal(err)
	}
	child, err := s.SaveCategory(ctx, "", ShopCategoryInput{NameZH: "風扇", ParentID: root.PublicID})
	if err != nil {
		t.Fatal(err)
	}
	other, err := s.SaveCategory(ctx, "", ShopCategoryInput{NameZH: "季節限定"})
	if err != nil {
		t.Fatal(err)
	}
	empty, err := s.SaveCategory(ctx, "", ShopCategoryInput{NameZH: "尚未上架"})
	if err != nil {
		t.Fatal(err)
	}
	input := shopTestProduct("TREE", 2)
	input.NameEN, input.CategoryZH, input.CategoryEN = "", "", ""
	assigned := []string{child.PublicID, other.PublicID}
	input.CategoryIDs = &assigned
	product, err := s.SaveProduct(ctx, "", input)
	if err != nil || len(product.Categories) != 2 {
		t.Fatalf("save classifications: %+v, %v", product, err)
	}
	for _, categoryID := range []string{root.PublicID, child.PublicID, other.PublicID} {
		catalogue, err := s.Catalogue(ctx, false, "", "id:"+categoryID, 1)
		if err != nil || catalogue.Total != 1 || len(catalogue.CategoryTree) != 3 || len(catalogue.Categories) != 0 {
			t.Fatalf("structured catalogue, category %s: %+v, %v", categoryID, catalogue, err)
		}
		if !slices.ContainsFunc(catalogue.CategoryTree, func(node ShopCategoryNode) bool {
			return node.PublicID == child.PublicID && node.ParentPublicID == root.PublicID
		}) {
			t.Fatalf("child parent not present in public tree: %+v", catalogue.CategoryTree)
		}
	}
	hidden, err := s.Catalogue(ctx, false, "", "id:"+empty.PublicID, 1)
	if err != nil || hidden.Total != 0 {
		t.Fatalf("empty category: %+v, %v", hidden, err)
	}
	_, err = s.SaveCategory(ctx, root.PublicID, ShopCategoryInput{NameZH: "家電", ParentID: child.PublicID})
	requireShopCode(t, err, errcode.CodeShopConflict)
}

func TestShopVariantCheckoutAndStockRestoration(t *testing.T) {
	s := newShopTestService(t)
	ctx := context.Background()
	input := shopTestProduct("OPTIONED", 0)
	input.PriceCents = 0
	variants := []ShopVariantInput{
		{SKU: "OPTION-A", NameZH: "藍色", PriceCents: 100, Stock: 2, Active: true},
		{SKU: "OPTION-B", NameZH: "白色", PriceCents: 125, Stock: 3, Active: true},
		{SKU: "OPTION-HIDDEN", NameZH: "黑色", PriceCents: 50, Stock: 7},
	}
	input.Variants = &variants
	saved, err := s.SaveProduct(ctx, "", input)
	if err != nil || len(saved.Variants) != 3 {
		t.Fatalf("save variants: %+v, %v", saved, err)
	}
	read, err := s.Product(ctx, saved.PublicID)
	if err != nil || !read.HasVariants || read.Stock != 5 || read.PriceCents != 100 || len(read.Variants) != 2 {
		t.Fatalf("public stock and options: %+v, %v", read, err)
	}
	checkout := ShopCheckout{
		RequestKey: "variant_checkout_001", Recipient: "Test Recipient", Phone: "21234567", Address: "Test address",
		Items: []ShopCheckoutItem{{ProductID: saved.PublicID, Quantity: 1, UnitPriceCents: 100}},
	}
	_, err = s.PlaceOrder(ctx, 42, checkout)
	requireShopCode(t, err, errcode.CodeShopConflict)
	checkout.Items[0].VariantID = saved.Variants[2].PublicID
	_, err = s.PlaceOrder(ctx, 42, checkout)
	requireShopCode(t, err, errcode.CodeNotFound)

	checkout.Items[0].VariantID = saved.Variants[0].PublicID
	checkout.Items = append(checkout.Items, ShopCheckoutItem{ProductID: saved.PublicID, VariantID: saved.Variants[1].PublicID, Quantity: 4, UnitPriceCents: 125})
	_, err = s.PlaceOrder(ctx, 42, checkout)
	requireShopCode(t, err, errcode.CodeShopConflict)
	checkout.Items[1].Quantity = 2
	order, err := s.PlaceOrder(ctx, 42, checkout)
	if err != nil || order.TotalCents != 350 || len(order.Items) != 2 || order.Items[0].VariantID == nil || order.Items[0].VariantNameZH == "" {
		t.Fatalf("variant checkout: %+v, %v", order, err)
	}
	replayed, err := s.PlaceOrder(ctx, 42, checkout)
	if err != nil || replayed.PublicID != order.PublicID {
		t.Fatalf("variant replay: %+v, %v", replayed, err)
	}
	read, err = s.Product(ctx, saved.PublicID)
	if err != nil || read.Stock != 2 || read.Variants[0].Stock != 1 || read.Variants[1].Stock != 1 {
		t.Fatalf("reserved variants: %+v, %v", read, err)
	}
	input.Revision = saved.Revision
	_, err = s.SaveProduct(ctx, saved.PublicID, input)
	requireShopCode(t, err, errcode.CodeShopConflict)
	for range 2 {
		if _, err := s.UpdateOrder(ctx, false, 42, order.PublicID, model.ShopOrderCancelled, ""); err != nil {
			t.Fatal(err)
		}
	}
	read, err = s.Product(ctx, saved.PublicID)
	if err != nil || read.Stock != 5 || read.Variants[0].Stock != 2 || read.Variants[1].Stock != 3 {
		t.Fatalf("restored variants: %+v, %v", read, err)
	}
}

func TestSmartClubAssetImportIsAtomicAndDoesNotResetStock(t *testing.T) {
	s := newShopTestService(t)
	ctx := context.Background()
	variantID := "321"
	options := []ShopVariantInput{{SmartClubVariantID: &variantID, NameZH: "標準規格", PriceCents: 4000, Stock: 4, Active: true}}
	valid := ShopAssetProduct{
		SourceID: "543", CategorySourceIDs: []string{"2"},
		Product: ShopProductInput{NameZH: "測試商品", Published: true, Variants: &options},
	}
	badVariantID := "322"
	badOptions := []ShopVariantInput{{SmartClubVariantID: &badVariantID, NameZH: "測試規格", PriceCents: 4000, Stock: -1, Active: true}}
	bad := ShopAssetProduct{SourceID: "544", CategorySourceIDs: []string{"2"}, Product: ShopProductInput{NameZH: "測試商品", Variants: &badOptions}}
	snapshot := ShopAssetSnapshot{
		Source: "smartclub", WarehouseID: "1", Products: []ShopAssetProduct{valid, bad},
		Categories: []ShopAssetCategory{
			{SourceID: "2", ParentSourceID: "1", NameZH: "下層分類"},
			{SourceID: "1", NameZH: "頂層分類"},
		},
	}
	if _, err := s.ImportShopAssets(ctx, snapshot); err == nil {
		t.Fatal("negative stock was imported")
	}
	catalogue, err := s.Catalogue(ctx, true, "", "", 1)
	if err != nil || catalogue.Total != 0 || len(catalogue.CategoryTree) != 0 {
		t.Fatalf("failed import left records: %+v, %v", catalogue, err)
	}
	snapshot.Products = []ShopAssetProduct{valid}
	snapshot.WarehouseID = "2"
	if _, err := s.ImportShopAssets(ctx, snapshot); err == nil {
		t.Fatal("an offline warehouse was accepted")
	}
	snapshot.WarehouseID = "1"
	result, err := s.ImportShopAssets(ctx, snapshot)
	if err != nil || result.CategoriesCreated != 2 || result.ProductsCreated != 1 || result.VariantsCreated != 1 {
		t.Fatalf("import summary: %+v, %v", result, err)
	}
	id, err := s.ResolveSmartClubProduct(ctx, "543")
	if err != nil {
		t.Fatal(err)
	}
	product, err := s.Product(ctx, id)
	if err != nil || product.SKU != "SC-P-543" || len(product.Variants) != 1 || product.Variants[0].SKU != "SC-V-321" {
		t.Fatalf("imported product: %+v, %v", product, err)
	}
	_, err = s.PlaceOrder(ctx, 42, ShopCheckout{
		RequestKey: "shop_import_order_test", Recipient: "Test Recipient", Phone: "21234567", Address: "Test address",
		Items: []ShopCheckoutItem{{ProductID: id, VariantID: product.Variants[0].PublicID, Quantity: 1, UnitPriceCents: 4000}},
	})
	if err != nil {
		t.Fatal(err)
	}
	replay, err := s.ImportShopAssets(ctx, snapshot)
	if err != nil || replay.CategoriesFound != 2 || replay.ProductsFound != 1 || replay.ProductsCreated != 0 {
		t.Fatalf("import replay: %+v, %v", replay, err)
	}
	product, err = s.Product(ctx, id)
	if err != nil || product.Stock != 3 || product.Variants[0].Stock != 3 {
		t.Fatalf("live stock was reset on replay: %+v, %v", product, err)
	}
}
