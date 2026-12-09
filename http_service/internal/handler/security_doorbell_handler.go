/* Member doorbell routes enforce AJO authentication and building access. */
package handler

import (
	"ajoliving_web/http_service/internal/errcode"
	"ajoliving_web/http_service/internal/service"
	"github.com/gin-gonic/gin"
)

func (h *SecurityICCTVHandler) Doorbell(c *gin.Context) {
	user := currentUser(c)
	if user == nil {
		errcode.WriteError(c, errcode.New(errcode.CodeAuthRequired, "login is required"))
		return
	}
	operation := c.Param("operation")
	input := service.DoorbellRequest{BuildingID: c.Query("building_id")}
	if c.Request.Method == "POST" {
		if err := c.ShouldBindJSON(&input); err != nil {
			errcode.WriteError(c, errcode.New(errcode.CodeValidationError, "invalid request"))
			return
		}
	}
	if (c.Request.Method == "GET" && operation != "list") || (c.Request.Method == "POST" && operation != "ticket") {
		errcode.WriteError(c, errcode.New(errcode.CodeAuthForbidden, "invalid operation"))
		return
	}
	result, err := h.securityICCTVService.DoorbellRequest(c.Request.Context(), user.UserID, operation, input)
	if err != nil {
		errcode.WriteError(c, err)
		return
	}
	errcode.Success(c, result)
}
