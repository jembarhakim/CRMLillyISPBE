package optical

import (
	"skripsi-be/internal/config/database"
	"skripsi-be/internal/helpers"

	"github.com/gofiber/fiber/v2"
)

func AdminOpticalRoute(router fiber.Router) {
	svc := NewService(database.GetDB())
	h := NewHandler(svc)

	readRoles := []string{"SUPERADMIN", "ADMIN", "NOC", "TECHNICIAN", "CUSTOMER_SERVICE", "MANAJEMEN"}
	writeRoles := []string{"SUPERADMIN", "ADMIN", "NOC", "TECHNICIAN"}

	router.Use(helpers.VerifyToken)
	router.Get("/rules", helpers.RequireRoles(readRoles...), h.GetRules)
	router.Put("/rules", helpers.RequireRoles(writeRoles...), h.UpdateRules)
	router.Get("/readings/latest", helpers.RequireRoles(readRoles...), h.ListLatest)
	router.Post("/readings", helpers.RequireRoles(writeRoles...), h.IngestReadings)
	router.Post("/poll", helpers.RequireRoles(writeRoles...), h.PollDevices)
	router.Post("/alerts/evaluate", helpers.RequireRoles(writeRoles...), h.EvaluateAlerts)
	router.Get("/customers/:customerId/readings", helpers.RequireRoles(readRoles...), h.GetCustomerTrend)
}
