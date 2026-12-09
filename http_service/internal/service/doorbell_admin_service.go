/* Staff-only provisioning proxy for the private doorbell gateway. */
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
	"strings"
	"time"

	"ajoliving_web/http_service/internal/errcode"
	"ajoliving_web/http_service/internal/model"
	"strconv"
)

func (s *SecurityICCTVService) DoorbellAdmin(ctx context.Context, operation string, id string, input json.RawMessage) (json.RawMessage, error) {
	base := strings.TrimRight(os.Getenv("DOORBELL_SERVICE_URL"), "/")
	key := os.Getenv("DOORBELL_SERVICE_KEY")
	if base == "" || len(key) < 32 {
		return nil, errcode.New(errcode.CodeInternalError, "doorbell service is not configured")
	}
	if strings.ContainsAny(id, "/\\") || len(id) > 128 {
		return nil, errcode.New(errcode.CodeValidationError, "invalid device ID")
	}
	method, path := "", ""
	switch operation {
	case "list":
		method, path = http.MethodGet, "/api/service/admin/devices"
	case "create":
		method, path = http.MethodPost, "/api/service/devices"
	case "update":
		method, path = http.MethodPatch, "/api/service/admin/devices/"+url.PathEscape(id)
	case "secret":
		method, path = http.MethodGet, "/api/service/admin/devices/"+url.PathEscape(id)+"/secret"
	case "pairing":
		method, path = http.MethodPost, "/api/service/admin/devices/"+url.PathEscape(id)+"/pairing"
	case "grants":
		method, path = http.MethodGet, "/api/service/admin/devices/"+url.PathEscape(id)+"/grants"
	case "grant", "revoke":
		var data struct {
			PublicID   string `json:"public_id"`
			BuildingID string `json:"building_id"`
		}
		if json.Unmarshal(input, &data) != nil || strings.TrimSpace(data.PublicID) == "" || strings.TrimSpace(data.BuildingID) == "" {
			return nil, errcode.New(errcode.CodeValidationError, "user and building required")
		}
		var user model.User
		if err := s.runtime.DB.WithContext(ctx).Where("public_id = ?", strings.TrimSpace(data.PublicID)).First(&user).Error; err != nil {
			return nil, errcode.New(errcode.CodeNotFound, "user not found")
		}
		if operation == "grant" {
			if user.MemberStatus != "active" {
				return nil, errcode.New(errcode.CodeAuthForbidden, "user is not active")
			}
			if _, _, _, err := s.resolveBuildingAccess(ctx, user.ID, data.BuildingID); err != nil {
				return nil, err
			}
		}
		input, _ = json.Marshal(map[string]string{"subject": strconv.FormatInt(user.ID, 10), "building_id": strings.TrimSpace(data.BuildingID)})
		method, path = http.MethodPost, "/api/service/admin/devices/"+url.PathEscape(id)+"/grants"
		if operation == "revoke" {
			method = http.MethodDelete
		}
	default:
		return nil, errcode.New(errcode.CodeValidationError, "invalid operation")
	}
	if (operation == "update" || operation == "secret" || operation == "pairing" || operation == "grants" || operation == "grant" || operation == "revoke") && id == "" {
		return nil, errcode.New(errcode.CodeValidationError, "device ID required")
	}
	req, err := http.NewRequestWithContext(ctx, method, base+path, bytes.NewReader(input))
	if err != nil {
		return nil, errcode.New(errcode.CodeInternalError, "invalid doorbell configuration")
	}
	req.Header.Set("Authorization", "Bearer "+key)
	req.Header.Set("Content-Type", "application/json")
	response, err := (&http.Client{Timeout: 10 * time.Second}).Do(req)
	if err != nil {
		return nil, errcode.New(errcode.CodeInternalError, "doorbell service unavailable")
	}
	defer response.Body.Close()
	data, err := io.ReadAll(io.LimitReader(response.Body, 1<<20))
	if err != nil {
		return nil, errcode.New(errcode.CodeInternalError, "invalid doorbell service response")
	}
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		switch response.StatusCode {
		case http.StatusBadRequest:
			return nil, errcode.New(errcode.CodeValidationError, "invalid device fields")
		case http.StatusNotFound:
			return nil, errcode.New(errcode.CodeNotFound, "device not found")
		case http.StatusConflict:
			return nil, errcode.New(errcode.CodeIdempotencyConflict, "device already exists or is already bound")
		default:
			return nil, errcode.New(errcode.CodeInternalError, fmt.Sprintf("doorbell service returned %d", response.StatusCode))
		}
	}
	if !json.Valid(data) {
		return nil, errcode.New(errcode.CodeInternalError, "invalid doorbell service response")
	}
	if operation == "grants" {
		var result struct {
			Subjects   []string `json:"subjects"`
			BuildingID string   `json:"building_id"`
		}
		if json.Unmarshal(data, &result) != nil {
			return nil, errcode.New(errcode.CodeInternalError, "invalid grants response")
		}
		users := make([]map[string]string, 0, len(result.Subjects))
		for _, subject := range result.Subjects {
			userID, err := strconv.ParseInt(subject, 10, 64)
			if err != nil {
				continue
			}
			var user model.User
			if s.runtime.DB.WithContext(ctx).First(&user, userID).Error != nil {
				continue
			}
			var profile model.UserProfile
			_ = s.runtime.DB.WithContext(ctx).Where("user_id = ?", userID).First(&profile).Error
			users = append(users, map[string]string{"public_id": user.PublicID, "display_name": profile.DisplayName})
		}
		return json.Marshal(map[string]any{"users": users, "building_id": result.BuildingID})
	}
	return json.RawMessage(data), nil
}
