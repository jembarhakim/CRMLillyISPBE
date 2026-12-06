package recurring_invoice

import (
	"github.com/gofiber/fiber/v2"

	"skripsi-be/internal/config/database"
	"skripsi-be/internal/helpers"
)

func AdminRecurringInvoiceRoute(app fiber.Router) {
	db := database.GetDB()
	repository := NewAdminRecurringInvoiceRepository(db)
	service := NewAdminRecurringInvoiceService(repository)
	handler := NewAdminRecurringInvoiceHandler(service)

	// Public routes (no auth required)
	app.Get("/:id", handler.GetRecurringInvoiceByIDHandler)
	app.Get("/:id/history", handler.GetRecurringInvoiceHistoryHandler)

	// Protected routes (auth required)
	app.Use(helpers.VerifyToken)
	app.Get("/", helpers.RequireRoles("SUPERADMIN", "FINANCE", "MANAJEMEN", "CUSTOMER_SERVICE"), handler.GetAllRecurringInvoicesHandler)
	app.Post("/", helpers.RequireRoles("SUPERADMIN", "FINANCE"), handler.CreateRecurringInvoiceHandler)
	app.Put("/:id", helpers.RequireRoles("SUPERADMIN", "FINANCE"), handler.UpdateRecurringInvoiceHandler)
	app.Put("/:id/status", helpers.RequireRoles("SUPERADMIN", "FINANCE"), handler.UpdateRecurringInvoiceStatusHandler)
	app.Post("/:id/generate", helpers.RequireRoles("SUPERADMIN", "FINANCE"), handler.GenerateInvoiceFromRecurringHandler)
	app.Delete("/:id", helpers.RequireRoles("SUPERADMIN", "FINANCE"), handler.DeleteRecurringInvoiceHandler)

	// Manual batch trigger
	app.Post("/run-due", helpers.RequireRoles("SUPERADMIN", "FINANCE"), handler.RunDueHandler)
}
