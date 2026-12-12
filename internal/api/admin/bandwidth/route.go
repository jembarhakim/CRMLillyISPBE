package bandwidth

import (
	"skripsi-be/internal/config/database"
	"skripsi-be/internal/helpers"

	"github.com/gofiber/fiber/v2"
)

func AdminBandwidthRoute(router fiber.Router) {
	svc := NewService(database.GetDB())
	h := NewHandler(svc)

	readRoles := []string{"SUPERADMIN", "ADMIN", "NOC", "TECHNICIAN", "CUSTOMER_SERVICE", "MANAJEMEN", "FINANCE"}
	writeRoles := []string{"SUPERADMIN", "ADMIN", "NOC", "TECHNICIAN"}

	router.Use(helpers.VerifyToken)
	router.Post("/samples", helpers.RequireRoles(writeRoles...), h.IngestSamples)
	router.Post("/poll-mikrotik", helpers.RequireRoles(writeRoles...), h.PollMikroTik)
	router.Post("/prune", helpers.RequireRoles("SUPERADMIN", "ADMIN", "NOC"), h.PruneSamples)
	router.Get("/customers/:customerId", helpers.RequireRoles(readRoles...), h.GetCustomerBandwidth)
}
