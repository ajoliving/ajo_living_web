// Verified SF Hong Kong pickup point snapshots.
package config

import (
	"encoding/json"
	"errors"
	"io"
	"os"
	"regexp"
	"strings"
	"unicode/utf8"
)

type ShopSFPickupPoint struct {
	Code       string  `json:"code"`
	Type       string  `json:"type"`
	NameZH     string  `json:"name_zh"`
	NameEN     string  `json:"name_en"`
	District   string  `json:"district"`
	DistrictEN string  `json:"district_en,omitempty"`
	Region     string  `json:"region,omitempty"`
	Access     string  `json:"access,omitempty"`
	AddressZH  string  `json:"address_zh"`
	AddressEN  string  `json:"address_en"`
	Latitude   float64 `json:"latitude"`
	Longitude  float64 `json:"longitude"`
}

var shopSFPointCode = regexp.MustCompile(`^[A-Z0-9][A-Z0-9-]{1,31}$`)

func LoadShopSFPickupPoints(path string) ([]ShopSFPickupPoint, error) {
	points := []ShopSFPickupPoint{}
	if strings.TrimSpace(path) == "" {
		return points, nil
	}
	file, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	const maxBytes = 4 << 20
	info, err := file.Stat()
	if err != nil || !info.Mode().IsRegular() || info.Size() > maxBytes {
		return nil, errors.New("SHOP_SF_POINTS_FILE must be a regular JSON file under 4 MiB")
	}
	decoder := json.NewDecoder(io.LimitReader(file, maxBytes+1))
	decoder.DisallowUnknownFields()
	var trailing any
	if decoder.Decode(&points) != nil || points == nil || decoder.Decode(&trailing) != io.EOF {
		return nil, errors.New("SHOP_SF_POINTS_FILE must contain one JSON array")
	}
	if err := ValidateShopSFPickupPoints(points); err != nil {
		return nil, err
	}
	return points, nil
}

func ValidateShopSFPickupPoints(points []ShopSFPickupPoint) error {
	codes := make(map[string]bool, len(points))
	for i := range points {
		p := &points[i]
		p.Code = strings.ToUpper(strings.TrimSpace(p.Code))
		p.NameZH, p.NameEN = strings.TrimSpace(p.NameZH), strings.TrimSpace(p.NameEN)
		p.District = strings.TrimSpace(p.District)
		p.DistrictEN = strings.TrimSpace(p.DistrictEN)
		p.AddressZH, p.AddressEN = strings.TrimSpace(p.AddressZH), strings.TrimSpace(p.AddressEN)
		if !shopSFPointCode.MatchString(p.Code) || codes[p.Code] || (p.Type != "station" && p.Type != "locker") ||
			!shopPointText(p.NameZH, 160, true) || !shopPointText(p.NameEN, 160, false) ||
			!shopPointText(p.District, 80, true) || !shopPointText(p.DistrictEN, 80, false) ||
			!shopPointText(p.AddressZH, 300, true) || !shopPointText(p.AddressEN, 300, false) ||
			(p.Region != "" && p.Region != "hong_kong_island" && p.Region != "kowloon" && p.Region != "new_territories") ||
			(p.Access != "" && p.Access != "residents" && p.Access != "restricted") ||
			p.Latitude < 22.12 || p.Latitude > 22.58 || p.Longitude < 113.82 || p.Longitude > 114.52 {
			return errors.New("invalid or duplicate Hong Kong SF pickup point")
		}
		codes[p.Code] = true
	}
	return nil
}

func shopPointText(text string, maxRunes int, required bool) bool {
	return (!required || text != "") && utf8.RuneCountInString(text) <= maxRunes && !strings.ContainsAny(text, "\x00\r\n")
}
