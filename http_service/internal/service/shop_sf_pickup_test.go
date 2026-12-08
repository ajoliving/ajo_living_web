package service

import (
	"encoding/json"
	"path/filepath"
	"testing"

	"ajoliving_web/http_service/internal/config"
)

func TestShopSFPickupPreservesResidentialAccess(t *testing.T) {
	for _, tc := range []struct {
		address string
		note    string
		access  string
	}{
		{"屋苑會所大堂（只供住戶使用）", "", "residents"},
		{"屋苑大堂供住戶使用", "", "residents"},
		{"屋苑住戶大閘旁", "", ""},
		{"商業大廈大堂", "限制進出區域", "restricted"},
	} {
		record := shopSFRecord{Code: "H852TEST", StoreType: "6", Services: "3,7", Name: "測試櫃", Address: tc.address,
			Note: tc.note, Latitude: json.Number("22.34"), Longitude: json.Number("114.16")}
		point := record.point("沙田區")
		if point.Region != "new_territories" || point.Access != tc.access {
			t.Errorf("point %q: region=%q access=%q", tc.address, point.Region, point.Access)
		}
	}
}

func TestShopSFPublishesTheLastGoodSnapshot(t *testing.T) {
	path := filepath.Join(t.TempDir(), "sf-points.json")
	catalogue := NewShopSFPickupCatalogue(nil)
	shop := &ShopService{sfPickup: catalogue}
	station := config.ShopSFPickupPoint{Code: "852TS", Type: "station", NameZH: "測試站", AddressZH: "地址", District: "沙田區", Latitude: 22.34, Longitude: 114.16}
	locker := station
	locker.Code, locker.Type = "H852TS", "locker"
	if err := catalogue.publish(path, []config.ShopSFPickupPoint{station, locker}); err != nil {
		t.Fatal(err)
	}
	if err := catalogue.publish(path, []config.ShopSFPickupPoint{locker}); err == nil {
		t.Fatal("accepted incomplete coverage")
	}
	if points := shop.SFPickupPoints(); len(points) != 2 || points[0].Code != station.Code {
		t.Fatalf("last good in-memory snapshot changed: %+v", points)
	}
	stored, err := config.LoadShopSFPickupPoints(path)
	if err != nil || len(stored) != 2 || stored[1].Code != locker.Code {
		t.Fatalf("last good on-disk snapshot changed: %+v, %v", stored, err)
	}
	if err := catalogue.publish(filepath.Join(path, "unwritable.json"), []config.ShopSFPickupPoint{locker, station}); err == nil {
		t.Fatal("refresh succeeded with an invalid storage path")
	}
	if points := shop.SFPickupPoints(); points[0].Code != station.Code {
		t.Fatal("failed persistence changed the active snapshot")
	}
}
