// HTTP handlers for shop customers and staff.
package handler

import (
	"errors"
	"io"
	"mime"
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
		category := c.Query("category")
		if id := c.Query("category_id"); id != "" {
			category = "id:" + id
		}
		var filter service.ShopCatalogueFilter
		if err := c.ShouldBindQuery(&filter); err != nil {
			writeShopResponse(c, nil, errcode.New(errcode.CodeValidationError, "invalid catalogue filters"))
			return
		}
		data, err := h.Service.CatalogueFiltered(c.Request.Context(), staff, c.Query("q"), category, page, filter)
		writeShopResponse(c, data, err)
	}
}

func (h ShopHandler) SaveCategory(c *gin.Context) {
	var input service.ShopCategoryInput
	if !bindShopInput(c, &input) {
		return
	}
	data, err := h.Service.SaveCategory(c.Request.Context(), c.Param("id"), input)
	writeShopResponse(c, data, err)
}

func (h ShopHandler) Product(c *gin.Context) {
	data, err := h.Service.Product(c.Request.Context(), c.Param("id"))
	writeShopResponse(c, data, err)
}

func (h ShopHandler) ProductView(c *gin.Context) {
	writeShopResponse(c, nil, h.Service.RecordProductView(c.Request.Context(), c.Param("id")))
}

func (h ShopHandler) Loyalty(c *gin.Context) {
	data, err := h.Service.Loyalty(c.Request.Context(), currentUser(c).UserID)
	writeShopResponse(c, data, err)
}

func (h ShopHandler) LoyaltySettings(c *gin.Context) {
	data, err := h.Service.LoyaltySettings(c.Request.Context())
	writeShopResponse(c, data, err)
}

func (h ShopHandler) SaveLoyaltySettings(c *gin.Context) {
	var input model.ShopLoyaltySettings
	if !bindShopInput(c, &input) {
		return
	}
	data, err := h.Service.SaveLoyaltySettings(c.Request.Context(), input)
	writeShopResponse(c, data, err)
}

func (h ShopHandler) LegacyProduct(c *gin.Context) {
	id, err := h.Service.ResolveSmartClubProduct(c.Request.Context(), c.Param("id"))
	writeShopResponse(c, gin.H{"id": id}, err)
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

func (h ShopHandler) Fulfilment(c *gin.Context) {
	data, err := h.Service.Fulfilment(c.Request.Context())
	writeShopResponse(c, data, err)
}

func (h ShopHandler) SaveFulfilment(c *gin.Context) {
	var input model.ShopFulfilmentSettings
	if !bindShopInput(c, &input) {
		return
	}
	data, err := h.Service.SaveFulfilment(c.Request.Context(), input)
	writeShopResponse(c, data, err)
}

func (h ShopHandler) SFPickupPoints(c *gin.Context) {
	c.Header("Cache-Control", "public, max-age=300")
	errcode.Success(c, h.Service.SFPickupPoints())
}

func (h ShopHandler) GuestCheckout(c *gin.Context) {
	var input service.ShopCheckout
	if !bindShopInput(c, &input) {
		return
	}
	data, err := h.Service.PlaceGuestOrder(c.Request.Context(), c.GetHeader("X-Shop-Guest-Token"), input)
	writeShopResponse(c, data, err)
}

func (h ShopHandler) GuestOrder(c *gin.Context) {
	data, err := h.Service.GuestOrder(c.Request.Context(), c.GetHeader("X-Shop-Guest-Token"), c.Param("id"))
	writeShopResponse(c, data, err)
}

func (h ShopHandler) GuestPayment(c *gin.Context) {
	data, err := h.Service.GuestPayment(c.Request.Context(), c.GetHeader("X-Shop-Guest-Token"), c.Param("id"))
	writeShopResponse(c, data, err)
}

func (h ShopHandler) GuestCancel(c *gin.Context) {
	data, err := h.Service.CancelGuestOrder(c.Request.Context(), c.GetHeader("X-Shop-Guest-Token"), c.Param("id"))
	writeShopResponse(c, data, err)
}

// 1. PaymentOptions advertises configured shop EasyLink channels.
func (h ShopHandler) PaymentOptions(c *gin.Context) {
	writeShopResponse(c, gin.H{"channels": h.Service.PaymentChannels()}, nil)
}

// 2. Payment starts or checks the current member's order payment.
func (h ShopHandler) Payment(c *gin.Context) {
	data, err := h.Service.StartOrCheckShopPayment(c.Request.Context(), currentUser(c).UserID, c.Param("id"))
	writeShopResponse(c, data, err)
}

// 3. PaymentNotify accepts an EasyLink form callback and returns the provider acknowledgement.
func (h ShopHandler) PaymentNotify(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	mediaType, _, err := mime.ParseMediaType(c.GetHeader("Content-Type"))
	if err != nil || mediaType != "application/x-www-form-urlencoded" {
		c.String(http.StatusBadRequest, "fail")
		return
	}
	raw, err := io.ReadAll(http.MaxBytesReader(c.Writer, c.Request.Body, 64<<10))
	if err != nil {
		c.String(http.StatusBadRequest, "fail")
		return
	}
	if err := h.Service.HandleShopPaymentNotify(c.Request.Context(), string(raw)); err != nil {
		var appErr *errcode.AppError
		if errors.As(err, &appErr) && (appErr.Code == errcode.CodeValidationError || appErr.Code == errcode.CodeNotFound) {
			c.String(http.StatusBadRequest, "fail")
			return
		}
		c.String(http.StatusInternalServerError, "fail")
		return
	}
	c.String(http.StatusOK, "success")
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

func (h ShopHandler) RefundOrder(c *gin.Context) {
	var input struct {
		Completed bool   `json:"completed"`
		Note      string `json:"note"`
	}
	if !bindShopInput(c, &input) {
		return
	}
	if !input.Completed {
		writeShopResponse(c, nil, errcode.New(errcode.CodeValidationError, "confirm that the manual refund is complete"))
		return
	}
	data, err := h.Service.RecordShopRefund(c.Request.Context(), currentUser(c).UserID, c.Param("id"), input.Note)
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
