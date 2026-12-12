package bandwidth

import (
	"net/http"

	"skripsi-be/internal/helpers"

	"github.com/gofiber/fiber/v2"
)

type Handler struct {
	svc *Service
}

func NewHandler(svc *Service) *Handler {
	return &Handler{svc: svc}
}

func (h *Handler) IngestSamples(c *fiber.Ctx) error {
	var batch struct {
		Samples []SampleInput `json:"samples"`
	}
	if err := c.BodyParser(&batch); err == nil && len(batch.Samples) > 0 {
		items, err := h.svc.IngestSamples(batch.Samples)
		if err != nil {
			return helpers.ResponseUtils(c, http.StatusBadRequest, false, err.Error(), nil)
		}
		return helpers.ResponseUtils(c, http.StatusCreated, true, "Sampel bandwidth MRTG tersimpan", fiber.Map{
			"count": len(items),
			"items": items,
		})
	}
	var single SampleInput
	if err := c.BodyParser(&single); err != nil {
		return helpers.ResponseUtils(c, http.StatusBadRequest, false, "Body request tidak valid", nil)
	}
	items, err := h.svc.IngestSamples([]SampleInput{single})
	if err != nil {
		return helpers.ResponseUtils(c, http.StatusBadRequest, false, err.Error(), nil)
	}
	return helpers.ResponseUtils(c, http.StatusCreated, true, "Sampel bandwidth MRTG tersimpan", items[0])
}

func (h *Handler) GetCustomerBandwidth(c *fiber.Ctx) error {
	res, err := h.svc.GetCustomerMRTG(c.Params("customerId"), c.Query("range", "24h"))
	if err != nil {
		return helpers.ResponseUtils(c, http.StatusInternalServerError, false, err.Error(), nil)
	}
	return helpers.ResponseUtils(c, http.StatusOK, true, "Grafik bandwidth MRTG pelanggan dimuat", res)
}

func (h *Handler) PruneSamples(c *fiber.Ctx) error {
	var req struct {
		RetentionDays int `json:"retention_days"`
	}
	_ = c.BodyParser(&req)
	deleted, err := PruneOldSamples(h.svc.db, req.RetentionDays)
	if err != nil {
		return helpers.ResponseUtils(c, http.StatusInternalServerError, false, err.Error(), nil)
	}
	return helpers.ResponseUtils(c, http.StatusOK, true, "Retensi sampel bandwidth MRTG dibersihkan", fiber.Map{
		"deleted_rows": deleted,
	})
}

func (h *Handler) PollMikroTik(c *fiber.Ctx) error {
	return helpers.ResponseUtils(c, http.StatusOK, true, "Status polling MikroTik MRTG", h.svc.PollMikroTikStatus())
}
