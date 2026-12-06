package role

import (
	"skripsi-be/internal/config/database"
	"skripsi-be/internal/helpers"

	"github.com/gofiber/fiber/v2"
)

func AdminRoleRoute(app fiber.Router) {
	db := database.GetDB()
	repository := NewAdminRoleRepository(db)
	service := NewAdminRoleService(repository)
	handler := NewAdminRoleHandler(service)

	app.Use(helpers.VerifyToken)
	app.Get("/", helpers.RequireRoles("SUPERADMIN", "MANAJEMEN"), handler.GetAllAdminRoleHandler)
	app.Get("/:id", helpers.RequireRoles("SUPERADMIN", "MANAJEMEN"), handler.GetByIdAdminRoleHandler)
	app.Post("/", helpers.RequireRoles("SUPERADMIN"), handler.CreateAdminRoleHandler)
	app.Put("/:id", helpers.RequireRoles("SUPERADMIN"), handler.UpdateAdminRoleHandler)
	app.Delete("/:id", helpers.RequireRoles("SUPERADMIN"), handler.DeleteAdminRoleHandler)
}
