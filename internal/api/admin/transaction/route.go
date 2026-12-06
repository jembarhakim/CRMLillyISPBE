package transaction

import (
	"skripsi-be/internal/config/database"
	"skripsi-be/internal/helpers"

	"github.com/gofiber/fiber/v2"
)

func AdminTrasactionRoute(app fiber.Router) {
	db := database.GetDB()
	repository := NewAdminTransactionRepository(db)
	service := NewAdminTransactionService(repository)
	handler := NewAdminTransactionHandler(service)

	app.Use(helpers.VerifyToken)
	app.Get("/", helpers.RequireRoles("SUPERADMIN", "FINANCE", "MANAJEMEN", "CUSTOMER_SERVICE"), handler.GetAllAdminTransactionHandlerStruct)
	app.Get("/:id", helpers.RequireRoles("SUPERADMIN", "FINANCE", "MANAJEMEN", "CUSTOMER_SERVICE"), handler.GetByIdAdminTransactionHandlerStruct)
	app.Get("/:id/sync", helpers.RequireRoles("SUPERADMIN", "FINANCE"), handler.SyncAdminTransactionHandlerStruct)
	app.Post("/", helpers.RequireRoles("SUPERADMIN", "FINANCE"), handler.CreateAdminTransactionHandlerStruct)
	app.Put("/:id", helpers.RequireRoles("SUPERADMIN", "FINANCE"), handler.UpdateAdminTransactionHandlerStruct)
	app.Delete("/:id", helpers.RequireRoles("SUPERADMIN", "FINANCE"), handler.DeleteAdminTransactionHandlerStruct)
}
