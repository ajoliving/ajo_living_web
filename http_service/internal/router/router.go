/*
 * HTTP router registration.
 * 1. Compose handlers, middleware, and module-based route groups.
 * 2. Keep routing concerns isolated from business services.
 * 3. Keep module boundaries in code aligned with the API document.
 */
package router

import (
	"log/slog"
	"time"

	"github.com/gin-gonic/gin"

	"ajoliving_web/http_service/internal/config"
	"ajoliving_web/http_service/internal/handler"
	"ajoliving_web/http_service/internal/middleware"
	"ajoliving_web/http_service/internal/service"
)

// 1. Dependencies groups objects required to build the router.
type Dependencies struct {
	Config                       *config.Config
	Runtime                      *service.Runtime
	Logger                       *slog.Logger
	AuthService                  *service.AuthService
	UserService                  *service.UserService
	StaffService                 *service.StaffService
	UploadService                *service.UploadService
	HomeContentService           *service.HomeContentService
	POSBuildingService           *service.POSBuildingService
	POSPaymentService            *service.POSPaymentService
	IsmartExternalService        *service.IsmartExternalService
	IsmartSubaccountAuthService  *service.IsmartSubaccountAuthorizationService
	BuildingAuthorizationService *service.BuildingAuthorizationService
	SecurityICCTVService         *service.SecurityICCTVService
	WalletService                *service.WalletService
	SecondhandService            *service.SecondhandService
	PropertyService              *service.PropertyService
	AgencyCompanyService         *service.AgencyCompanyService
	ChatService                  *service.ChatService
	NotificationService          *service.NotificationService
	SupermarketOfferService      *service.SupermarketOfferService
	MarketTrendService           *service.MarketTrendService
	RealtimeBroker               service.RealtimeBroker
}

// 2. New builds and returns the gin engine.
func New(deps *Dependencies) *gin.Engine {
	engine := gin.New()
	limiter := middleware.NewInMemoryLimiter()
	requireAuth := middleware.RequireAuth(deps.AuthService)
	requireActive := middleware.RequireActiveMember(deps.AuthService)
	requireStaff := middleware.RequireStaff(deps.AuthService)
	optionalAuth := middleware.OptionalAuth(deps.AuthService)

	engine.Use(middleware.CORS(deps.Config))
	engine.Use(middleware.RequestID())
	engine.Use(middleware.Recovery(deps.Logger))
	engine.Use(middleware.AccessLog(deps.Logger))

	healthHandler := handler.NewHealthHandler(deps.Runtime)
	authHandler := handler.NewAuthHandler(deps.AuthService)
	userHandler := handler.NewUserHandler(deps.UserService)
	staffHandler := handler.NewStaffHandler(deps.StaffService)
	uploadHandler := handler.NewUploadHandler(deps.UploadService)
	homeContentHandler := handler.NewHomeContentHandler(deps.HomeContentService)
	posBuildingHandler := handler.NewPOSBuildingHandler(deps.POSBuildingService, deps.POSPaymentService)
	posPaymentHandler := handler.NewPOSPaymentHandler(deps.POSPaymentService)
	ismartHandler := handler.NewIsmartExternalHandler(deps.IsmartExternalService)
	ismartSubaccountAuthHandler := handler.NewIsmartSubaccountAuthorizationHandler(deps.IsmartSubaccountAuthService)
	buildingAuthorizationHandler := handler.NewBuildingAuthorizationHandler(deps.BuildingAuthorizationService)
	securityICCTVHandler := handler.NewSecurityICCTVHandler(deps.SecurityICCTVService)
	walletHandler := handler.NewWalletHandler(deps.WalletService)
	staffWalletHandler := handler.NewStaffWalletHandler(deps.WalletService)
	secondhandHandler := handler.NewSecondhandHandler(deps.SecondhandService)
	propertyHandler := handler.NewPropertyHandler(deps.PropertyService)
	agencyCompanyHandler := handler.NewAgencyCompanyHandler(deps.AgencyCompanyService)
	staffListingHandler := handler.NewStaffListingHandler(deps.SecondhandService, deps.PropertyService)
	realtimeHub := handler.NewRealtimeHub(deps.RealtimeBroker, deps.ChatService)
	chatHandler := handler.NewChatHandler(deps.ChatService, realtimeHub)
	realtimeHandler := handler.NewRealtimeHandler(deps.AuthService, deps.ChatService, realtimeHub, deps.Config)
	notificationHandler := handler.NewNotificationHandler(deps.NotificationService)
	supermarketOfferHandler := handler.NewSupermarketOfferHandler(deps.SupermarketOfferService)
	marketTrendHandler := handler.NewMarketTrendHandler(deps.MarketTrendService)

	api := engine.Group("/api/v1")
	homeEnvironment := handler.HomeEnvironmentHandler{Service: service.NewHomeEnvironmentService(deps.Runtime, deps.IsmartExternalService)}
	api.GET("/home/environment", middleware.NewInMemoryLimiter().Limit(60, time.Minute, func(c *gin.Context) string { return c.ClientIP() }), optionalAuth, homeEnvironment.Read)
	registerPublicRoutes(api, healthHandler, userHandler, homeContentHandler, walletHandler, secondhandHandler, propertyHandler, supermarketOfferHandler, marketTrendHandler, optionalAuth)
	registerPublicPOSPaymentRoutes(api, posBuildingHandler, walletHandler)
	registerPublicIsmartIntegrationRoutes(api, ismartHandler)
	registerAuthRoutes(api, authHandler, requireAuth, limiter)
	changePassword := ismartHandler.ChangePassword
	if deps.Config.LocalTestLogin {
		changePassword = authHandler.ChangeLocalTestPassword
	}
	registerPasswordChangeRoute(api, changePassword, requireActive, limiter)
	registerMemberRoutes(api, userHandler, secondhandHandler, propertyHandler, requireAuth, requireActive)
	registerAgencyCompanyMemberRoutes(api, agencyCompanyHandler, requireAuth)
	registerPOSPaymentRoutes(api, posBuildingHandler, posPaymentHandler, requireActive)
	registerIsmartRoutes(api, ismartHandler, requireActive)
	registerIsmartSubaccountAuthorizationRoutes(api, ismartSubaccountAuthHandler, requireActive)
	registerPublicIsmartSubaccountAuthorizationRoutes(api, ismartSubaccountAuthHandler)
	registerBuildingAuthorizationRoutes(api, buildingAuthorizationHandler, requireAuth)
	registerSecurityRoutes(api, securityICCTVHandler, requireActive)
	registerDoorbellAdminRoutes(api, securityICCTVHandler, requireStaff)
	registerWalletRoutes(api, walletHandler, requireActive)
	registerUploadRoutes(api, uploadHandler, requireAuth)
	registerSecondhandRoutes(api, secondhandHandler, requireActive)
	registerPropertyRoutes(api, propertyHandler, requireActive, limiter)
	registerContactRoutes(api, secondhandHandler, propertyHandler, chatHandler, requireActive, limiter)
	registerChatRoutes(api, chatHandler, requireActive, limiter)
	registerRealtimeRoutes(api, realtimeHandler, requireActive)
	registerNotificationRoutes(api, notificationHandler, requireActive)
	registerSupermarketMemberRoutes(api, supermarketOfferHandler, requireActive)
	registerStaffRoutes(api, staffHandler, staffWalletHandler, staffListingHandler, homeContentHandler, secondhandHandler, chatHandler, requireStaff)
	registerAgencyCompanyStaffRoutes(api, agencyCompanyHandler, requireStaff)
	registerStaffNoticeRoutes(api, notificationHandler, requireStaff)
	registerShopRoutes(api, deps.Runtime, limiter, requireActive, requireStaff)

	return engine
}
