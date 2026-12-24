// Package api provides HTTP handlers and routing for the PravaraMES API.
package api

import (
	"database/sql"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/redis/go-redis/v9"
	"github.com/sirupsen/logrus"

	"github.com/madfam-org/pravara-mes/apps/pravara-api/internal/auth"
	"github.com/madfam-org/pravara-mes/apps/pravara-api/internal/billing"
	"github.com/madfam-org/pravara-mes/apps/pravara-api/internal/config"
	"github.com/madfam-org/pravara-mes/apps/pravara-api/internal/db"
	"github.com/madfam-org/pravara-mes/apps/pravara-api/internal/db/repositories"
	"github.com/madfam-org/pravara-mes/apps/pravara-api/internal/dispatch"
	"github.com/madfam-org/pravara-mes/apps/pravara-api/internal/middleware"
	"github.com/madfam-org/pravara-mes/apps/pravara-api/internal/pubsub"
	"github.com/madfam-org/pravara-mes/apps/pravara-api/internal/services"
)

// RegisterRoutes sets up all API routes.
func RegisterRoutes(router *gin.Engine, database *db.DB, cfg *config.Config, log *logrus.Logger) {
	RegisterRoutesWithRecorder(router, database, cfg, log, nil, nil)
}

// RegisterRoutesWithPublisher sets up all API routes with an optional event publisher.
func RegisterRoutesWithPublisher(router *gin.Engine, database *db.DB, cfg *config.Config, log *logrus.Logger, publisher *pubsub.Publisher) {
	RegisterRoutesWithRecorder(router, database, cfg, log, publisher, nil)
}

// RoutesDeps holds optional dependencies for route registration.
type RoutesDeps struct {
	RedisClient *redis.Client
	OutboxRepo  *repositories.OutboxRepository
	WebhookRepo *repositories.WebhookRepository
	APIKeyRepo  *repositories.APIKeyRepository
	FeedRepo    *repositories.FeedRepository
	StatusDB    *sql.DB // raw *sql.DB for status handlers (no RLS)
	// --- fabrication dispatch (MES-1 §5-§7) ---
	Dispatch *dispatch.Service // nil: built from cfg (BuildDispatchService)
	// --- end fabrication dispatch ---
}

// RegisterRoutesWithRecorder sets up all API routes with optional event publisher and usage recorder.
func RegisterRoutesWithRecorder(router *gin.Engine, database *db.DB, cfg *config.Config, log *logrus.Logger, publisher *pubsub.Publisher, usageRecorder billing.UsageRecorder) {
	// Default empty deps for backwards compatibility
	RegisterRoutesAll(router, database, cfg, log, publisher, usageRecorder, RoutesDeps{})
}

// RegisterRoutesAll sets up all API routes with full dependency injection.
func RegisterRoutesAll(router *gin.Engine, database *db.DB, cfg *config.Config, log *logrus.Logger, publisher *pubsub.Publisher, usageRecorder billing.UsageRecorder, deps RoutesDeps) {
	// Initialize OIDC verifier
	oidcConfig := auth.OIDCConfig{
		Issuer:           cfg.OIDC.Issuer,
		JWKSURL:          cfg.OIDC.JWKSURL,
		Audience:         cfg.OIDC.Audience,
		SessionAudiences: cfg.OIDC.SessionAudiences,
		SessionRoleApp:   cfg.OIDC.SessionRoleApp,
	}
	verifier := auth.NewOIDCVerifier(oidcConfig, log)

	// Repositories run every statement inside the request's (or job's)
	// tenant-scoped transaction; see internal/db/tenant_scope.go.
	tdb := database.Tenant(log)
	orderRepo := repositories.NewOrderRepository(tdb)
	orderItemRepo := repositories.NewOrderItemRepository(tdb)
	taskRepo := repositories.NewTaskRepository(tdb)
	machineRepo := repositories.NewMachineRepository(tdb)
	telemetryRepo := repositories.NewTelemetryRepository(tdb)
	qualityCertRepo := repositories.NewQualityCertificateRepository(tdb)
	inspectionRepo := repositories.NewInspectionRepository(tdb)
	batchLotRepo := repositories.NewBatchLotRepository(tdb)
	taskCmdRepo := repositories.NewTaskCommandRepository(tdb)

	// Phase 2.6+ repositories
	oeeRepo := repositories.NewOEERepository(tdb)
	maintRepo := repositories.NewMaintenanceRepository(tdb)
	productRepo := repositories.NewProductRepository(tdb)
	genealogyRepo := repositories.NewGenealogyRepository(tdb)
	wiRepo := repositories.NewWorkInstructionRepository(tdb)
	spcRepo := repositories.NewSPCRepository(tdb)
	inventoryRepo := repositories.NewInventoryRepository(tdb)
	consumptionRepo := repositories.NewJobConsumptionRepository(tdb)

	// Initialize handlers
	healthHandler := NewHealthHandler(database, log)
	// Schema guard: a build stays not ready until the database has every
	// migration it was made with (docs/operations/schema-guard.md). Off when
	// the mode is empty, as in tests that build their own Config.
	if mode := cfg.Database.SchemaGuard; database != nil && (mode == config.SchemaGuardEnforce || mode == config.SchemaGuardWarn) {
		guard := db.NewSchemaGuard(database.DB, db.RequiredMigrations(), log)
		healthHandler.WithSchemaGuard(guard, mode == config.SchemaGuardEnforce)
	}
	orderHandler := NewOrderHandler(orderRepo, orderItemRepo, log)
	taskHandler := NewTaskHandler(taskRepo, tdb, log)
	machineHandler := NewMachineHandler(machineRepo, telemetryRepo, log)
	machineHandler.SetCommandLedger(taskCmdRepo)
	telemetryHandler := NewTelemetryHandler(telemetryRepo, machineRepo, log)
	webhookHandler := NewWebhookHandler(orderRepo, orderItemRepo, log, cfg.Cotiza.WebhookSecret)
	tezcaSvc := services.NewTezcaService(cfg.Tezca, log)
	tezcaWebhookHandler := NewTezcaWebhookHandler(log, cfg.Tezca.WebhookSecret, tezcaSvc)

	// Initialize Dhanam webhook handler
	invoiceRepo := billing.NewInvoiceRepository(tdb)
	dhanamWebhookHandler := billing.NewWebhookHandler(invoiceRepo, cfg.Dhanam.WebhookSecret, log)
	realtimeHandler := NewRealtimeHandler(&cfg.Centrifugo, log)
	qualityHandler := NewQualityHandler(qualityCertRepo, inspectionRepo, batchLotRepo, tdb, log)

	// Phase 2.6+ handlers
	analyticsHandler := NewAnalyticsHandler(oeeRepo, tdb, log)
	maintenanceHandler := NewMaintenanceHandler(maintRepo, machineRepo, tdb, log)
	productHandler := NewProductHandler(productRepo, log)
	genealogyHandler := NewGenealogyHandler(genealogyRepo, tdb, log)
	wiHandler := NewWorkInstructionHandler(wiRepo, tdb, log)
	spcHandler := NewSPCHandler(spcRepo, tdb, log)
	inventoryHandler := NewInventoryHandler(inventoryRepo, log)
	inventoryHandler.SetMaterialRepository(repositories.NewMaterialRepository(tdb))
	consumptionService := services.NewConsumptionService(tdb, consumptionRepo, genealogyRepo, log)
	consumptionHandler := NewConsumptionHandler(consumptionRepo, consumptionService, log)
	// RFC 0058 wave 1: registry, conversions, receipts, counts
	// (inventory_registry_handlers.go, inventory_receipt_handlers.go).
	inventoryRecords := NewInventoryRecordsHandler(tdb, consumptionService, log)

	// Initialize Yantra4D handler
	var yantra4dHandler *Yantra4DHandler
	if publisher != nil {
		hyperobjectMapper := services.NewHyperobjectMapper(productRepo, wiRepo, publisher, log)
		yantra4dHandler = NewYantra4DHandler(
			hyperobjectMapper,
			"http://localhost:4502", // viz-engine URL (override via config)
			yantra4dBaseURL(cfg),    // Yantra4D URL (same setting as dispatch)
			log,
		)
	}

	// Order->task->machine loop services. These work with or without the
	// publisher (events are best-effort), so they are wired unconditionally
	// and gated only by config.
	assignmentService := services.NewMachineAssignmentService(machineRepo, publisher, log)
	rollupService := services.NewOrderRollupService(orderRepo, publisher, log)
	taskHandler.SetRollup(rollupService)

	if cfg.Orders.AutoDecompose {
		decompositionService := services.NewOrderDecompositionService(
			taskRepo, assignmentService, publisher, cfg.Orders.AutoAssign, log,
		)
		orderHandler.SetDecomposition(decompositionService)
		webhookHandler.SetDecomposition(decompositionService)
	}

	// Set publisher on handlers that support events
	if publisher != nil {
		taskHandler.SetPublisher(publisher)
		orderHandler.SetPublisher(publisher)
		machineHandler.SetPublisher(publisher)
		webhookHandler.SetPublisher(publisher)

		// Initialize and set automation service for task-machine integration
		automationService := services.NewAutomationService(taskRepo, machineRepo, taskCmdRepo, publisher, log)
		taskHandler.SetAutomation(automationService)

		// Phase 2.6+ services
		oeeService := services.NewOEEService(oeeRepo, publisher, log)
		analyticsHandler.SetPublisher(publisher)
		analyticsHandler.SetOEEService(oeeService)

		maintService := services.NewMaintenanceService(maintRepo, publisher, log)
		maintenanceHandler.SetPublisher(publisher)
		maintenanceHandler.SetMaintenanceService(maintService)

		genealogyService := services.NewGenealogyService(genealogyRepo, productRepo, publisher, log)
		genealogyHandler.SetPublisher(publisher)
		genealogyHandler.SetGenealogyService(genealogyService)

		wiService := services.NewWorkInstructionService(wiRepo, publisher, log)
		wiHandler.SetPublisher(publisher)
		wiHandler.SetWIService(wiService)

		spcService := services.NewSPCService(spcRepo, publisher, log)
		spcHandler.SetPublisher(publisher)
		spcHandler.SetSPCService(spcService)

		inventoryService := services.NewInventoryService(inventoryRepo, publisher, log)
		inventoryHandler.SetPublisher(publisher)
		inventoryHandler.SetInventoryService(inventoryService)
	}

	// Set usage recorder on handlers that track billable events
	if usageRecorder != nil {
		orderHandler.SetUsageRecorder(usageRecorder)
		qualityHandler.SetUsageRecorder(usageRecorder)
	}

	// Initialize billing handler if usage recorder is available
	var billingHandler *BillingHandler
	if usageRecorder != nil {
		billingHandler = NewBillingHandler(usageRecorder, log)
	}

	// =========================================================================
	// Health check endpoints (no auth required)
	// =========================================================================
	router.GET("/health", healthHandler.Health)
	router.GET("/health/live", healthHandler.Liveness)
	router.GET("/health/ready", healthHandler.Readiness)

	// =========================================================================
	// Public status endpoints (no auth, CORS: *)
	// =========================================================================
	if deps.StatusDB != nil {
		statusHandler := NewStatusHandler(deps.StatusDB, log)
		router.GET("/status", statusHandler.Status)
		router.GET("/status/history", statusHandler.StatusHistory)
	}

	// =========================================================================
	// Native MCP (RFC 0051): POST /mcp, off unless PRAVARA_MCP_ENABLED is set
	// (mcp_routes.go). Janua machine tokens with pravara-cogs:read only.
	// =========================================================================
	registerMCPRoutes(router, database, verifier, cfg, log, consumptionRepo, inventoryRepo,
		repositories.NewCountRepository(tdb))

	// =========================================================================
	// Determine auth middleware: dual API key + JWT if apikey repo available
	// =========================================================================
	var authMiddleware gin.HandlerFunc
	if deps.APIKeyRepo != nil {
		authMiddleware = middleware.APIKeyOrJWTMiddleware(deps.APIKeyRepo, verifier, database, log)
	} else {
		authMiddleware = middleware.AuthMiddleware(verifier, database, log)
	}

	// =========================================================================
	// API v1 routes (protected)
	// =========================================================================
	v1 := router.Group("/v1")
	v1.Use(authMiddleware)
	v1.Use(middleware.EnforceRouteScopes(MachineRouteScopes(), log))
	// The writes a shop-floor terminal delivers at least once honour an
	// Idempotency-Key header (RFC 0064 §5, ruling PV-4): IdempotentWriteRoutes.
	v1.Use(middleware.IdempotentOn(IdempotentWriteRoutes(),
		repositories.NewIdempotencyRepository(tdb), cfg.Idempotency.Retention(), log))
	{
		// Orders endpoints
		orders := v1.Group("/orders")
		{
			orders.GET("", orderHandler.List)
			orders.POST("", orderHandler.Create)
			orders.GET("/:id", orderHandler.GetByID)
			orders.PATCH("/:id", orderHandler.Update)
			orders.DELETE("/:id", orderHandler.Delete)
			orders.GET("/:id/items", orderHandler.ListItems)
			orders.POST("/:id/items", orderHandler.AddItem)
		}

		// Tasks (Kanban) endpoints
		tasks := v1.Group("/tasks")
		{
			tasks.GET("", taskHandler.List)
			tasks.POST("", taskHandler.Create)
			tasks.GET("/board", taskHandler.GetKanbanBoard)
			tasks.GET("/:id", taskHandler.GetByID)
			tasks.PATCH("/:id", taskHandler.Update)
			tasks.DELETE("/:id", taskHandler.Delete)
			tasks.POST("/:id/move", taskHandler.Move)
			tasks.POST("/:id/assign", taskHandler.Assign)
			// Work instruction endpoints on tasks
			tasks.POST("/:id/work-instructions", wiHandler.AttachToTask)
			tasks.GET("/:id/work-instructions", wiHandler.GetTaskWorkInstructions)
			tasks.POST("/:id/consumption", consumptionHandler.Report)
			tasks.POST("/:id/work-instructions/:wiId/acknowledge", wiHandler.AcknowledgeStep)
		}

		// Machines endpoints
		machines := v1.Group("/machines")
		{
			machines.GET("", machineHandler.List)
			machines.POST("", machineHandler.Create)
			machines.GET("/:id", machineHandler.GetByID)
			machines.PATCH("/:id", machineHandler.Update)
			machines.DELETE("/:id", machineHandler.Delete)
			machines.GET("/:id/telemetry", machineHandler.GetTelemetry)
			machines.POST("/:id/heartbeat", machineHandler.Heartbeat)
			machines.POST("/:id/command", machineHandler.SendCommand)
			machines.GET("/:id/maintenance", maintenanceHandler.GetMachineMaintenance)
		}

		// Sparkplug edge-node registry, enrollment and live state (edge_routes.go).
		registerEdgeRoutes(router, v1, database, tdb, cfg, log)

		// Telemetry endpoints
		telemetry := v1.Group("/telemetry")
		{
			telemetry.GET("", telemetryHandler.List)
			telemetry.GET("/aggregated", telemetryHandler.GetAggregated)
			telemetry.GET("/latest", telemetryHandler.GetLatest)
			telemetry.POST("/batch", telemetryHandler.BatchInsert)
		}

		// Quality Management endpoints
		quality := v1.Group("/quality")
		{
			// Quality Certificates
			certificates := quality.Group("/certificates")
			{
				certificates.GET("", qualityHandler.ListCertificates)
				certificates.POST("", qualityHandler.CreateCertificate)
				certificates.GET("/:id", qualityHandler.GetCertificateByID)
				certificates.PATCH("/:id", qualityHandler.UpdateCertificate)
				certificates.DELETE("/:id", qualityHandler.DeleteCertificate)
			}

			// Inspections
			inspections := quality.Group("/inspections")
			{
				inspections.GET("", qualityHandler.ListInspections)
				inspections.POST("", qualityHandler.CreateInspection)
				inspections.GET("/:id", qualityHandler.GetInspectionByID)
				inspections.PATCH("/:id", qualityHandler.UpdateInspection)
				inspections.DELETE("/:id", qualityHandler.DeleteInspection)
				inspections.POST("/:id/complete", qualityHandler.CompleteInspection)
			}

			// Batch Lots
			batches := quality.Group("/batches")
			{
				batches.GET("", qualityHandler.ListBatchLots)
				batches.GET("/lookup", qualityHandler.LookupBatchLot)
				batches.POST("", qualityHandler.CreateBatchLot)
				batches.GET("/:id", qualityHandler.GetBatchLotByID)
				batches.PATCH("/:id", qualityHandler.UpdateBatchLot)
				batches.DELETE("/:id", qualityHandler.DeleteBatchLot)
			}
		}

		// Analytics endpoints (OEE + SPC)
		analytics := v1.Group("/analytics")
		{
			analytics.GET("/oee", analyticsHandler.GetOEE)
			analytics.GET("/oee/summary", analyticsHandler.GetOEESummary)
			analytics.POST("/oee/compute", analyticsHandler.ComputeOEE)
			analytics.GET("/spc/limits", spcHandler.GetLimits)
			analytics.POST("/spc/limits/compute", spcHandler.ComputeLimits)
			analytics.GET("/spc/chart", spcHandler.GetChart)
			analytics.GET("/spc/violations", spcHandler.GetViolations)
			analytics.POST("/spc/violations/:id/acknowledge", spcHandler.AcknowledgeViolation)
		}

		// Maintenance endpoints
		maintenance := v1.Group("/maintenance")
		{
			schedules := maintenance.Group("/schedules")
			{
				schedules.GET("", maintenanceHandler.ListSchedules)
				schedules.POST("", maintenanceHandler.CreateSchedule)
				schedules.GET("/:id", maintenanceHandler.GetScheduleByID)
				schedules.PATCH("/:id", maintenanceHandler.UpdateSchedule)
				schedules.DELETE("/:id", maintenanceHandler.DeleteSchedule)
			}
			workOrders := maintenance.Group("/work-orders")
			{
				workOrders.GET("", maintenanceHandler.ListWorkOrders)
				workOrders.POST("", maintenanceHandler.CreateWorkOrder)
				workOrders.GET("/:id", maintenanceHandler.GetWorkOrderByID)
				workOrders.PATCH("/:id", maintenanceHandler.UpdateWorkOrder)
				workOrders.POST("/:id/complete", maintenanceHandler.CompleteWorkOrder)
			}
		}

		// Product endpoints
		products := v1.Group("/products")
		{
			products.GET("", productHandler.ListProducts)
			products.POST("", productHandler.CreateProduct)
			products.GET("/:id", productHandler.GetProductByID)
			products.PATCH("/:id", productHandler.UpdateProduct)
			products.DELETE("/:id", productHandler.DeleteProduct)
			products.GET("/:id/bom", productHandler.GetBOM)
			products.POST("/:id/bom/items", productHandler.AddBOMItem)
			products.DELETE("/:id/bom/items/:itemId", productHandler.DeleteBOMItem)
		}

		// Genealogy endpoints
		genealogy := v1.Group("/genealogy")
		{
			genealogy.GET("", genealogyHandler.ListGenealogy)
			genealogy.POST("", genealogyHandler.CreateGenealogy)
			genealogy.GET("/:id", genealogyHandler.GetGenealogyByID)
			genealogy.PATCH("/:id", genealogyHandler.UpdateGenealogy)
			genealogy.POST("/:id/seal", genealogyHandler.SealGenealogy)
			genealogy.GET("/:id/tree", genealogyHandler.GetGenealogyTree)
		}

		// Work Instructions endpoints
		workInstructions := v1.Group("/work-instructions")
		{
			workInstructions.GET("", wiHandler.ListWorkInstructions)
			workInstructions.POST("", wiHandler.CreateWorkInstruction)
			workInstructions.GET("/:id", wiHandler.GetWorkInstructionByID)
			workInstructions.PATCH("/:id", wiHandler.UpdateWorkInstruction)
			workInstructions.DELETE("/:id", wiHandler.DeleteWorkInstruction)
		}

		// Inventory endpoints
		inventory := v1.Group("/inventory")
		{
			inventory.GET("", inventoryHandler.ListItems)
			inventory.POST("", inventoryHandler.CreateItem)
			inventory.GET("/low-stock", inventoryHandler.GetLowStock)
			inventory.GET("/low-stock/count", inventoryHandler.GetLowStockCount)
			// RFC 0058 writes: people with an inventory role only
			// (middleware.RequireInventoryWriter); reads stay open to the tenant.
			invWrite := middleware.RequireInventoryWriter()
			// Material code registry, conversions and what waits for one.
			inventory.GET("/materials", inventoryRecords.ListMaterials)
			inventory.POST("/materials", append(invWrite, inventoryRecords.CreateMaterial)...)
			inventory.GET("/materials/unlinked", inventoryRecords.Unlinked)
			inventory.GET("/materials/:id", inventoryRecords.GetMaterial)
			inventory.PATCH("/materials/:id", append(invWrite, inventoryRecords.UpdateMaterial)...)
			inventory.POST("/materials/:id/aliases", append(invWrite, inventoryRecords.AddAlias)...)
			inventory.POST("/materials/:id/conversions", append(invWrite, inventoryRecords.AddConversion)...)
			inventory.GET("/conversion-gaps", inventoryRecords.ListConversionGaps)
			// Receipts and physical counts.
			inventory.GET("/receipts", inventoryRecords.ListReceipts)
			inventory.POST("/receipts", append(invWrite, inventoryRecords.CreateReceipt)...)
			inventory.GET("/receipts/:id", inventoryRecords.GetReceipt)
			inventory.GET("/counts", inventoryRecords.ListCounts)
			inventory.POST("/counts", append(invWrite, inventoryRecords.CreateCount)...)
			inventory.GET("/counts/summary", inventoryRecords.CountSummary)
			inventory.GET("/counts/:id", inventoryRecords.GetCount)
			inventory.POST("/counts/:id/lines", append(invWrite, inventoryRecords.RecordCountLine)...)
			inventory.POST("/counts/:id/close", append(invWrite, inventoryRecords.CloseCount)...)
			inventory.GET("/:id", inventoryHandler.GetItemByID)
			inventory.PATCH("/:id", inventoryHandler.UpdateItem)
			inventory.POST("/:id/adjust", inventoryHandler.AdjustItem)
		}

		// Job clocks expose recorded machine evidence to downstream readers.
		actualsHandler := &jobActualsHandler{
			prints: consumptionRepo, dispatch: repositories.NewDispatchRepository(tdb),
			passports: repositories.NewPassportRepository(tdb), sources: repositories.NewDispatchSources(tdb),
			log: log,
		}
		v1.GET("/jobs/:kind/:id/actuals", actualsHandler.get)

		// Job consumption (quantities only): consumption_handlers.go
		v1.GET("/jobs/consumption", consumptionHandler.List)
		v1.GET("/jobs/consumption/coverage", consumptionHandler.Coverage)
		// Operator corrections (append-only) and print-job completion
		// (consumption_correction_handlers.go): records only, no machine
		// is told anything.
		v1.POST("/jobs/consumption/:id/corrections", consumptionHandler.Correct)
		v1.POST("/print-jobs/:id/complete", consumptionHandler.CompletePrintJob)

		// --- fabrication dispatch (MES-1 §5-§7): dispatch_handlers.go ---
		registerDispatchRoutes(v1, database, cfg, log, publisher, deps.Dispatch)
		// --- end fabrication dispatch ---

		// Factory layout endpoints. /active reads the tenant's layout; the
		// others answer 503 until the layout service is tenant-aware
		// (layout_handlers.go).
		layouts := v1.Group("/layouts")
		{
			layouts.GET("/active", handleGetActiveLayout(database, log))
			layouts.GET("", handleLayoutServiceUnavailable())
			layouts.GET("/:id", handleLayoutServiceUnavailable())
			layouts.PUT("/:id", handleLayoutServiceUnavailable())
		}

		// 3D model endpoints (proxy to viz-engine)
		models := v1.Group("/models")
		{
			models.GET("", handleProxyModels(log))
			models.POST("/upload", handleProxyModelUpload(log))
		}

		// Yantra4D import endpoints
		if yantra4dHandler != nil {
			yantra4dGroup := v1.Group("/import/yantra4d")
			{
				yantra4dGroup.POST("", yantra4dHandler.ImportHyperobject)
				yantra4dGroup.GET("/preview", yantra4dHandler.PreviewImport)
			}
		}

		// Inbound webhook endpoints (external services calling us)
		inboundWebhooks := v1.Group("/webhooks")
		{
			inboundWebhooks.POST("/cotiza", webhookHandler.CotizaWebhook)
			inboundWebhooks.POST("/dhanam", dhanamWebhookHandler.HandleWebhook)
			inboundWebhooks.POST("/forgesight", inventoryHandler.ForgeSightWebhook)
			inboundWebhooks.POST("/tezca", tezcaWebhookHandler.HandleWebhook)
		}

		// =====================================================================
		// Outbound webhook subscription endpoints (new)
		// =====================================================================
		if deps.WebhookRepo != nil {
			webhookSubHandler := NewWebhookSubscriptionHandler(deps.WebhookRepo, log)
			webhookSubs := v1.Group("/webhooks/subscriptions")
			{
				webhookSubs.POST("", webhookSubHandler.Create)
				webhookSubs.GET("", webhookSubHandler.List)
				webhookSubs.GET("/:id", webhookSubHandler.GetByID)
				webhookSubs.PATCH("/:id", webhookSubHandler.Update)
				webhookSubs.DELETE("/:id", webhookSubHandler.Delete)
				webhookSubs.GET("/:id/deliveries", webhookSubHandler.ListDeliveries)
			}
		}

		// =====================================================================
		// API key management endpoints (admin only)
		// =====================================================================
		if deps.APIKeyRepo != nil {
			apikeyHandler := NewAPIKeyHandler(deps.APIKeyRepo, log)
			apikeys := v1.Group("/api-keys")
			apikeys.Use(middleware.RequireRole("admin"))
			{
				apikeys.POST("", apikeyHandler.Create)
				apikeys.GET("", apikeyHandler.List)
				apikeys.DELETE("/:id", apikeyHandler.Revoke)
			}
		}

		// =====================================================================
		// Event history endpoints (new)
		// =====================================================================
		if deps.OutboxRepo != nil {
			eventHandler := NewEventHistoryHandler(deps.OutboxRepo, log)
			events := v1.Group("/events")
			{
				events.GET("", eventHandler.ListEvents)
				events.GET("/types", eventHandler.GetEventTypes)
				events.GET("/:id", eventHandler.GetEventByID)
			}

			// SSE streaming endpoint
			if deps.RedisClient != nil {
				sseHandler := NewSSEHandler(deps.RedisClient, deps.OutboxRepo, cfg.SSE, log)
				events.GET("/stream", sseHandler.Stream)
			}
		}

		// =====================================================================
		// Feed endpoints (new)
		// =====================================================================
		if deps.FeedRepo != nil && deps.OutboxRepo != nil {
			feedHandler := NewFeedHandler(deps.FeedRepo, deps.OutboxRepo, log)

			// CRM feeds
			crmFeed := v1.Group("/feeds/crm")
			{
				crmFeed.GET("/orders", feedHandler.CRMOrders)
				crmFeed.GET("/orders/:id/timeline", feedHandler.CRMOrderTimeline)
				crmFeed.GET("/orders/:id/status", feedHandler.CRMOrderStatus)
			}

			// Social media feeds
			socialFeed := v1.Group("/feeds/social")
			{
				socialFeed.GET("/milestones", feedHandler.SocialMilestones)
				socialFeed.GET("/stats", feedHandler.SocialStats)
				socialFeed.GET("/highlights", feedHandler.SocialHighlights)
			}
		}

		// =====================================================================
		// Status feeds (authenticated, detailed)
		// =====================================================================
		if deps.StatusDB != nil {
			statusHandler := NewStatusHandler(deps.StatusDB, log).WithTenantDB(tdb)
			statusFeed := v1.Group("/feeds/status")
			{
				statusFeed.GET("/detailed", statusHandler.DetailedStatus)
				statusFeed.GET("/incidents", statusHandler.Incidents)
			}
		}

		// Real-time connection endpoints
		realtime := v1.Group("/realtime")
		{
			realtime.GET("/token", realtimeHandler.GetToken)
		}

		// Billing endpoints
		if billingHandler != nil {
			billing := v1.Group("/billing")
			{
				billing.GET("/usage", billingHandler.GetUsage)
				billing.GET("/usage/daily", billingHandler.GetDailyUsage)
			}

			// Admin billing endpoints (requires admin role)
			admin := v1.Group("/admin/billing")
			admin.Use(middleware.RequireRole("admin"))
			{
				admin.GET("/tenants/:id/usage", billingHandler.GetTenantUsageAdmin)
			}
		}
	}

	// Centrifugo proxy endpoints (no user auth - called by Centrifugo internally)
	// These should be protected by API key or internal network only
	centrifugoProxy := router.Group("/v1/realtime")
	{
		centrifugoProxy.POST("/auth", realtimeHandler.AuthConnect)
		centrifugoProxy.POST("/subscribe", realtimeHandler.AuthSubscribe)
	}
}

// yantra4dBaseURL is the Yantra4D API address: the dispatch setting, or
// Yantra4D's public API host when a hand-built Config leaves it empty.
func yantra4dBaseURL(cfg *config.Config) string {
	if cfg != nil && cfg.Dispatch.YantraAPIURL != "" {
		return strings.TrimRight(cfg.Dispatch.YantraAPIURL, "/")
	}
	return "https://api.yantra4d.com"
}
