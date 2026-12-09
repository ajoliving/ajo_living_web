/* Staff-only device registry operations. */
package handler

import (
	"encoding/json"
	"io"
	"net/http"

	"ajoliving_web/http_service/internal/errcode"
	"github.com/gin-gonic/gin"
)

func (h *SecurityICCTVHandler) DoorbellAdmin(c *gin.Context) {
	operation := ""
	switch {
	case c.Request.Method == http.MethodGet && c.Param("deviceID") != "":
		operation = "secret"
	case c.Request.Method == http.MethodGet:
		operation = "list"
	case c.Request.Method == http.MethodPost && c.Param("deviceID") == "":
		operation = "create"
	case c.Request.Method == http.MethodPatch:
		operation = "update"
	case c.Request.Method == http.MethodPost && c.Param("deviceID") != "" && c.FullPath() == "/api/v1/staff/doorbells/:deviceID/grants":
		operation = "grant"
	case c.Request.Method == http.MethodDelete:
		operation = "revoke"
	case c.Request.Method == http.MethodPost && c.Param("deviceID") != "":
		operation = "pairing"
	default:
		errcode.WriteError(c, errcode.New(errcode.CodeValidationError, "invalid operation"))
		return
	}
	var input json.RawMessage
	if operation == "create" || operation == "update" || operation == "grant" || operation == "revoke" {
		body, err := io.ReadAll(io.LimitReader(c.Request.Body, 64*1024))
		if err != nil || !json.Valid(body) {
			errcode.WriteError(c, errcode.New(errcode.CodeValidationError, "invalid request"))
			return
		}
		input = body
	}
	result, err := h.securityICCTVService.DoorbellAdmin(c.Request.Context(), operation, c.Param("deviceID"), input)
	if err != nil {
		errcode.WriteError(c, err)
		return
	}
	c.Header("Cache-Control", "no-store")
	errcode.Success(c, result)
}
