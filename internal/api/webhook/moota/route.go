package moota

import (
	"skripsi-be/internal/config/database"
	"skripsi-be/internal/helpers"

	"github.com/gofiber/fiber/v2"
)

func WebhookMootaRoute(app fiber.Router) {
	db := database.GetDB()
	repository := NewWebhookMootaRepository(db)
	service := NewWebhookMootaService(repository)
	handler := NewWebhookMootaHandler(service)

	// Webhook receiver for Moota bank mutations
	app.Post("/", handler.CreateWebhookMootaHandler)

	// Administrative endpoints protected by staff RBAC
	app.Get("/", helpers.VerifyToken, helpers.RequireRoles("SUPERADMIN", "FINANCE", "MANAJEMEN"), handler.GetAllWebhookMootaHandler)
	app.Get("/:id", helpers.VerifyToken, helpers.RequireRoles("SUPERADMIN", "FINANCE", "MANAJEMEN"), handler.GetByIdWebhookMootaHandler)
	app.Put("/:id", helpers.VerifyToken, helpers.RequireRoles("SUPERADMIN", "FINANCE"), handler.UpdateWebhookMootaHandler)
	app.Delete("/:id", helpers.VerifyToken, helpers.RequireRoles("SUPERADMIN", "FINANCE"), handler.DeleteWebhookMootaHandler)
}
