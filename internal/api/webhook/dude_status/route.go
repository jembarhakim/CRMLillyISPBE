package dude_status

import (
	"skripsi-be/internal/helpers"
	"skripsi-be/internal/services"
	"time"

	"gorm.io/gorm"

	"github.com/gofiber/fiber/v2"
	"github.com/gofiber/websocket/v2"
)

func RegisterRoutes(webhookApp, adminApp fiber.Router, db *gorm.DB) {
	hub := NewHub()
	repository := NewStatusRepository(db)
	service := NewService(repository, hub)
	handler := NewHandler(service)
	go service.StartRouterOSSyncLoop(time.Minute, services.GetSharedRouterOSAPI)

	webhookApp.Post("/", handler.ReceiveStatus)
	webhookApp.Get("/ws", websocket.New(hub.HandleConnection, websocket.Config{
		Origins: []string{
			"http://localhost:3000",
			"http://127.0.0.1:3000",
			"http://localhost:5173",
			"http://127.0.0.1:5173",
			"https://menara.net.id",
			"http://rndpolije.lilly.net.id",
			"https://rndpolije.lilly.net.id",
		},
	}))

	adminApp.Get("/", helpers.VerifyToken, helpers.RequireRoles("ADMIN", "NOC", "CUSTOMER_SERVICE", "MANAJEMEN"), handler.ListDevices)
	adminApp.Get("/down", helpers.VerifyToken, helpers.RequireRoles("ADMIN", "NOC", "CUSTOMER_SERVICE", "MANAJEMEN", "TECHNICIAN"), handler.ListDownDevices)
	adminApp.Post("/import/preview", helpers.VerifyToken, helpers.RequireRoles("ADMIN"), handler.PreviewCSV)
	adminApp.Post("/import", helpers.VerifyToken, helpers.RequireRoles("ADMIN"), handler.ImportCSV)
	adminApp.Delete("/maps", helpers.VerifyToken, helpers.RequireRoles("ADMIN"), handler.DeleteMap)
	adminApp.Put("/:id", helpers.VerifyToken, helpers.RequireRoles("ADMIN", "NOC", "CUSTOMER_SERVICE"), handler.UpdateDeviceDetails)
	adminApp.Post("/ping-all", helpers.VerifyToken, helpers.RequireRoles("ADMIN", "NOC"), handler.StartPingAll)
	adminApp.Get("/ping-all", helpers.VerifyToken, helpers.RequireRoles("ADMIN", "NOC", "CUSTOMER_SERVICE", "MANAJEMEN"), handler.PingAllStatus)
	adminApp.Post("/sync", helpers.VerifyToken, helpers.RequireRoles("ADMIN", "NOC"), handler.StartRouterOSSync)
	adminApp.Get("/sync", helpers.VerifyToken, helpers.RequireRoles("ADMIN", "NOC", "CUSTOMER_SERVICE", "MANAJEMEN"), handler.RouterOSSyncStatus)
	adminApp.Get("/status-logs", helpers.VerifyToken, helpers.RequireRoles("SUPERADMIN", "NOC", "CUSTOMER_SERVICE", "MANAJEMEN"), handler.ListStatusLogs)
}
