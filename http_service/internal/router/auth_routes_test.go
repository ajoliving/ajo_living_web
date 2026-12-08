/*
 * Authentication route contract tests.
 * 1. Verify the unified login endpoint remains registered.
 * 2. Keep legacy authentication routes available for compatibility.
 */
package router

import (
	"bytes"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"

	"ajoliving_web/http_service/internal/config"
	"ajoliving_web/http_service/internal/handler"
	"ajoliving_web/http_service/internal/middleware"
	"ajoliving_web/http_service/internal/model"
	"ajoliving_web/http_service/internal/service"
	"ajoliving_web/http_service/internal/utils"
)

// 1. TestRegisterAuthRoutesIncludesUnifiedLogin verifies the public route contract.
func TestRegisterAuthRoutesIncludesUnifiedLogin(t *testing.T) {
	engine := gin.New()
	registerAuthRoutes(
		engine.Group("/api/v1"),
		handler.NewAuthHandler(nil),
		func(c *gin.Context) { c.Next() },
		middleware.NewInMemoryLimiter(),
	)

	routes := make(map[string]bool)
	for _, route := range engine.Routes() {
		routes[route.Method+" "+route.Path] = true
	}
	for _, route := range []string{
		"POST /api/v1/auth/registration/availability",
		"POST /api/v1/auth/login",
		"POST /api/v1/auth/email/login",
		"POST /api/v1/auth/username/login",
		"POST /api/v1/auth/phone/login",
		"POST /api/v1/auth/ismart/login",
		"POST /api/v1/auth/refresh",
	} {
		if !routes[route] {
			t.Fatalf("expected route %s", route)
		}
	}
}

func TestChangePasswordUsesTheConfiguredLoginProvider(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	sqlDB, err := db.DB()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = sqlDB.Close() })
	if err := db.AutoMigrate(&model.User{}, &model.UserCredential{}, &model.UserProfile{}, &model.UserIsmartAccount{}); err != nil {
		t.Fatal(err)
	}
	user := model.User{PublicID: utils.NewPublicID(), PhoneCountryCode: "+852", PhoneNumber: "20000001", MemberStatus: "active"}
	if err := db.Create(&user).Error; err != nil {
		t.Fatal(err)
	}
	email := "password-change@example.invalid"
	oldPassword, newPassword := "old-login-password", "new-login-password"
	hash, err := utils.HashPassword(oldPassword)
	if err != nil {
		t.Fatal(err)
	}
	credential := model.UserCredential{UserID: user.ID, Email: &email, PasswordHash: hash, PasswordEncrypted: "old-encrypted-value"}
	if err := db.Create(&credential).Error; err != nil {
		t.Fatal(err)
	}
	cfg := &config.Config{AppEnv: "test", LocalTestLogin: true, JWTSecret: "change-password-fixture-key"}
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	runtime := &service.Runtime{Config: cfg, DB: db, Now: time.Now, Logger: log}
	deps := &Dependencies{Config: cfg, Runtime: runtime, Logger: log, AuthService: service.NewAuthService(runtime), IsmartExternalService: service.NewIsmartExternalService(runtime)}
	engine := New(deps)
	type passwordResponse struct {
		Code    string `json:"code"`
		Message string `json:"message"`
		Errors  []struct {
			Field  string `json:"field"`
			Reason string `json:"reason"`
		} `json:"errors"`
		Data struct {
			AccessToken     string `json:"access_token"`
			PasswordChanged bool   `json:"password_changed"`
		} `json:"data"`
	}
	var response passwordResponse
	post := func(path, token string, body any, wantStatus int) {
		t.Helper()
		payload, err := json.Marshal(body)
		if err != nil {
			t.Fatal(err)
		}
		req := httptest.NewRequest(http.MethodPost, "/api/v1"+path, bytes.NewReader(payload))
		req.Header.Set("Content-Type", "application/json")
		if token != "" {
			req.Header.Set("Authorization", "Bearer "+token)
		}
		w := httptest.NewRecorder()
		engine.ServeHTTP(w, req)
		if w.Code != wantStatus {
			t.Fatalf("%s status = %d, want %d", path, w.Code, wantStatus)
		}
		response = passwordResponse{}
		if err := json.Unmarshal(w.Body.Bytes(), &response); err != nil {
			t.Fatal(err)
		}
	}
	change := service.PasswordChangeParams{OldPassword: "wrong-password", NewPassword: newPassword, NewPasswordConfirm: newPassword}
	post("/me/change-password", "", change, http.StatusUnauthorized)
	post("/auth/login", "", map[string]string{"identifier": email, "password": oldPassword}, http.StatusOK)
	token := response.Data.AccessToken
	post("/me/change-password", token, change, http.StatusBadRequest)
	if len(response.Errors) != 1 || response.Errors[0].Field != "old_password" || response.Errors[0].Reason != "incorrect" {
		t.Fatalf("unexpected wrong-password response: %+v", response.Errors)
	}
	change.OldPassword, change.NewPasswordConfirm = oldPassword, "different-password"
	post("/me/change-password", token, change, http.StatusBadRequest)
	if len(response.Errors) != 1 || response.Errors[0].Reason != "mismatch" {
		t.Fatalf("unexpected confirmation response: %+v", response.Errors)
	}
	change.NewPasswordConfirm = newPassword
	post("/me/change-password", token, change, http.StatusOK)
	if !response.Data.PasswordChanged {
		t.Fatal("password change was not confirmed")
	}
	post("/auth/login", "", map[string]string{"identifier": email, "password": oldPassword}, http.StatusBadRequest)
	post("/auth/login", "", map[string]string{"identifier": email, "password": newPassword}, http.StatusOK)
	if err := db.First(&credential, user.ID).Error; err != nil || credential.PasswordEncrypted != "" {
		t.Fatal("local credential retained an encrypted copy")
	}

	cfg.LocalTestLogin = false
	engine = New(deps)
	post("/me/change-password", token, change, http.StatusUnauthorized)
	if response.Message != "ismart login is required" {
		t.Fatalf("standard mode did not use iSmart: %s", response.Message)
	}
}
