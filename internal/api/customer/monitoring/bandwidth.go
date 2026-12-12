package monitoring

import (
	"skripsi-be/internal/api/admin/bandwidth"
	"skripsi-be/internal/config/database"
	"skripsi-be/internal/helpers"

	"github.com/gofiber/fiber/v2"
)

// GetCustomerBandwidth returns 24h/7d/30d MRTG traffic stats for the authenticated customer (NET-10).
func (h *Handler) GetCustomerBandwidth(c *fiber.Ctx) error {
	customerID, _ := c.Locals("customer_id").(string)
	if customerID == "" {
		return helpers.ResponseUtils(c, 401, false, "Customer ID not found in token", nil)
	}
	svc := bandwidth.NewService(database.GetDB())
	res, err := svc.GetCustomerMRTG(customerID, c.Query("range", "24h"))
	if err != nil {
		return helpers.ResponseUtils(c, 500, false, err.Error(), nil)
	}
	return helpers.ResponseUtils(c, 200, true, "Data pemakaian bandwidth MRTG berhasil dimuat", res)
}
