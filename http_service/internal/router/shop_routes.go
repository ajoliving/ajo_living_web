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
	h := handler.ShopHandler{Service: service.NewShopService(runtime.DB)}
	api.GET("/shop/products", h.Catalogue(false))
	api.GET("/shop/products/:id", h.Product)
	member := api.Group("/me/shop", requireMember)
	member.POST("/orders", limiter.Limit(10, time.Minute, func(c *gin.Context) string {
		return "shop_checkout:" + strconv.FormatInt(middleware.GetCurrentUser(c).UserID, 10)
	}), h.Checkout)
	member.GET("/orders", h.Orders(false))
	member.GET("/orders/:id", h.Order)
	member.POST("/orders/:id/cancel", h.CancelOrder)
	staff := api.Group("/staff/shop", requireStaff)
	staff.GET("/products", h.Catalogue(true))
	staff.POST("/products", h.SaveProduct)
	staff.PUT("/products/:id", h.SaveProduct)
	staff.GET("/orders", h.Orders(true))
	staff.PATCH("/orders/:id", h.UpdateOrder)
}
