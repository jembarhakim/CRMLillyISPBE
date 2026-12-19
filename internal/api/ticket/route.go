package ticketapi

import (
	"log"
	"skripsi-be/internal/config/database"
	"skripsi-be/internal/helpers"
	"skripsi-be/internal/services"

	"github.com/gofiber/fiber/v2"
)

func TicketRoutes(api fiber.Router) {
	log.Println("TicketRoutes: Starting route registration...")

	db := database.GetDB()
	r := NewRepo(db)
	s := NewService(r)
	h := NewHandler(s)

	g := api.Group("/tickets")
	log.Println("TicketRoutes: Created /tickets group")

	g.Get("/", helpers.VerifyToken, helpers.RequireRoles("ADMIN", "CUSTOMER_SERVICE", "NOC", "TECHNICIAN"), h.List)
	g.Get("/map-markers", helpers.VerifyToken, helpers.RequireRoles("ADMIN", "SUPERADMIN", "CUSTOMER_SERVICE", "NOC", "TECHNICIAN", "MANAJEMEN"), h.GetWOMapMarkers)
	g.Get("/calendar", helpers.VerifyToken, helpers.RequireRoles("ADMIN", "SUPERADMIN", "CUSTOMER_SERVICE", "NOC", "TECHNICIAN", "MANAJEMEN"), h.GetWOCalendar)
	g.Get("/dude-down-devices", helpers.VerifyToken, helpers.RequireRoles("ADMIN", "SUPERADMIN", "CUSTOMER_SERVICE", "NOC", "TECHNICIAN", "MANAJEMEN"), h.ListDudeDownDevices)
	g.Post("/from-dude-device", helpers.VerifyToken, helpers.RequireRoles("ADMIN", "SUPERADMIN", "CUSTOMER_SERVICE", "NOC"), h.CreateFromDudeDevice)
	g.Post("/", helpers.VerifyToken, helpers.RequireRoles("ADMIN", "CUSTOMER_SERVICE"), h.Create)

	g.Post("/:id/send-to-noc", helpers.VerifyToken, helpers.RequireRoles("ADMIN", "CUSTOMER_SERVICE"), h.SendToNOC)
	g.Post("/:id/send-to-cs", helpers.VerifyToken, helpers.RequireRoles("ADMIN", "NOC", "TECHNICIAN"), h.SendToCS)
	g.Post("/:id/noc-solved", helpers.VerifyToken, helpers.RequireRoles("ADMIN", "NOC"), h.NOCSolved)
	g.Post("/:id/noc-physical", helpers.VerifyToken, helpers.RequireRoles("ADMIN", "NOC"), h.NOCPhysical)
	g.Post("/:id/assign-technician", helpers.VerifyToken, helpers.RequireRoles("ADMIN", "CUSTOMER_SERVICE"), h.AssignTechnician)
	g.Post("/:id/resolve", helpers.VerifyToken, helpers.RequireRoles("ADMIN", "CUSTOMER_SERVICE", "CUSTOMER SERVICE"), h.CSResolve)
	g.Post("/:id/technician-resolve", helpers.VerifyToken, helpers.RequireRoles("ADMIN", "TECHNICIAN"), h.TechnicianResolve)
	g.Post("/:id/technician-note", helpers.VerifyToken, helpers.RequireRoles("ADMIN", "TECHNICIAN"), h.AddTechnicianNote)
	g.Post("/upload-noc-image", helpers.VerifyToken, helpers.RequireRoles("ADMIN", "NOC"), h.UploadNOCImage)

	g.Get("/reports/by-type", helpers.VerifyToken, helpers.RequireRoles("ADMIN", "CUSTOMER_SERVICE", "NOC", "TECHNICIAN"), h.ReportByType)
	g.Get("/reports/productivity", helpers.VerifyToken, helpers.RequireRoles("ADMIN", "SUPERADMIN", "CUSTOMER_SERVICE", "NOC", "MANAJEMEN", "TECHNICIAN"), h.TechnicianProductivityReport)
	g.Get("/technicians/available", helpers.VerifyToken, helpers.RequireRoles("ADMIN", "SUPERADMIN", "CUSTOMER_SERVICE", "NOC", "TECHNICIAN"), h.AvailableTechnicians)
	g.Get("/sla-configs", helpers.VerifyToken, helpers.RequireRoles("ADMIN", "SUPERADMIN", "CUSTOMER_SERVICE", "NOC", "MANAJEMEN", "TECHNICIAN"), h.ListSLAConfigs)
	g.Put("/sla-configs", helpers.VerifyToken, helpers.RequireRoles("ADMIN", "SUPERADMIN", "NOC", "MANAJEMEN"), h.UpsertSLAConfig)
	g.Post("/sla/check", helpers.VerifyToken, helpers.RequireRoles("ADMIN", "SUPERADMIN", "CUSTOMER_SERVICE", "NOC", "MANAJEMEN"), h.TriggerSLACheck)
	g.Get("/lookups/trouble-types", helpers.VerifyToken, helpers.RequireRoles("ADMIN", "CUSTOMER_SERVICE", "NOC", "TECHNICIAN"), h.TroubleTypes)
	g.Post("/lookups/trouble-types", helpers.VerifyToken, helpers.RequireRoles("ADMIN", "CUSTOMER_SERVICE", "NOC"), h.CreateTroubleType)

	// ML Classification endpoints
	g.Post("/classify", helpers.VerifyToken, helpers.RequireRoles("ADMIN", "CUSTOMER_SERVICE", "NOC", "TECHNICIAN"), h.ClassifyTicket)
	g.Get("/ml/stats", helpers.VerifyToken, helpers.RequireRoles("ADMIN", "CUSTOMER_SERVICE", "NOC", "TECHNICIAN"), h.GetMLStats)
	g.Get("/reports/hotspots", helpers.VerifyToken, helpers.RequireRoles("ADMIN", "CUSTOMER_SERVICE"), h.HotLocations)
	// Polling endpoint for updates
	g.Get("/updates", helpers.VerifyToken, helpers.RequireRoles("ADMIN", "CUSTOMER_SERVICE", "NOC", "TECHNICIAN"), h.UpdatesSince)

	// Technician workflow
	g.Post("/:id/accept", helpers.VerifyToken, helpers.RequireRoles("ADMIN", "TECHNICIAN"), h.Accept)
	g.Post("/:id/otw", helpers.VerifyToken, helpers.RequireRoles("SUPERADMIN", "TECHNICIAN"), h.TechnicianOTW)
	// Consolidated team assignment endpoint with validation
	g.Post("/:id/team", helpers.VerifyToken, helpers.RequireRoles("ADMIN", "TECHNICIAN"), h.UpsertTechnicianTeam)
	// Fetch current team members for a ticket
	g.Get("/:id/team-members", helpers.VerifyToken, helpers.RequireRoles("ADMIN", "TECHNICIAN", "CUSTOMER_SERVICE"), h.GetTechnicianTeamMembers)
	g.Post("/:id/steps", helpers.VerifyToken, helpers.RequireRoles("ADMIN", "TECHNICIAN"), h.AddStep)
	g.Post("/:id/technician-completed", helpers.VerifyToken, helpers.RequireRoles("ADMIN", "TECHNICIAN"), h.MarkTechnicianCompleted)

	// Network architecture
	g.Post("/:id/network-architecture", helpers.VerifyToken, helpers.RequireRoles("ADMIN", "TECHNICIAN"), h.SetNetworkArchitecture)

	// Technician workflow routes
	g.Get("/technician-steps", helpers.VerifyToken, helpers.RequireRoles("ADMIN", "TECHNICIAN"), h.GetTechnicianSteps)
	g.Get("/spare-parts", helpers.VerifyToken, helpers.RequireRoles("ADMIN", "TECHNICIAN"), h.GetSpareParts)
	g.Get("/:id/technician-checklist", helpers.VerifyToken, helpers.RequireRoles("ADMIN", "TECHNICIAN", "CUSTOMER_SERVICE"), h.GetTechnicianChecklist)
	g.Get("/:id/technician-steps", helpers.VerifyToken, helpers.RequireRoles("ADMIN", "TECHNICIAN", "CUSTOMER_SERVICE"), h.GetTicketTechnicianSteps)
	g.Post("/:id/technician-step", helpers.VerifyToken, helpers.RequireRoles("ADMIN", "TECHNICIAN"), h.UpdateTechnicianStep)
	g.Post("/:id/technician-selfie", helpers.VerifyToken, helpers.RequireRoles("ADMIN", "TECHNICIAN"), h.SaveSelfieStep)
	g.Get("/:id/technician-selfie", helpers.VerifyToken, helpers.RequireRoles("ADMIN", "TECHNICIAN", "CUSTOMER_SERVICE"), h.GetSelfieStep)
	g.Get("/:id/technician-progress", helpers.VerifyToken, helpers.RequireRoles("ADMIN", "TECHNICIAN", "CUSTOMER_SERVICE"), h.GetTechnicianStepProgress)
	g.Post("/:id/technician-complete", helpers.VerifyToken, helpers.RequireRoles("ADMIN", "TECHNICIAN"), h.MarkTechnicianJobCompleted)

	// CS verification/close & rejection (WO-09)
	g.Post("/:id/verify-close", helpers.VerifyToken, helpers.RequireRoles("ADMIN", "SUPERADMIN", "CUSTOMER_SERVICE", "NOC", "MANAJEMEN"), h.VerifyAndClose)
	g.Post("/:id/verify-reject", helpers.VerifyToken, helpers.RequireRoles("ADMIN", "SUPERADMIN", "CUSTOMER_SERVICE", "NOC", "MANAJEMEN"), h.VerifyReject)

	// Tahap 4 Work Order lifecycle, assignment conflict check, field report, signature & inventory (WO-03..WO-07, INV-03..INV-03C)
	g.Post("/:id/assign-member", helpers.VerifyToken, helpers.RequireRoles("ADMIN", "SUPERADMIN", "CUSTOMER_SERVICE", "NOC"), h.AssignMember)
	g.Post("/:id/reject", helpers.VerifyToken, helpers.RequireRoles("ADMIN", "SUPERADMIN", "TECHNICIAN"), h.RejectTicket)
	g.Get("/:id/assignment-logs", helpers.VerifyToken, helpers.RequireRoles("ADMIN", "SUPERADMIN", "CUSTOMER_SERVICE", "NOC", "TECHNICIAN", "MANAJEMEN"), h.GetAssignmentLogs)
	g.Post("/:id/wo-status", helpers.VerifyToken, helpers.RequireRoles("ADMIN", "SUPERADMIN", "TECHNICIAN"), h.UpdateWOStatus)
	g.Get("/:id/wo-status-logs", helpers.VerifyToken, helpers.RequireRoles("ADMIN", "SUPERADMIN", "CUSTOMER_SERVICE", "NOC", "TECHNICIAN", "MANAJEMEN"), h.GetWOStatusLogs)
	g.Post("/:id/field-report", helpers.VerifyToken, helpers.RequireRoles("ADMIN", "SUPERADMIN", "TECHNICIAN"), h.SubmitFieldReport)
	g.Post("/:id/signature", helpers.VerifyToken, helpers.RequireRoles("ADMIN", "SUPERADMIN", "TECHNICIAN"), h.SaveCustomerSignature)
	g.Get("/:id/berita-acara", helpers.VerifyToken, helpers.RequireRoles("ADMIN", "SUPERADMIN", "CUSTOMER_SERVICE", "NOC", "TECHNICIAN", "MANAJEMEN"), h.GetBeritaAcara)
	g.Post("/:id/materials", helpers.VerifyToken, helpers.RequireRoles("ADMIN", "SUPERADMIN", "TECHNICIAN"), h.AddTicketMaterials)
	g.Get("/:id/materials", helpers.VerifyToken, helpers.RequireRoles("ADMIN", "SUPERADMIN", "CUSTOMER_SERVICE", "NOC", "TECHNICIAN", "MANAJEMEN"), h.ListTicketMaterials)
	g.Get("/:id/customer-assets", helpers.VerifyToken, helpers.RequireRoles("ADMIN", "SUPERADMIN", "CUSTOMER_SERVICE", "NOC", "TECHNICIAN"), h.GetTicketCustomerAssets)
	g.Post("/:id/replace-router", helpers.VerifyToken, helpers.RequireRoles("ADMIN", "SUPERADMIN", "TECHNICIAN", "NOC"), h.ReplaceTicketRouter)
	g.Post("/:id/dismantle-return", helpers.VerifyToken, helpers.RequireRoles("ADMIN", "SUPERADMIN", "TECHNICIAN", "NOC"), h.DismantleReturnAssets)

	// Debug endpoint to test role extraction
	g.Get("/debug/role", helpers.VerifyToken, func(c *fiber.Ctx) error {
		log.Println("Debug endpoint accessed")
		role := c.Locals("role").(string)
		userID := c.Locals("user_id").(string)

		// Use the same normalization as RequireRoles
		normalizedRole := helpers.NormalizeRole(role)

		return helpers.ResponseUtils(c, 200, true, "debug", fiber.Map{
			"role":            role,
			"user_id":         userID,
			"normalized_role": normalizedRole,
		})
	})

	// Accumulation management routes
	log.Println("TicketRoutes: Registering accumulation routes...")
	log.Println("TicketRoutes: Creating accumulation service...")
	accumulationService := services.NewAccumulationService(db)
	log.Println("TicketRoutes: Accumulation service created successfully")
	log.Println("TicketRoutes: Creating accumulation handler...")
	accumulationHandler := NewAccumulationHandler(accumulationService)
	log.Println("TicketRoutes: Accumulation handler created successfully")

	// Accumulation endpoints
	g.Get("/:id/similar", helpers.VerifyToken, helpers.RequireRoles("ADMIN", "CUSTOMER_SERVICE", "NOC", "TECHNICIAN"), accumulationHandler.GetSimilarTroubles)
	g.Post("/accumulation", helpers.VerifyToken, helpers.RequireRoles("ADMIN", "CUSTOMER_SERVICE"), accumulationHandler.UpdateAccumulation)
	g.Post("/accumulation/auto-detect", helpers.VerifyToken, helpers.RequireRoles("ADMIN", "CUSTOMER_SERVICE"), accumulationHandler.AutoDetectAndGroup)
	g.Get("/accumulation/stats", helpers.VerifyToken, helpers.RequireRoles("ADMIN", "CUSTOMER_SERVICE", "NOC", "TECHNICIAN"), accumulationHandler.GetAccumulationStats)
	g.Get("/accumulation/high", helpers.VerifyToken, helpers.RequireRoles("ADMIN", "CUSTOMER_SERVICE", "NOC", "TECHNICIAN"), accumulationHandler.GetHighAccumulationTickets)
	g.Get("/:id<int>", helpers.VerifyToken, helpers.RequireRoles("ADMIN", "SUPERADMIN", "CUSTOMER_SERVICE", "NOC", "TECHNICIAN", "MANAJEMEN"), h.GetByID)

	log.Println("TicketRoutes: Accumulation routes registered successfully")

	log.Println("TicketRoutes: All routes registered successfully")
}
