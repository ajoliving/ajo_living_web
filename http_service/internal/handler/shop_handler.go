// HTTP handlers for shop customers and staff.
package handler

import (
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"

	"ajoliving_web/http_service/internal/errcode"
	"ajoliving_web/http_service/internal/model"
	"ajoliving_web/http_service/internal/service"
)

type ShopHandler struct{ Service *service.ShopService }

func (h ShopHandler) Catalogue(staff bool) gin.HandlerFunc {
	return func(c *gin.Context) {
		page, _ := parsePagination(c)
		data, err := h.Service.Catalogue(c.Request.Context(), staff, c.Query("q"), c.Query("category"), page)
		writeShopResponse(c, data, err)
	}
}

func (h ShopHandler) Product(c *gin.Context) {
	data, err := h.Service.Product(c.Request.Context(), c.Param("id"))
	writeShopResponse(c, data, err)
}

func (h ShopHandler) SaveProduct(c *gin.Context) {
	var input service.ShopProductInput
	if !bindShopInput(c, &input) {
		return
	}
	data, err := h.Service.SaveProduct(c.Request.Context(), c.Param("id"), input)
	writeShopResponse(c, data, err)
}

func (h ShopHandler) Checkout(c *gin.Context) {
	var input service.ShopCheckout
	if !bindShopInput(c, &input) {
		return
	}
	data, err := h.Service.PlaceOrder(c.Request.Context(), currentUser(c).UserID, input)
	writeShopResponse(c, data, err)
}

func (h ShopHandler) Orders(staff bool) gin.HandlerFunc {
	return func(c *gin.Context) {
		page, _ := parsePagination(c)
		data, err := h.Service.Orders(c.Request.Context(), staff, currentUser(c).UserID, page)
		writeShopResponse(c, data, err)
	}
}

func (h ShopHandler) Order(c *gin.Context) {
	data, err := h.Service.Order(c.Request.Context(), currentUser(c).UserID, c.Param("id"))
	writeShopResponse(c, data, err)
}

func (h ShopHandler) CancelOrder(c *gin.Context) {
	data, err := h.Service.UpdateOrder(c.Request.Context(), false, currentUser(c).UserID, c.Param("id"), model.ShopOrderCancelled, "")
	writeShopResponse(c, data, err)
}

func (h ShopHandler) UpdateOrder(c *gin.Context) {
	var input struct {
		Status   string `json:"status"`
		Tracking string `json:"tracking"`
	}
	if !bindShopInput(c, &input) {
		return
	}
	data, err := h.Service.UpdateOrder(c.Request.Context(), true, currentUser(c).UserID, c.Param("id"), input.Status, strings.TrimSpace(input.Tracking))
	writeShopResponse(c, data, err)
}

func bindShopInput(c *gin.Context, input any) bool {
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 64<<10)
	if err := c.ShouldBindJSON(input); err != nil {
		errcode.WriteError(c, errcode.New(errcode.CodeValidationError, "invalid shop request"))
		return false
	}
	return true
}

func writeShopResponse(c *gin.Context, data any, err error) {
	c.Header("Cache-Control", "no-store")
	if err != nil {
		errcode.WriteError(c, err)
		return
	}
	errcode.Success(c, data)
}
