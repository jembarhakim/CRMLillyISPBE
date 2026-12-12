package faq

import (
	"skripsi-be/internal/config/database"
	"skripsi-be/internal/helpers"

	"github.com/gofiber/fiber/v2"
)

func AdminFAQRoute(router fiber.Router) {
	svc := NewService(database.GetDB())
	h := NewHandler(svc)

	readRoles := []string{"SUPERADMIN", "ADMIN", "CUSTOMER_SERVICE", "NOC", "MANAJEMEN", "TECHNICIAN"}
	writeRoles := []string{"SUPERADMIN", "ADMIN", "CUSTOMER_SERVICE", "NOC", "MANAJEMEN"}

	router.Use(helpers.VerifyToken)
	router.Get("/", helpers.RequireRoles(readRoles...), h.ListAdmin)
	router.Post("/", helpers.RequireRoles(writeRoles...), h.CreateAdmin)
	router.Put("/:id", helpers.RequireRoles(writeRoles...), h.UpdateAdmin)
	router.Delete("/:id", helpers.RequireRoles(writeRoles...), h.DeleteAdmin)
}

func CustomerFAQRoute(router fiber.Router) {
	svc := NewService(database.GetDB())
	h := NewHandler(svc)

	router.Use(helpers.CustomerVerifyToken)
	router.Get("/", h.ListCustomer)
	router.Post("/chatbot", h.CustomerChatbot)
	router.Post("/:id/helpful", h.MarkHelpful)
}
