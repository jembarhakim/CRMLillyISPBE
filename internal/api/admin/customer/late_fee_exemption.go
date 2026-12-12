package customer

import (
	"net/http"

	"skripsi-be/internal/config/database"
	"skripsi-be/internal/helpers"
	"skripsi-be/internal/models/entities"

	"github.com/gofiber/fiber/v2"
)

func (h AdminCustomerHandlerStruct) SetLateFeeExemptionHandler(c *fiber.Ctx) error {
	var req struct {
		ExemptLateFee bool `json:"exempt_late_fee"`
	}
	if err := c.BodyParser(&req); err != nil {
		return helpers.ResponseUtils(c, http.StatusBadRequest, false, "Body request tidak valid", nil)
	}
	db := database.GetDB()
	res := db.Model(&entities.Customer{}).
		Where("id = ?", c.Params("id")).
		Update("exempt_late_fee", req.ExemptLateFee)
	if res.Error != nil {
		return helpers.ResponseUtils(c, http.StatusInternalServerError, false, res.Error.Error(), nil)
	}
	if res.RowsAffected == 0 {
		return helpers.ResponseUtils(c, http.StatusNotFound, false, "Pelanggan tidak ditemukan", nil)
	}
	return helpers.ResponseUtils(c, http.StatusOK, true, "Status pengecualian denda diperbarui", fiber.Map{
		"customer_id":     c.Params("id"),
		"exempt_late_fee": req.ExemptLateFee,
	})
}
