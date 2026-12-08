// Shop API routes use existing member and staff authorization.
package router

import (
	"strconv"
	"time"

	"github.com/gin-gonic/gin"

	"ajoliving_web/http_service/internal/handler"
	"ajoliving_web/http_service/internal/middleware"
	"ajoliving_web/http_service/internal/service"
)

func registerShopRoutes(api *gin.RouterGroup, runtime *service.Runtime, limiter *middleware.InMemoryLimiter, requireMember, requireStaff gin.HandlerFunc) {
	h := handler.ShopHandler{Service: service.NewShopServiceWithRuntime(runtime)}
	api.GET("/shop/products", h.Catalogue(false))
	api.GET("/shop/products/:id", h.Product)
	api.POST("/shop/products/:id/view", limiter.Limit(60, time.Minute, func(c *gin.Context) string {
		return "shop_product_view:" + c.ClientIP()
	}), h.ProductView)
	api.GET("/shop/legacy-products/:id", h.LegacyProduct)
	api.GET("/shop/payment-options", h.PaymentOptions)
	api.GET("/shop/fulfilment", h.Fulfilment)
	api.GET("/shop/sf-pickup-points", h.SFPickupPoints)
	api.POST("/shop/payments/easylink/notify", h.PaymentNotify)
	guest := api.Group("/shop/guest-orders")
	guest.POST("", limiter.Limit(8, time.Minute, func(c *gin.Context) string {
		return "shop_guest_checkout:" + c.ClientIP()
	}), h.GuestCheckout)
	guest.GET("/:id", limiter.Limit(30, time.Minute, func(c *gin.Context) string {
		return "shop_guest_lookup:" + c.ClientIP()
	}), h.GuestOrder)
	guest.POST("/:id/payment", limiter.Limit(20, time.Minute, func(c *gin.Context) string {
		return "shop_guest_payment:" + c.ClientIP()
	}), h.GuestPayment)
	guest.POST("/:id/cancel", limiter.Limit(20, time.Minute, func(c *gin.Context) string {
		return "shop_guest_cancel:" + c.ClientIP()
	}), h.GuestCancel)
	member := api.Group("/me/shop", requireMember)
	member.GET("/loyalty", h.Loyalty)
	member.POST("/orders", limiter.Limit(10, time.Minute, func(c *gin.Context) string {
		return "shop_checkout:" + strconv.FormatInt(middleware.GetCurrentUser(c).UserID, 10)
	}), h.Checkout)
	member.GET("/orders", h.Orders(false))
	member.GET("/orders/:id", h.Order)
	member.POST("/orders/:id/payment", limiter.Limit(20, time.Minute, func(c *gin.Context) string {
		return "shop_payment:" + strconv.FormatInt(middleware.GetCurrentUser(c).UserID, 10)
	}), h.Payment)
	member.POST("/orders/:id/cancel", h.CancelOrder)
	staff := api.Group("/staff/shop", requireStaff)
	staff.GET("/products", h.Catalogue(true))
	staff.POST("/products", h.SaveProduct)
	staff.PUT("/products/:id", h.SaveProduct)
	staff.POST("/categories", h.SaveCategory)
	staff.PUT("/categories/:id", h.SaveCategory)
	staff.GET("/orders", h.Orders(true))
	staff.PUT("/fulfilment", h.SaveFulfilment)
	staff.GET("/loyalty", h.LoyaltySettings)
	staff.PUT("/loyalty", h.SaveLoyaltySettings)
	staff.PATCH("/orders/:id", h.UpdateOrder)
	staff.POST("/orders/:id/refund", limiter.Limit(20, time.Minute, func(c *gin.Context) string {
		return "shop_refund:" + strconv.FormatInt(middleware.GetCurrentUser(c).UserID, 10)
	}), h.RefundOrder)
}
