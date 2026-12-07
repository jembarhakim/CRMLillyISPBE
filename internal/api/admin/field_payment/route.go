package field_payment

import (
	"skripsi-be/internal/config/database"
	"skripsi-be/internal/helpers"

	"github.com/gofiber/fiber/v2"
)

func FieldPaymentRoutes(app fiber.Router) {
	handler := NewFieldPaymentHandler(database.GetDB())
	app.Use(helpers.VerifyToken)

	app.Get("/invoices", helpers.RequireRoles("SUPERADMIN", "TECHNICIAN"), handler.GetOpenInvoices)
	app.Get("/my-payments", helpers.RequireRoles("SUPERADMIN", "TECHNICIAN"), handler.GetMyFieldPayments)
	app.Post("/payments", helpers.RequireRoles("SUPERADMIN", "TECHNICIAN"), handler.CreateFieldPayment)
	app.Get("/payments", helpers.RequireRoles("SUPERADMIN", "FINANCE", "MANAJEMEN"), handler.GetPendingPayments)
	app.Post("/closings", helpers.RequireRoles("SUPERADMIN", "FINANCE"), handler.CloseCollectorPayments)
}
