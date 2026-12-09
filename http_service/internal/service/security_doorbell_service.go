/* Doorbell access through the member's visible building and building-level access. */
package service

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"

	"ajoliving_web/http_service/internal/errcode"
)

// DoorbellRequest is sent only to the configured trusted doorbell service.
type DoorbellRequest struct {
	BuildingID  string `json:"building_id"`
	DeviceID    string `json:"device_id"`
	PairingCode string `json:"pairing_code"`
}

func (s *SecurityICCTVService) DoorbellRequest(ctx context.Context, userID int64, operation string, input DoorbellRequest) (json.RawMessage, error) {
	_, building, _, err := s.resolveBuildingAccess(ctx, userID, input.BuildingID)
	if err != nil {
		return nil, err
	}
	base := strings.TrimRight(os.Getenv("DOORBELL_SERVICE_URL"), "/")
	secret := os.Getenv("DOORBELL_SERVICE_KEY")
	if base == "" || len(secret) < 32 {
		return nil, errcode.New(errcode.CodeInternalError, "doorbell service is not configured")
	}
	endpoint, method := "", http.MethodPost
	subject := strconv.FormatInt(userID, 10)
	payload := map[string]string{"building_id": building, "device_id": input.DeviceID, "subject": subject}
	switch operation {
	case "list":
		method = http.MethodGet
		endpoint = "/api/service/devices?" + url.Values{"building_id": {building}, "subject": {subject}}.Encode()
	case "ticket":
		// Check that the selected device belongs to this visible building.
		list, listErr := s.DoorbellRequest(ctx, userID, "list", DoorbellRequest{BuildingID: building})
		if listErr != nil {
			return nil, listErr
		}
		var result struct {
			Devices []struct {
				ID string `json:"id"`
			} `json:"devices"`
		}
		if json.Unmarshal(list, &result) != nil {
			return nil, errcode.New(errcode.CodeInternalError, "invalid doorbell response")
		}
		found := false
		for _, dev := range result.Devices {
			if dev.ID == input.DeviceID {
				found = true
				break
			}
		}
		if !found {
			return nil, errcode.New(errcode.CodeAuthForbidden, "doorbell is not available")
		}
		endpoint = "/api/service/tickets"
	default:
		return nil, errcode.New(errcode.CodeInternalError, "invalid doorbell operation")
	}
	encoded, _ := json.Marshal(payload)
	req, err := http.NewRequestWithContext(ctx, method, base+endpoint, bytes.NewReader(encoded))
	if err != nil {
		return nil, errcode.New(errcode.CodeInternalError, "invalid doorbell configuration")
	}
	req.Header.Set("Authorization", "Bearer "+secret)
	req.Header.Set("Content-Type", "application/json")
	res, err := (&http.Client{Timeout: 10 * time.Second}).Do(req)
	if err != nil {
		return nil, errcode.New(errcode.CodeInternalError, "doorbell service unavailable")
	}
	defer res.Body.Close()
	data, err := io.ReadAll(io.LimitReader(res.Body, 1<<20))
	if err != nil {
		return nil, errcode.New(errcode.CodeInternalError, "invalid doorbell service response")
	}
	if res.StatusCode < 200 || res.StatusCode >= 300 {
		if res.StatusCode == http.StatusForbidden {
			return nil, errcode.New(errcode.CodeAuthForbidden, "doorbell access denied")
		}
		return nil, errcode.New(errcode.CodeInternalError, fmt.Sprintf("doorbell service returned %d", res.StatusCode))
	}
	if !json.Valid(data) {
		return nil, errcode.New(errcode.CodeInternalError, "invalid doorbell service response")
	}
	if operation == "ticket" {
		var ticket struct {
			Ticket string `json:"ticket"`
		}
		if json.Unmarshal(data, &ticket) != nil || ticket.Ticket == "" {
			return nil, errcode.New(errcode.CodeInternalError, "invalid doorbell ticket")
		}
		publicURL, parseErr := url.Parse(os.Getenv("DOORBELL_PUBLIC_URL"))
		if parseErr != nil || publicURL.Scheme != "https" || publicURL.Host == "" || publicURL.User != nil || publicURL.RawQuery != "" || publicURL.Fragment != "" {
			return nil, errcode.New(errcode.CodeInternalError, "secure doorbell public URL is not configured")
		}
		publicURL.Path = strings.TrimRight(publicURL.Path, "/") + "/viewer/" + input.DeviceID
		publicURL.RawQuery = url.Values{"ticket": {ticket.Ticket}}.Encode()
		return json.Marshal(map[string]string{"viewer_url": publicURL.String()})
	}
	return json.RawMessage(data), nil
}
