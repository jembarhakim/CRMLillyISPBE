package incidents

import (
	"skripsi-be/internal/config/database"
	"skripsi-be/internal/helpers"

	"github.com/gofiber/fiber/v2"
)

func AdminIncidentsRoute(router fiber.Router) {
	svc := NewService(database.GetDB())
	h := NewHandler(svc)

	readRoles := []string{"SUPERADMIN", "ADMIN", "NOC", "CUSTOMER_SERVICE", "MANAJEMEN", "TECHNICIAN"}
	writeRoles := []string{"SUPERADMIN", "ADMIN", "NOC", "CUSTOMER_SERVICE"}

	router.Use(helpers.VerifyToken)
	router.Post("/detect", helpers.RequireRoles(writeRoles...), h.DetectIncidents)
	router.Get("/", helpers.RequireRoles(readRoles...), h.ListIncidents)
	router.Post("/", helpers.RequireRoles(writeRoles...), h.CreateIncident)
	router.Get("/:id", helpers.RequireRoles(readRoles...), h.GetIncident)
	router.Put("/:id", helpers.RequireRoles(writeRoles...), h.UpdateIncident)
	router.Post("/:id/resolve", helpers.RequireRoles(writeRoles...), h.ResolveIncident)
	router.Post("/:id/broadcast", helpers.RequireRoles(writeRoles...), h.BroadcastIncident)
}

func CustomerOutagesRoute(router fiber.Router) {
	svc := NewService(database.GetDB())
	h := NewHandler(svc)

	router.Get("/active", helpers.CustomerVerifyToken, h.GetCustomerActiveOutages)
}
