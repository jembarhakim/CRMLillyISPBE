package account

import (
	"skripsi-be/internal/config/database"
	"skripsi-be/internal/helpers"

	"github.com/gofiber/fiber/v2"
)

func AdminAccountRoute(app fiber.Router) {
	db := database.GetDB()
	repository := NewAdminAccountRepository(db)
	service := NewAdminAccountService(repository)
	handler := NewAdminAccountHandler(service)

	app.Use(helpers.VerifyToken)
	app.Get("/", helpers.RequireRoles("SUPERADMIN", "FINANCE", "MANAJEMEN", "CUSTOMER_SERVICE"), handler.GetAllAdminAccountHandler)
	app.Get("/:id", helpers.RequireRoles("SUPERADMIN", "FINANCE", "MANAJEMEN", "CUSTOMER_SERVICE"), handler.GetByIdAdminAccountHandler)
	app.Post("/", helpers.RequireRoles("SUPERADMIN", "FINANCE"), handler.CreateAdminAccountHandler)
	app.Put("/:id", helpers.RequireRoles("SUPERADMIN", "FINANCE"), handler.UpdateAdminAccountHandler)
	app.Delete("/:id", helpers.RequireRoles("SUPERADMIN", "FINANCE"), handler.DeleteAdminAccountHandler)
}
