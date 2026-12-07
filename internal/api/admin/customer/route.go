package customer

import (
	"skripsi-be/internal/config/database"
	"skripsi-be/internal/helpers"

	"github.com/gofiber/fiber/v2"
)

func AdminCustomerRoute(app fiber.Router) {
	db := database.GetDB()
	repository := NewAdminCustomerRepository(db)
	service := NewAdminCustomerService(repository)
	handler := NewAdminCustomerHandler(service)

	app.Use(helpers.VerifyToken)
	app.Get("", helpers.RequireRoles("SUPERADMIN", "CUSTOMER_SERVICE", "NOC", "TECHNICIAN", "FINANCE", "MANAJEMEN"), handler.GetAllAdminCustomerHandler)
	app.Get("/filter", helpers.RequireRoles("SUPERADMIN", "CUSTOMER_SERVICE", "NOC", "TECHNICIAN", "FINANCE", "MANAJEMEN"), handler.GetAllAdminCustomerWithFilterHandler)
	app.Get("/:id", helpers.RequireRoles("SUPERADMIN", "CUSTOMER_SERVICE", "NOC", "TECHNICIAN", "FINANCE", "MANAJEMEN"), handler.GetByIdAdminCustomerHandler)
	app.Get("/:id/detail", helpers.RequireRoles("SUPERADMIN", "CUSTOMER_SERVICE", "NOC", "TECHNICIAN", "FINANCE", "MANAJEMEN"), handler.GetByIdDetailAdminCustomerHandler)
	app.Get("/:id/related-records", helpers.RequireRoles("SUPERADMIN", "CUSTOMER_SERVICE"), handler.GetCustomerRelatedRecords)
	app.Post("", helpers.RequireRoles("SUPERADMIN", "CUSTOMER_SERVICE"), handler.CreateAdminCustomerHandler)
	app.Put("/:id", helpers.RequireRoles("SUPERADMIN", "CUSTOMER_SERVICE"), handler.UpdateAdminCustomerHandler)
	app.Post("/:id/isolation", helpers.RequireRoles("SUPERADMIN", "FINANCE", "NOC"), handler.ExecuteCustomerIsolation)
	app.Get("/:id/isolation-logs", helpers.RequireRoles("SUPERADMIN", "FINANCE", "NOC", "CUSTOMER_SERVICE", "MANAJEMEN"), handler.ListCustomerIsolationLogs)
	app.Delete("/:id", helpers.RequireRoles("SUPERADMIN"), handler.DeleteAdminCustomerHandler)
	app.Delete("/:id/with-related", helpers.RequireRoles("SUPERADMIN"), handler.DeleteAdminCustomerWithRelated)

}
