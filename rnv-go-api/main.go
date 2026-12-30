package main

import (
	"flag"
	"log"
	"os"
	"time"

	"github.com/gin-contrib/cors"
	"github.com/gin-gonic/gin"
	"github.com/renace/rnv-go-api/config"
	"github.com/renace/rnv-go-api/database"
	aiHandler "github.com/renace/rnv-go-api/handlers/ai"
	affiliatesHandler "github.com/renace/rnv-go-api/handlers/affiliates"
	auditHandler "github.com/renace/rnv-go-api/handlers/audit"
	authHandler "github.com/renace/rnv-go-api/handlers/auth"
	backupHandler "github.com/renace/rnv-go-api/handlers/backup"
	billingHandler "github.com/renace/rnv-go-api/handlers/billing"
	calendarHandler "github.com/renace/rnv-go-api/handlers/calendar"
	clientsHandler "github.com/renace/rnv-go-api/handlers/clients"
	dnsHandler "github.com/renace/rnv-go-api/handlers/dns"
	emailHandler "github.com/renace/rnv-go-api/handlers/email"
	healthHandler "github.com/renace/rnv-go-api/handlers/health"
	historyHandler "github.com/renace/rnv-go-api/handlers/history"
	hostingerHandler "github.com/renace/rnv-go-api/handlers/hostinger"
	inventoryHandler "github.com/renace/rnv-go-api/handlers/inventory"
	monitorHandler "github.com/renace/rnv-go-api/handlers/monitor"
	notificationsHandler "github.com/renace/rnv-go-api/handlers/notifications"
	odooHandler "github.com/renace/rnv-go-api/handlers/odoo"
	servicesHandler "github.com/renace/rnv-go-api/handlers/services"
	settingsHandler "github.com/renace/rnv-go-api/handlers/settings"
	sshHandler "github.com/renace/rnv-go-api/handlers/ssh"
	statsHandler "github.com/renace/rnv-go-api/handlers/stats"
	topologyHandler "github.com/renace/rnv-go-api/handlers/topology"
	usersHandler "github.com/renace/rnv-go-api/handlers/users"
	vaultHandler "github.com/renace/rnv-go-api/handlers/vault"
	vpsHandler "github.com/renace/rnv-go-api/handlers/vps"
	whatsappHandler "github.com/renace/rnv-go-api/handlers/whatsapp"
	"github.com/renace/rnv-go-api/middleware"
	"github.com/renace/rnv-go-api/scheduler"
	"github.com/renace/rnv-go-api/serviceslayer"
	wsHandler "github.com/renace/rnv-go-api/ws"
)

func main() {
	restorePath := flag.String("restore", "", "Restaurar backup JSON y salir (ruta al archivo)")
	flag.Parse()

	cfg := config.Load()
	db := database.Connect(cfg.DatabaseURL)
	database.AutoMigrate(db)

	if *restorePath != "" {
		req, err := backupHandler.RestoreFromFile(db, *restorePath)
		if err != nil {
			log.Fatalf("Restore failed: %v", err)
		}
		log.Printf("✅ Restaurado: %d clientes, %d VPS, %d servicios, %d pagos",
			len(req.Data.Clients), len(req.Data.VPS), len(req.Data.Services), len(req.Data.Payments))
		os.Exit(0)
	}

	// Seed defaults
	serviceslayer.EnsureDefaultAdmin(db, cfg.MasterPassword)
	serviceslayer.EnsureDefaultAllowedEmail(db, cfg.NotificationEmail)

	// Background goroutines
	go scheduler.StartMonitorScheduler(db, cfg)
	go scheduler.StartServiceMonitorScheduler(db, cfg)
	go scheduler.StartOdooWatch(db, cfg)
	go scheduler.StartCleanupScheduler(db)
	go scheduler.StartBillingScheduler(db, cfg)
	go scheduler.StartTaskScheduler(db, cfg)

	// Gin setup
	gin.SetMode(cfg.GinMode)
	r := gin.New()
	r.Use(gin.Logger())
	r.Use(gin.Recovery())

	// CORS
	r.Use(cors.New(cors.Config{
		AllowOrigins:     []string{"http://localhost:3000", "http://localhost:4200", cfg.AppURL},
		AllowMethods:     []string{"GET", "POST", "PUT", "PATCH", "DELETE", "OPTIONS"},
		AllowHeaders:     []string{"Origin", "Content-Type", "Authorization", "Accept"},
		ExposeHeaders:    []string{"Content-Length"},
		AllowCredentials: true,
		MaxAge:           12 * time.Hour,
	}))

	// Inject DB for service token auth
	r.Use(middleware.InjectDB(db))

	// ─── Public routes ────────────────────────────────────────────────
	api := r.Group("/api")
	{
		api.POST("/auth/login", authHandler.Login(db, cfg))
		api.POST("/auth/request-otp", authHandler.RequestOTP(db, cfg))
		api.POST("/auth/verify-otp", authHandler.VerifyOTP(db, cfg))
		api.GET("/health", healthHandler.Check(db))
		api.GET("/services/import", servicesHandler.Import(db))
		// Mensajes de WhatsApp de la persona dueña: con clave y solo de números autorizados
		api.POST("/whatsapp/entrante", whatsappHandler.Entrante(db, cfg))

		// Affiliates Public Registration & Token Verification
		api.GET("/affiliates/invite-info", affiliatesHandler.GetInviteInfo(db))
		api.POST("/affiliates/register", affiliatesHandler.Register(db, cfg))
	}

	// ─── Protected routes ─────────────────────────────────────────────
	auth := api.Group("")
	auth.Use(middleware.RequireAuth(cfg.JWTSecret), middleware.Permisos(db))
	{
		// Auth
		auth.GET("/auth/me", authHandler.Me(db))
		auth.POST("/auth/logout", authHandler.Logout(db))

		// Affiliates Management (Master / Admin)
		auth.GET("/affiliates", middleware.RequireRole("superadmin", "admin"), affiliatesHandler.List(db))
		auth.POST("/affiliates/invites", middleware.RequireRole("superadmin", "admin"), affiliatesHandler.CreateInvite(db, cfg))
		auth.GET("/affiliates/invites", middleware.RequireRole("superadmin", "admin"), affiliatesHandler.ListInvites(db))
		auth.DELETE("/affiliates/invites/:id", middleware.RequireRole("superadmin", "admin"), affiliatesHandler.RevokeInvite(db))
		auth.POST("/affiliates/:id/assign-clients", middleware.RequireRole("superadmin", "admin"), affiliatesHandler.AssignClients(db))
		auth.PUT("/affiliates/:id/status", middleware.RequireRole("superadmin", "admin"), affiliatesHandler.ToggleStatus(db))

		// Service Tokens (superadmin only)
		auth.POST("/auth/service-tokens", middleware.RequireRole("superadmin"), authHandler.CreateServiceToken(db))
		auth.GET("/auth/service-tokens", middleware.RequireRole("superadmin"), authHandler.ListServiceTokens(db))
		auth.DELETE("/auth/service-tokens/:id", middleware.RequireRole("superadmin"), authHandler.RevokeServiceToken(db))

		// Vault
		auth.GET("/vault", vaultHandler.List(db, cfg))
		auth.GET("/vault/:id", vaultHandler.Get(db, cfg))
		auth.POST("/vault", middleware.RequireRole("superadmin", "admin"), vaultHandler.Create(db, cfg))
		auth.PUT("/vault/:id", middleware.RequireRole("superadmin", "admin"), vaultHandler.Update(db, cfg))
		auth.DELETE("/vault/:id", middleware.RequireRole("superadmin"), vaultHandler.Delete(db, cfg))
		auth.POST("/vault/generate", vaultHandler.Generate(db))
		auth.POST("/vault/generate-and-save", middleware.RequireRole("superadmin", "admin"), vaultHandler.GenerateAndSave(db, cfg))
		auth.POST("/vault/rotate-key", middleware.RequireRole("superadmin"), vaultHandler.RotateKey(db, cfg))

		// VPS
		auth.GET("/vps", vpsHandler.List(db))
		auth.POST("/vps", vpsHandler.Create(db))
		auth.GET("/vps/:id", vpsHandler.Get(db))
		auth.PUT("/vps/:id", vpsHandler.Update(db))
		auth.DELETE("/vps/:id", vpsHandler.Delete(db))
		auth.GET("/vps/:id/services", vpsHandler.ListServices(db))
		auth.POST("/vps/:id/services", vpsHandler.CreateService(db))

		// Clients
		auth.GET("/clients", clientsHandler.List(db))
		auth.POST("/clients", clientsHandler.Create(db))
		auth.GET("/clients/:id", clientsHandler.Get(db))
		auth.PUT("/clients/:id", clientsHandler.Update(db))
		auth.DELETE("/clients/:id", clientsHandler.Delete(db))
		auth.POST("/clients/:id/abonos", clientsHandler.RecordAbono(db))
		auth.PUT("/clients/:id/stage", clientsHandler.UpdateStage(db))
		auth.GET("/clients/:id/charges", clientsHandler.ListCharges(db))
		auth.POST("/clients/:id/charges", clientsHandler.CreateCharge(db))
		auth.GET("/charges/:id", clientsHandler.GetCharge(db))
		auth.PUT("/charges/:id", clientsHandler.UpdateCharge(db))
		auth.DELETE("/charges/:id", clientsHandler.DeleteCharge(db))

		// Services
		auth.GET("/services", servicesHandler.List(db))
		auth.GET("/services/overview", servicesHandler.Overview(db))
		auth.POST("/services/scan", middleware.RequireRole("superadmin", "admin"), servicesHandler.Scan(db, cfg))
		auth.POST("/services/probe", servicesHandler.Probe(db))
		auth.POST("/services/health-check", servicesHandler.HealthCheck(db, cfg))
		auth.GET("/services/offline", servicesHandler.Offline(db))
		auth.POST("/services/:id/health-check", servicesHandler.ProbeHealth(db, cfg))
		auth.POST("/services", servicesHandler.Create(db))
		auth.POST("/services/bulk-organize", middleware.RequireRole("superadmin", "admin"), servicesHandler.BulkOrganize(db))
		auth.GET("/services/:id", servicesHandler.Get(db))
		auth.GET("/services/:id/tasks", servicesHandler.ListTasks(db))
		auth.PUT("/services/:id", servicesHandler.Update(db))
		auth.DELETE("/services/:id", servicesHandler.Delete(db))
		auth.POST("/services/:id/control", middleware.RequireRole("superadmin", "admin"), servicesHandler.Control(db, cfg))

		// SSH
		auth.POST("/ssh", sshHandler.Exec(db))
		auth.GET("/ssh", sshHandler.Test(db))
		auth.GET("/ssh/terminal", wsHandler.Terminal()) // WebSocket

		// Monitor
		auth.POST("/monitor", monitorHandler.Metrics(db))

		// Backup
		auth.POST("/backup", backupHandler.Run(db))
		auth.GET("/backup", backupHandler.List(db))
		auth.POST("/backup/restore", middleware.RequireRole("superadmin"), backupHandler.Restore(db))
		auth.POST("/backup/restore/bundled/:name", middleware.RequireRole("superadmin"), backupHandler.RestoreBundled(db))

		// Health (authenticated version)
		auth.POST("/health", healthHandler.Check(db))

		// Stats
		auth.GET("/stats", statsHandler.Dashboard(db))
		auth.GET("/topology", topologyHandler.Map(db))
		auth.GET("/inventory", inventoryHandler.Report(db))
		auth.POST("/inventory/scan", middleware.RequireRole("superadmin", "admin"), inventoryHandler.Scan(db, cfg))
		auth.GET("/dns/audit", dnsHandler.Audit(db))
		auth.POST("/dns/audit", dnsHandler.Audit(db))

		// Audit
		auth.GET("/audit", auditHandler.List(db))
		auth.GET("/audit/stats", auditHandler.Stats(db))

		// Users (superadmin only for some ops)
		auth.GET("/users", usersHandler.List(db))
		auth.POST("/users", middleware.RequireRole("superadmin"), usersHandler.Create(db))
		auth.DELETE("/users/:id", middleware.RequireRole("superadmin"), usersHandler.Delete(db))

		// Notifications
		auth.GET("/notifications", notificationsHandler.List(db))
		auth.PUT("/notifications", notificationsHandler.MarkRead(db))

		// Billing
		auth.GET("/billing", billingHandler.Summary(db))
		auth.GET("/billing/overdue", billingHandler.Overdue(db))
		auth.POST("/billing", billingHandler.CreatePayment(db))
		auth.POST("/billing/remind", middleware.RequireRole("superadmin", "admin"), billingHandler.Remind(db, cfg))

		// Calendar & scheduled tasks
		auth.GET("/calendar", calendarHandler.Events(db))
		auth.GET("/calendar/export/ics", calendarHandler.ExportICS(db))
		auth.POST("/calendar/daily-summary", calendarHandler.DailySummary(db, cfg))
		auth.GET("/calendar/tasks", calendarHandler.ListTasks(db))
		auth.POST("/calendar/tasks", calendarHandler.CreateTask(db))
		auth.PUT("/calendar/tasks/:id", calendarHandler.UpdateTask(db))
		auth.POST("/calendar/tasks/:id/postpone", calendarHandler.PostponeTask(db))
		auth.DELETE("/calendar/tasks/:id", calendarHandler.DeleteTask(db))

		// History
		auth.GET("/history", historyHandler.List(db))
		auth.POST("/history", historyHandler.Upsert(db))

		// Settings
		auth.GET("/settings", settingsHandler.Get(db))
		auth.POST("/settings", settingsHandler.Set(db))
		auth.DELETE("/settings", settingsHandler.Delete(db))

		// Hostinger
		auth.GET("/hostinger/vps", hostingerHandler.ListVPS(db, cfg))
		auth.POST("/hostinger/vps", hostingerHandler.SyncVPS(db, cfg))

		// Odoo
		auth.GET("/odoo", odooHandler.Test(db, cfg))
		auth.POST("/odoo", odooHandler.Test(db, cfg))
		auth.GET("/odoo/partners", odooHandler.Partners(db, cfg))
		auth.POST("/odoo/partners", odooHandler.Partners(db, cfg))
		auth.GET("/odoo/products", odooHandler.Products(db, cfg))
		auth.POST("/odoo/products", odooHandler.CreateProduct(db, cfg))
		auth.GET("/odoo/products/:id", odooHandler.ProductDetail(db, cfg))
		auth.PUT("/odoo/products/:id", odooHandler.UpdateProduct(db, cfg))
		auth.GET("/odoo/invoices", odooHandler.Invoices(cfg))
		auth.POST("/odoo/invoices", odooHandler.Invoices(cfg))
		auth.GET("/odoo/sync", odooHandler.Sync(db, cfg))
		auth.POST("/odoo/sync", odooHandler.Sync(db, cfg))

		// Email
		auth.GET("/email", emailHandler.Config(db, cfg))
		auth.POST("/email", emailHandler.Send(db, cfg))

		// WhatsApp (Evolution API — canal central Renace)
		auth.GET("/whatsapp", whatsappHandler.Config(db, cfg))
		auth.GET("/whatsapp/instances", whatsappHandler.ListInstances(db, cfg))
		auth.POST("/whatsapp/select-instance", middleware.RequireRole("superadmin", "admin"), whatsappHandler.SelectInstance(db, cfg))
		auth.POST("/whatsapp", whatsappHandler.Send(db, cfg))
		auth.POST("/whatsapp/send", whatsappHandler.Send(db, cfg))
		auth.POST("/whatsapp/test", whatsappHandler.Test(db, cfg))
		auth.GET("/whatsapp/qr", middleware.RequireRole("superadmin", "admin"), whatsappHandler.QR(db, cfg))
		auth.POST("/whatsapp/logout", middleware.RequireRole("superadmin", "admin"), whatsappHandler.Logout(db, cfg))
		auth.GET("/whatsapp/contacts", whatsappHandler.Contacts(db, cfg))
		auth.POST("/whatsapp/link", middleware.RequireRole("superadmin", "admin"), whatsappHandler.LinkPhone(db))
		auth.POST("/whatsapp/notify", middleware.RequireRole("superadmin", "admin"), whatsappHandler.NotifyService(db, cfg))

		// AI Assistant
		auth.POST("/mcp", aiHandler.MCP(db, cfg))
		auth.POST("/ai/chat", middleware.RequireRole("superadmin", "admin"), aiHandler.Chat(db, cfg))
	}

	log.Printf("[RNV Go API] Starting on :%s (mode: %s)", cfg.Port, cfg.GinMode)
	if err := r.Run(":" + cfg.Port); err != nil {
		log.Fatalf("[RNV Go API] Failed to start: %v", err)
	}
}
