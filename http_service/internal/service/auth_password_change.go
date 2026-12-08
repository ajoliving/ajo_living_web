package service

import (
	"context"
	"errors"
	"strings"
	"unicode/utf8"

	"gorm.io/gorm"
	"gorm.io/gorm/logger"

	"ajoliving_web/http_service/internal/errcode"
	"ajoliving_web/http_service/internal/model"
	"ajoliving_web/http_service/internal/utils"
)

type PasswordChangeParams struct {
	OldPassword        string `json:"old_password"`
	NewPassword        string `json:"new_password"`
	NewPasswordConfirm string `json:"new_password_confirm"`
}

// ChangeLocalTestPassword changes the same credential used by isolated email login.
func (s *AuthService) ChangeLocalTestPassword(ctx context.Context, userID int64, params PasswordChangeParams) error {
	if !s.runtime.Config.LocalTestLogin {
		return errcode.New(errcode.CodeAuthForbidden, "local test password change is unavailable")
	}
	current := strings.TrimSpace(params.OldPassword)
	if current == "" {
		return passwordFieldError("old_password", "required", "current password is required")
	}
	if length := utf8.RuneCountInString(params.NewPassword); length < 8 || length > 256 || params.NewPassword != strings.TrimSpace(params.NewPassword) {
		return passwordFieldError("new_password", "invalid_format", "new password must have 8 to 256 characters and no leading or trailing spaces")
	}
	if params.NewPassword != params.NewPasswordConfirm {
		return passwordFieldError("new_password_confirm", "mismatch", "new passwords do not match")
	}

	db := s.runtime.DB.WithContext(ctx)
	var credential model.UserCredential
	err := db.Select("user_id", "email", "password_hash").First(&credential, userID).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return errcode.New(errcode.CodeAuthForbidden, "local login credential is unavailable")
	}
	if err != nil {
		return errcode.New(errcode.CodeInternalError, "failed to load local login credential")
	}
	if credential.Email == nil || !isValidEmail(*credential.Email) || credential.PasswordHash == "" {
		return errcode.New(errcode.CodeAuthForbidden, "local login credential is unavailable")
	}
	if !utils.VerifyPassword(current, credential.PasswordHash) {
		return passwordFieldError("old_password", "incorrect", "current password is incorrect")
	}

	passwordHash, err := utils.HashPassword(params.NewPassword)
	if err != nil {
		return errcode.New(errcode.CodeInternalError, "failed to prepare local password")
	}
	// Match the verified hash so concurrent submissions cannot overwrite a newer password.
	// Keep credential hashes out of SQL logs, including on slow or failed writes.
	result := db.Session(&gorm.Session{Logger: db.Logger.LogMode(logger.Silent)}).
		Model(&model.UserCredential{}).Where("user_id = ? AND password_hash = ?", userID, credential.PasswordHash).
		Updates(map[string]any{"password_hash": passwordHash, "password_encrypted": ""})
	if result.Error != nil {
		return errcode.New(errcode.CodeInternalError, "failed to update local password")
	}
	if result.RowsAffected != 1 {
		return passwordFieldError("old_password", "incorrect", "current password is no longer valid")
	}
	return nil
}

func passwordFieldError(field, reason, message string) error {
	return errcode.NewWithFields(errcode.CodeValidationError, message, []errcode.FieldError{{Field: field, Reason: reason}})
}
