package mikrotik

import (
	"skripsi-be/internal/helpers"
	"skripsi-be/internal/services"

	"github.com/gofiber/fiber/v2"
)

func MikroTikRoutes(app fiber.Router) {
	// Create handler instance with proper MikroTik service
	handler := NewMikroTikHandler(services.GetSharedMikroTikService())
	routerOSHandler := NewRouterOSHandler()

	// Apply auth middleware
	app.Use(helpers.VerifyToken)

	// Connection management
	app.Post("/connect", helpers.RequireRoles("SUPERADMIN", "NOC"), handler.Connect)
	app.Post("/disconnect", helpers.RequireRoles("SUPERADMIN", "NOC"), handler.Disconnect)
	app.Get("/status", helpers.RequireRoles("SUPERADMIN", "NOC", "CUSTOMER_SERVICE", "MANAJEMEN"), handler.GetStatus)

	// Logs and monitoring
	app.Get("/logs", helpers.RequireRoles("SUPERADMIN", "NOC", "CUSTOMER_SERVICE", "MANAJEMEN"), handler.GetLogs)
	app.Get("/logs/realtime", helpers.RequireRoles("SUPERADMIN", "NOC", "CUSTOMER_SERVICE", "MANAJEMEN"), handler.GetRealTimeLogs)

	// Netwatch devices
	app.Get("/netwatch/devices", helpers.RequireRoles("SUPERADMIN", "NOC", "CUSTOMER_SERVICE", "MANAJEMEN"), handler.GetNetwatchDevices)

	// System information
	app.Get("/system/info", helpers.RequireRoles("SUPERADMIN", "NOC", "CUSTOMER_SERVICE", "MANAJEMEN"), handler.GetSystemInfo)

	// Command execution
	app.Post("/execute", helpers.RequireRoles("SUPERADMIN", "NOC"), handler.ExecuteCommand)

	// Hotspot IP binding management
	app.Post("/hotspot/ip-binding/set-type", helpers.RequireRoles("SUPERADMIN", "FINANCE", "NOC"), handler.SetHotspotIPBindingType)
	app.Get("/hotspot/ip-bindings", helpers.RequireRoles("SUPERADMIN", "NOC", "CUSTOMER_SERVICE", "MANAJEMEN"), handler.GetHotspotIPBindings)
	app.Get("/hotspot/ip-binding/:mac", helpers.RequireRoles("SUPERADMIN", "NOC", "CUSTOMER_SERVICE", "MANAJEMEN"), handler.GetHotspotIPBindingByMAC)

	// DHCP lease management
	app.Post("/dhcp-lease", helpers.RequireRoles("SUPERADMIN", "NOC", "CUSTOMER_SERVICE", "MANAJEMEN"), handler.GetDHCPLease)

	// The Dude monitoring through RouterOS API
	routerOS := app.Group("/routeros")
	routerOS.Post("/connect", helpers.RequireRoles("SUPERADMIN", "NOC"), routerOSHandler.Connect)
	routerOS.Post("/disconnect", helpers.RequireRoles("SUPERADMIN", "NOC"), routerOSHandler.Disconnect)
	routerOS.Get("/status", helpers.RequireRoles("SUPERADMIN", "NOC", "CUSTOMER_SERVICE", "MANAJEMEN"), routerOSHandler.Status)
	routerOS.Get("/dude/devices", helpers.RequireRoles("SUPERADMIN", "NOC", "CUSTOMER_SERVICE", "MANAJEMEN"), routerOSHandler.ListDudeDevices)
	routerOS.Get("/dude/services", helpers.RequireRoles("SUPERADMIN", "NOC", "CUSTOMER_SERVICE", "MANAJEMEN"), routerOSHandler.ListDudeServices)
	routerOS.Get("/hotspot/users", helpers.RequireRoles("SUPERADMIN", "NOC", "CUSTOMER_SERVICE", "MANAJEMEN"), routerOSHandler.ListHotspotUsers)
	routerOS.Get("/hotspot/profiles", helpers.RequireRoles("SUPERADMIN", "NOC", "CUSTOMER_SERVICE", "MANAJEMEN"), routerOSHandler.ListHotspotUserProfiles)
	routerOS.Get("/hotspot/active", helpers.RequireRoles("SUPERADMIN", "NOC", "CUSTOMER_SERVICE", "MANAJEMEN"), routerOSHandler.ListHotspotActiveSessions)
	routerOS.Post("/hotspot/device-bindings/resolve", helpers.RequireRoles("SUPERADMIN", "NOC", "CUSTOMER_SERVICE", "MANAJEMEN"), routerOSHandler.ResolveHotspotDeviceBindings)
	routerOS.Post("/hotspot/device-bindings/set-type", helpers.RequireRoles("SUPERADMIN", "FINANCE", "NOC"), routerOSHandler.SetHotspotDeviceBindingType)
	routerOS.Post("/hotspot/users", helpers.RequireRoles("SUPERADMIN", "FINANCE", "NOC"), routerOSHandler.CreateHotspotUser)
	routerOS.Put("/hotspot/users/:name", helpers.RequireRoles("SUPERADMIN", "FINANCE", "NOC"), routerOSHandler.UpdateHotspotUser)
	routerOS.Delete("/hotspot/users/:name", helpers.RequireRoles("SUPERADMIN", "NOC"), routerOSHandler.DeleteHotspotUser)
	routerOS.Post("/hotspot/active/:name/kick", helpers.RequireRoles("SUPERADMIN", "FINANCE", "NOC"), routerOSHandler.KickHotspotUser)

	// NET-01: Encrypted router/RADIUS credentials management
	app.Get("/credentials", helpers.RequireRoles("SUPERADMIN", "NOC", "MANAJEMEN"), routerOSHandler.ListRouterCredentials)
	app.Post("/credentials", helpers.RequireRoles("SUPERADMIN", "NOC"), routerOSHandler.UpsertRouterCredential)
	app.Delete("/credentials/:id", helpers.RequireRoles("SUPERADMIN"), routerOSHandler.DeleteRouterCredential)

	// PAY-05: Overdue auto-isolation config & manual/dry-run trigger
	app.Get("/auto-isolation/config", helpers.RequireRoles("SUPERADMIN", "FINANCE", "NOC", "MANAJEMEN"), routerOSHandler.GetAutoIsolationConfig)
	app.Post("/auto-isolation/run", helpers.RequireRoles("SUPERADMIN", "FINANCE", "NOC"), routerOSHandler.RunAutoIsolation)
}
