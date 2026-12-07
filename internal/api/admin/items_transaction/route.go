package items_transaction

import (
	"skripsi-be/internal/config/database"
	"skripsi-be/internal/helpers"

	"github.com/gofiber/fiber/v2"
)

func ItemsTransactionRoute(router fiber.Router) {
	// Initialize repository, service, and handler
	repository := NewItemsTransactionRepository(database.GetDB())
	service := NewItemsTransactionService(repository)
	handler := NewItemsTransactionHandler(service)

	// Apply auth middleware if needed (assuming you have one)
	// router.Use(authMiddleware)

	// Routes
	router.Get("/", helpers.VerifyToken, helpers.RequireRoles("SUPERADMIN", "CUSTOMER_SERVICE", "TECHNICIAN", "NOC", "MANAJEMEN"), handler.GetAllItemsTransactionHandler)
	router.Get("/:id", helpers.VerifyToken, helpers.RequireRoles("SUPERADMIN", "CUSTOMER_SERVICE", "TECHNICIAN", "NOC", "MANAJEMEN"), handler.GetByIdItemsTransactionHandler)
	router.Post("/", helpers.VerifyToken, helpers.RequireRoles("SUPERADMIN", "CUSTOMER_SERVICE", "TECHNICIAN"), handler.CreateItemsTransactionHandler)
	router.Put("/:id", helpers.VerifyToken, helpers.RequireRoles("SUPERADMIN", "CUSTOMER_SERVICE", "TECHNICIAN"), handler.UpdateItemsTransactionHandler)
	router.Delete("/:id", helpers.VerifyToken, helpers.RequireRoles("SUPERADMIN", "CUSTOMER_SERVICE"), handler.DeleteItemsTransactionHandler)

	// INV-02: stock transfer between holders.
	router.Post("/transfers", helpers.VerifyToken, helpers.RequireRoles("SUPERADMIN", "CUSTOMER_SERVICE", "TECHNICIAN"), handler.CreateTransferHandler)

	// INV-02 (read only): stock per holder and mutation history. Both paths have two segments, so
	// the "/:id" route above cannot capture them.
	router.Get("/stock/balance", helpers.VerifyToken, helpers.RequireRoles("SUPERADMIN", "CUSTOMER_SERVICE", "TECHNICIAN", "NOC", "MANAJEMEN"), handler.GetStockBalanceHandler)
	router.Get("/stock/mutations", helpers.VerifyToken, helpers.RequireRoles("SUPERADMIN", "CUSTOMER_SERVICE", "TECHNICIAN", "NOC", "MANAJEMEN"), handler.GetStockMutationsHandler)
}

