package invoice

import (
	"github.com/gofiber/fiber/v2"

	"skripsi-be/internal/config/database"
	"skripsi-be/internal/helpers"
)

func AdminInvoiceRoute(app fiber.Router) {
	db := database.GetDB()
	repository := NewAdminInvoiceRepository(db)
	service := NewAdminInvoiceService(repository)
	handler := NewAdminInvoiceHandler(service)

	app.Get("/:id", handler.GetByIdAdminInvoiceHandler)
	app.Use(helpers.VerifyToken)
	app.Get("/", helpers.RequireRoles("SUPERADMIN", "FINANCE", "MANAJEMEN", "CUSTOMER_SERVICE"), handler.GetAllAdminInvoiceHandler)
	app.Post("/", helpers.RequireRoles("SUPERADMIN", "FINANCE"), handler.CreateAdminInvoiceHandler)
	app.Put("/:id", helpers.RequireRoles("SUPERADMIN", "FINANCE"), handler.UpdateAdminInvoiceHandler)
	app.Put("/:id/status", helpers.RequireRoles("SUPERADMIN", "FINANCE"), handler.UpdateStatusAdminInvoiceHandler)
	app.Post("/:id/partial-payment", helpers.RequireRoles("SUPERADMIN", "FINANCE"), handler.ProcessPartialPaymentHandler)
	app.Get("/:id/payments", helpers.RequireRoles("SUPERADMIN", "FINANCE", "MANAJEMEN", "CUSTOMER_SERVICE"), handler.GetInvoicePaymentsHandler)
	app.Post("/:id/mark-pdf-viewed", helpers.RequireRoles("SUPERADMIN", "FINANCE", "MANAJEMEN", "CUSTOMER_SERVICE"), handler.MarkPdfViewedHandler)
	app.Post("/print-all-unpaid", helpers.RequireRoles("SUPERADMIN", "FINANCE", "MANAJEMEN", "CUSTOMER_SERVICE"), handler.PrintAllUnpaidInvoicesHandler)
	app.Delete("/:id", helpers.RequireRoles("SUPERADMIN", "FINANCE"), handler.DeleteAdminInvoiceHandler)

	// Router job status & retry endpoints (minimal)
	app.Get("/:id/router-jobs", helpers.RequireRoles("SUPERADMIN", "FINANCE", "MANAJEMEN", "CUSTOMER_SERVICE"), handler.GetRouterJobsByInvoice)
	app.Post("/:id/router-jobs/retry", helpers.RequireRoles("SUPERADMIN", "FINANCE"), handler.RetryRouterJobsByInvoice)

	// PAY-04: Late fee config & manual/dry-run trigger (2-segment paths don't collide with /:id)
	app.Get("/late-fee/config", helpers.RequireRoles("SUPERADMIN", "FINANCE", "MANAJEMEN"), handler.GetLateFeeConfigHandler)
	app.Put("/late-fee/config", helpers.RequireRoles("SUPERADMIN", "FINANCE"), handler.UpdateLateFeeConfigHandler)
	app.Post("/late-fee/run", helpers.RequireRoles("SUPERADMIN", "FINANCE"), handler.RunLateFeeHandler)
}
