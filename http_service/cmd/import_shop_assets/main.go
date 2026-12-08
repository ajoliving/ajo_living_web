// Validate or atomically load a reviewed SmartClub asset snapshot.
package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"io"
	"log"
	"os"

	"ajoliving_web/http_service/internal/config"
	"ajoliving_web/http_service/internal/database"
	"ajoliving_web/http_service/internal/model"
	"ajoliving_web/http_service/internal/service"
)

func main() {
	snapshotPath := flag.String("snapshot", "", "reviewed SmartClub asset snapshot JSON")
	apply := flag.Bool("apply", false, "commit to the configured AJO database instead of checking in memory")
	flag.Parse()
	if *snapshotPath == "" {
		log.Fatal("-snapshot is required")
	}
	snapshot, err := readSnapshot(*snapshotPath)
	if err != nil {
		log.Fatal(err)
	}

	cfg := &config.Config{DBDriver: "sqlite", DBDSN: ":memory:"}
	if *apply {
		if os.Getenv("DB_DSN") == "" {
			log.Fatal("explicit DB_DSN is required for -apply")
		}
		cfg = config.Load()
	}
	db, err := database.Open(cfg)
	if err != nil {
		log.Fatal(err)
	}
	raw, err := db.DB()
	if err != nil {
		log.Fatal(err)
	}
	defer raw.Close()
	mode := "check"
	if *apply {
		mode = "apply"
	} else {
		raw.SetMaxOpenConns(1)
		if err := db.AutoMigrate(&model.ShopMerchant{}, &model.ShopCategory{}, &model.ShopProduct{}, &model.ShopProductVariant{},
			&model.ShopOrder{}, &model.ShopOrderItem{}, &model.ShopPayment{}, &model.ShopRefund{}); err != nil {
			log.Fatal(err)
		}
	}
	result, err := service.NewShopService(db).ImportShopAssets(context.Background(), snapshot)
	if err != nil {
		log.Fatal(err)
	}
	if err := json.NewEncoder(os.Stdout).Encode(struct {
		Mode string `json:"mode"`
		service.ShopAssetImportResult
	}{Mode: mode, ShopAssetImportResult: result}); err != nil {
		log.Fatal(err)
	}
}

func readSnapshot(path string) (service.ShopAssetSnapshot, error) {
	const maxSnapshotSize = 32 << 20
	var snapshot service.ShopAssetSnapshot
	file, err := os.Open(path)
	if err != nil {
		return snapshot, err
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil {
		return snapshot, err
	}
	if !info.Mode().IsRegular() || info.Size() > maxSnapshotSize {
		return snapshot, errors.New("invalid snapshot file")
	}
	decoder := json.NewDecoder(io.LimitReader(file, maxSnapshotSize+1))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&snapshot); err != nil {
		return snapshot, err
	}
	var trailing any
	if err := decoder.Decode(&trailing); err != io.EOF {
		return snapshot, errors.New("unexpected data after snapshot")
	}
	return snapshot, nil
}
