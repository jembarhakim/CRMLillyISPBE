package usermanagement

import (
	"skripsi-be/internal/config/database"
	"skripsi-be/internal/helpers"

	"github.com/gofiber/fiber/v2"
)

func AdminUserManagementRoute(app fiber.Router) {

	db := database.GetDB()
	repository := NewAdminUserManagementRepository(db)
	service := NewAdminUserManagementService(repository)
	handler := NewAdminUserManagementHandler(service)

	app.Use(helpers.VerifyToken)
	app.Get("/role-permissions", handler.GetUserRolePermissionsHandler)
	app.Get("/", helpers.RequireRoles("SUPERADMIN", "MANAJEMEN", "CUSTOMER_SERVICE", "FINANCE"), handler.GetAllAdminUserManagementHandler)
	app.Get("/:id", helpers.RequireRoles("SUPERADMIN", "MANAJEMEN", "CUSTOMER_SERVICE", "FINANCE"), handler.GetByIDAdminUserManagementHandler)
	app.Post("/", helpers.RequireRoles("SUPERADMIN"), handler.CreateAdminUserManagementHandler)
	app.Put("/:id", helpers.RequireRoles("SUPERADMIN"), handler.UpdateAdminUserManagementHandler)
	app.Delete("/:id", helpers.RequireRoles("SUPERADMIN"), handler.DeleteAdminUserManagementHandler)
}
