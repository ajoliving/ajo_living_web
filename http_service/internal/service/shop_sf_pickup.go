package service

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync/atomic"
	"time"

	"ajoliving_web/http_service/internal/config"
)

const (
	shopSFOrigin          = "https://hk.sf-express.com"
	shopSFDirectory       = "https://ucmp-static.sf-express.com/proxy/ccspBase/cxDistrictData/queryDistrictActiveVersionData?area=hkmotw"
	shopSFSearch          = shopSFOrigin + "/sf-service-core-web/service/serviceSupport/queryServiceNetworkList"
	shopSFRefreshInterval = time.Hour
)

var (
	shopSFUnavailable = regexp.MustCompile(`不設取件|不提供取件|只(?:提供|供|限)自?寄件|暫停服務|暫停營業|自取附加費|(?:冷凍|冰鮮|冷藏)(?:自助)?櫃|(?:職員|員工|學生|住客)專用|(?:只供|只限|僅供|僅限).{0,12}(?:職員|員工|學生|住客)`)
	shopSFResidents   = regexp.MustCompile(`(?:只供|只限|僅供|僅限).{0,12}(?:住戶|居民)|(?:住戶|居民)(?:使用|專用|限定)`)
	shopSFRestricted  = regexp.MustCompile(`限制進出|只供.{0,18}(?:使用|進出)|只限.{0,18}(?:使用|進出)`)
)

// ShopSFPickupCatalogue publishes one immutable snapshot to checkout and the map.
type ShopSFPickupCatalogue struct {
	points atomic.Pointer[[]config.ShopSFPickupPoint]
}

func NewShopSFPickupCatalogue(initial []config.ShopSFPickupPoint) *ShopSFPickupCatalogue {
	catalogue := &ShopSFPickupCatalogue{}
	points := append([]config.ShopSFPickupPoint{}, initial...)
	for i := range points {
		if points[i].Region == "" {
			points[i].Region = shopSFRegion(points[i].District)
		}
	}
	catalogue.points.Store(&points)
	return catalogue
}

// Run refreshes immediately after startup and hourly thereafter. A failed refresh preserves the last good list.
func (c *ShopSFPickupCatalogue) Run(ctx context.Context, logger *slog.Logger, path string) {
	client := &http.Client{Timeout: 15 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error {
		return http.ErrUseLastResponse
	}}
	ticker := time.NewTicker(shopSFRefreshInterval)
	defer ticker.Stop()
	for ctx.Err() == nil {
		refreshCtx, cancel := context.WithTimeout(ctx, 4*time.Minute)
		points, err := downloadShopSFPoints(refreshCtx, client)
		if err == nil {
			err = c.publish(path, points)
		}
		cancel()
		if err != nil {
			logger.Warn("shop SF pickup refresh failed; keeping the previous snapshot", "error", err)
		} else {
			logger.Info("shop SF pickup snapshot refreshed", "points", len(points))
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

func (c *ShopSFPickupCatalogue) publish(path string, points []config.ShopSFPickupPoint) error {
	station, locker := false, false
	for _, point := range points {
		station = station || point.Type == "station"
		locker = locker || point.Type == "locker"
	}
	if !station || !locker || len(points) < len(*c.points.Load())*3/4 {
		return errors.New("SF pickup response has unexpectedly low coverage")
	}
	if err := config.ValidateShopSFPickupPoints(points); err != nil {
		return err
	}
	file, err := os.CreateTemp(filepath.Dir(path), ".sf-points-*.json")
	if err != nil {
		return err
	}
	defer os.Remove(file.Name())
	err = json.NewEncoder(file).Encode(points)
	if err = errors.Join(err, file.Close()); err != nil {
		return err
	}
	if err := os.Rename(file.Name(), path); err != nil {
		return err
	}
	c.points.Store(&points)
	return nil
}

type shopSFDistrict struct {
	Name   string `json:"f"`
	Cities []struct {
		Name     string `json:"f"`
		Counties []struct {
			Name string `json:"f"`
		} `json:"county"`
	} `json:"city"`
}

type shopSFRecord struct {
	Code      string      `json:"serviceCode"`
	StoreType string      `json:"storeType"`
	Services  string      `json:"bizTypeCode"`
	Name      string      `json:"name"`
	Address   string      `json:"address"`
	Note      string      `json:"note"`
	Latitude  json.Number `json:"latitude"`
	Longitude json.Number `json:"longitude"`
}

func downloadShopSFPoints(ctx context.Context, client *http.Client) ([]config.ShopSFPickupPoint, error) {
	var directory struct {
		Obj struct {
			TC string `json:"fileTcUrl"`
			EN string `json:"fileEnUrl"`
		} `json:"obj"`
	}
	if err := shopSFRequest(ctx, client, shopSFDirectory, "", nil, &directory); err != nil {
		return nil, fmt.Errorf("SF district version: %w", err)
	}
	chinese, err := shopSFPointsByLocale(ctx, client, "tc", "香港", directory.Obj.TC)
	if err != nil {
		return nil, err
	}
	english, err := shopSFPointsByLocale(ctx, client, "en", "Hong Kong", directory.Obj.EN)
	if err != nil {
		return nil, err
	}
	points := make([]config.ShopSFPickupPoint, 0, len(chinese))
	for code, p := range chinese {
		alt := english[code]
		if alt.Type == p.Type && alt.Latitude == p.Latitude && alt.Longitude == p.Longitude {
			p.NameEN, p.AddressEN = alt.NameZH, alt.AddressZH
			p.DistrictEN = alt.District
		}
		points = append(points, p)
	}
	sort.Slice(points, func(i, j int) bool { return points[i].Code < points[j].Code })
	return points, nil
}

// Use the three regions in SF Hong Kong's public station and locker directories.
func shopSFRegion(district string) string {
	switch district {
	case "中西區", "灣仔區", "東區", "南區":
		return "hong_kong_island"
	case "九龍城區", "觀塘區", "深水埗區", "黃大仙區", "油尖旺區":
		return "kowloon"
	case "北區", "西貢區", "沙田區", "大埔區", "荃灣區", "屯門區", "元朗區", "葵青區", "離島區", "大嶼山區", "南丫島區", "坪洲區", "長洲區":
		return "new_territories"
	}
	return ""
}

func shopSFPointsByLocale(ctx context.Context, client *http.Client, locale, province, districtURL string) (map[string]config.ShopSFPickupPoint, error) {
	u, err := url.Parse(districtURL)
	if err != nil || u.Scheme != "https" || u.Host != "ucmp-static.sf-express.com" || u.User != nil || !strings.HasPrefix(u.Path, "/sfoss/cx-district-data/") {
		return nil, errors.New("invalid SF district data URL")
	}
	var districts []shopSFDistrict
	if err := shopSFRequest(ctx, client, districtURL, "", nil, &districts); err != nil {
		return nil, fmt.Errorf("SF district list (%s): %w", locale, err)
	}
	var cities []string
	for _, district := range districts {
		if district.Name != province {
			continue
		}
		for _, city := range district.Cities {
			if city.Name != province {
				continue
			}
			for _, county := range city.Counties {
				cities = append(cities, county.Name)
			}
		}
	}
	if len(cities) < 18 || len(cities) > 32 {
		return nil, errors.New("incomplete SF district list")
	}

	points := make(map[string]config.ShopSFPickupPoint)
	excluded := make(map[string]bool)
	endpoint := shopSFSearch + "?" + url.Values{"lang": {locale}, "region": {"hk"}, "translate": {locale}}.Encode()
	for _, city := range cities {
		payload := map[string]string{"province": province, "city": city, "district": "", "locationCode": "852", "serviceType": "1|4|6", "keyWord": "", "bizTypeCodes": "7"}
		var response struct {
			Success bool           `json:"success"`
			Result  []shopSFRecord `json:"result"`
		}
		if err := shopSFRequest(ctx, client, endpoint, locale, payload, &response); err != nil {
			return nil, fmt.Errorf("SF network (%s, %s): %w", locale, city, err)
		}
		if !response.Success || response.Result == nil || len(response.Result) >= 1000 {
			return nil, fmt.Errorf("incomplete SF network (%s, %s)", locale, city)
		}
		for _, row := range response.Result {
			p := row.point(city)
			if p.Code == "" {
				continue
			}
			previous, exists := points[p.Code]
			if shopSFUnavailable.MatchString(p.NameZH+" "+p.AddressZH+" "+row.Note) || (exists && previous != p) {
				excluded[p.Code] = true
			}
			points[p.Code] = p
		}
	}
	for code := range excluded {
		delete(points, code)
	}
	return points, nil
}

func (r shopSFRecord) point(city string) config.ShopSFPickupPoint {
	var pointType string
	switch r.StoreType {
	case "1", "4":
		pointType = "station"
	case "6":
		pointType = "locker"
	}
	if pointType == "" || !strings.Contains(","+r.Services+",", ",7,") {
		return config.ShopSFPickupPoint{}
	}
	lat, latErr := r.Latitude.Float64()
	lon, lonErr := r.Longitude.Float64()
	if latErr != nil || lonErr != nil {
		return config.ShopSFPickupPoint{}
	}
	p := []config.ShopSFPickupPoint{{Code: r.Code, Type: pointType, NameZH: strings.Join(strings.Fields(r.Name), " "),
		AddressZH: strings.Join(strings.Fields(r.Address), " "), District: city, Region: shopSFRegion(city), Latitude: lat, Longitude: lon}}
	text := p[0].NameZH + " " + p[0].AddressZH + " " + r.Note
	if shopSFResidents.MatchString(text) {
		p[0].Access = "residents"
	} else if shopSFRestricted.MatchString(text) {
		p[0].Access = "restricted"
	}
	if config.ValidateShopSFPickupPoints(p) != nil {
		return config.ShopSFPickupPoint{}
	}
	return p[0]
}

func shopSFRequest(ctx context.Context, client *http.Client, endpoint, locale string, payload map[string]string, output any) error {
	method := http.MethodGet
	var body io.Reader
	if payload != nil {
		method = http.MethodPost
		encoded, err := json.Marshal(payload)
		if err != nil {
			return err
		}
		body = bytes.NewReader(encoded)
	}
	request, err := http.NewRequestWithContext(ctx, method, endpoint, body)
	if err != nil {
		return err
	}
	request.Header.Set("Accept", "application/json")
	if method == http.MethodPost {
		request.Header.Set("Content-Type", "application/json")
		request.Header.Set("Referer", shopSFOrigin+"/hk/"+locale+"/store")
	}
	response, err := client.Do(request)
	if err != nil {
		return err
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return fmt.Errorf("unexpected HTTP %d", response.StatusCode)
	}
	return json.NewDecoder(io.LimitReader(response.Body, 4<<20)).Decode(output)
}
