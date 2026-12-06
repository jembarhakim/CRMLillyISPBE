package auditlog

import (
	"skripsi-be/internal/config/database"
	"skripsi-be/internal/helpers"

	"github.com/gofiber/fiber/v2"
)

func AdminAuditLogRoute(app fiber.Router) {
	db := database.GetDB()
	repo := NewRepository(db)
	service := NewService(repo)
	handler := NewHandler(service)

	app.Use(helpers.VerifyToken, helpers.RequireRoles("SUPERADMIN", "MANAJEMEN", "FINANCE"))

	app.Get("/", handler.List)
	app.Get("/:id", handler.GetByID)

	// Explicitly enforce append-only immutability on HTTP routes.
	app.Post("/", handler.RejectImmutableMutation)
	app.Put("/:id", handler.RejectImmutableMutation)
	app.Patch("/:id", handler.RejectImmutableMutation)
	app.Delete("/:id", handler.RejectImmutableMutation)
}
