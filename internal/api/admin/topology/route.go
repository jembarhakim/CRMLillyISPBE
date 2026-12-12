package topology

import (
	"skripsi-be/internal/config/database"
	"skripsi-be/internal/helpers"

	"github.com/gofiber/fiber/v2"
)

func AdminTopologyRoute(router fiber.Router) {
	svc := NewService(database.GetDB())
	h := NewHandler(svc)

	readRoles := []string{"SUPERADMIN", "ADMIN", "NOC", "TECHNICIAN", "CUSTOMER_SERVICE", "MANAJEMEN", "SALES", "FINANCE"}
	writeRoles := []string{"SUPERADMIN", "ADMIN", "NOC", "TECHNICIAN"}

	router.Use(helpers.VerifyToken)
	router.Get("/tree", helpers.RequireRoles(readRoles...), h.GetTree)
	router.Get("/map-overlay", helpers.RequireRoles(readRoles...), h.GetMapOverlay)
	router.Get("/odp/capacity", helpers.RequireRoles(readRoles...), h.GetODPCapacity)
	router.Post("/odp/:id/assign-service", helpers.RequireRoles(writeRoles...), h.AssignServiceToODP)
	router.Post("/odp/:id/release-service", helpers.RequireRoles(writeRoles...), h.ReleaseServiceFromODP)

	router.Get("/nodes", helpers.RequireRoles(readRoles...), h.ListNodes)
	router.Post("/nodes", helpers.RequireRoles(writeRoles...), h.CreateNode)
	router.Put("/nodes/:id", helpers.RequireRoles(writeRoles...), h.UpdateNode)
	router.Delete("/nodes/:id", helpers.RequireRoles(writeRoles...), h.DeleteNode)

	router.Get("/links", helpers.RequireRoles(readRoles...), h.ListLinks)
	router.Post("/links", helpers.RequireRoles(writeRoles...), h.CreateLink)
	router.Put("/links/:id", helpers.RequireRoles(writeRoles...), h.UpdateLink)
	router.Delete("/links/:id", helpers.RequireRoles(writeRoles...), h.DeleteLink)
}
