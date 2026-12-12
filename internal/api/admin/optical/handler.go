package optical

import (
	"net/http"
	"strconv"
	"time"

	"skripsi-be/internal/helpers"
	"skripsi-be/internal/models/entities"

	"github.com/gofiber/fiber/v2"
)

type Handler struct {
	svc *Service
}

func NewHandler(svc *Service) *Handler {
	return &Handler{svc: svc}
}

func (h *Handler) GetRules(c *fiber.Ctx) error {
	rule, err := h.svc.GetOrCreateDefaultRule()
	if err != nil {
		return helpers.ResponseUtils(c, http.StatusInternalServerError, false, err.Error(), nil)
	}
	return helpers.ResponseUtils(c, http.StatusOK, true, "Konfigurasi ambang batas redaman berhasil dimuat", rule)
}

func (h *Handler) UpdateRules(c *fiber.Ctx) error {
	var req entities.OpticalAlertRule
	if err := c.BodyParser(&req); err != nil {
		return helpers.ResponseUtils(c, http.StatusBadRequest, false, "Body request tidak valid", nil)
	}
	rule, err := h.svc.UpdateRule(req)
	if err != nil {
		return helpers.ResponseUtils(c, http.StatusBadRequest, false, err.Error(), nil)
	}
	return helpers.ResponseUtils(c, http.StatusOK, true, "Konfigurasi ambang batas redaman diperbarui", rule)
}

func (h *Handler) IngestReadings(c *fiber.Ctx) error {
	var batch struct {
		Readings []ReadingInput `json:"readings"`
	}
	if err := c.BodyParser(&batch); err == nil && len(batch.Readings) > 0 {
		items, alerted, err := h.svc.IngestBatch(batch.Readings)
		if err != nil {
			return helpers.ResponseUtils(c, http.StatusBadRequest, false, err.Error(), nil)
		}
		return helpers.ResponseUtils(c, http.StatusCreated, true, "Batch pembacaan optik ONU tersimpan", fiber.Map{
			"count":         len(items),
			"alerted_count": alerted,
			"items":         items,
		})
	}
	var single ReadingInput
	if err := c.BodyParser(&single); err != nil {
		return helpers.ResponseUtils(c, http.StatusBadRequest, false, "Body request tidak valid", nil)
	}
	rec, alerted, err := h.svc.IngestReading(single)
	if err != nil {
		return helpers.ResponseUtils(c, http.StatusBadRequest, false, err.Error(), nil)
	}
	return helpers.ResponseUtils(c, http.StatusCreated, true, "Pembacaan optik ONU tersimpan", fiber.Map{
		"reading": rec,
		"alerted": alerted,
	})
}

func (h *Handler) PollDevices(c *fiber.Ctx) error {
	res, err := h.svc.PollGenieACSOrSNMP()
	if err != nil {
		return helpers.ResponseUtils(c, http.StatusBadGateway, false, err.Error(), nil)
	}
	return helpers.ResponseUtils(c, http.StatusOK, true, "Polling adapter optik selesai", res)
}

func (h *Handler) ListLatest(c *fiber.Ctx) error {
	rows, err := h.svc.ListLatest(c.Query("status"), c.Query("node_id"))
	if err != nil {
		return helpers.ResponseUtils(c, http.StatusInternalServerError, false, err.Error(), nil)
	}
	return helpers.ResponseUtils(c, http.StatusOK, true, "Status redaman optik ONU terbaru dimuat", rows)
}

func (h *Handler) GetCustomerTrend(c *fiber.Ctx) error {
	days, _ := strconv.Atoi(c.Query("days", "30"))
	rows, err := h.svc.GetCustomerTrend(c.Params("customerId"), days)
	if err != nil {
		return helpers.ResponseUtils(c, http.StatusInternalServerError, false, err.Error(), nil)
	}
	return helpers.ResponseUtils(c, http.StatusOK, true, "Riwayat tren redaman optik pelanggan dimuat", rows)
}

func (h *Handler) EvaluateAlerts(c *fiber.Ctx) error {
	sent, err := h.svc.EvaluateAllLatest(time.Now())
	if err != nil {
		return helpers.ResponseUtils(c, http.StatusInternalServerError, false, err.Error(), nil)
	}
	return helpers.ResponseUtils(c, http.StatusOK, true, "Evaluasi peringatan redaman selesai", fiber.Map{
		"alerts_triggered": sent,
	})
}
