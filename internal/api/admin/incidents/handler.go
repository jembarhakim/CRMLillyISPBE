package incidents

import (
	"errors"
	"net/http"

	"skripsi-be/internal/helpers"

	"github.com/gofiber/fiber/v2"
	"gorm.io/gorm"
)

type Handler struct {
	svc *Service
}

func NewHandler(svc *Service) *Handler {
	return &Handler{svc: svc}
}

func (h *Handler) ListIncidents(c *fiber.Ctx) error {
	rows, err := h.svc.ListIncidents(c.Query("status"))
	if err != nil {
		return helpers.ResponseUtils(c, http.StatusInternalServerError, false, err.Error(), nil)
	}
	return helpers.ResponseUtils(c, http.StatusOK, true, "Daftar insiden massal berhasil dimuat", rows)
}

func (h *Handler) GetIncident(c *fiber.Ctx) error {
	det, err := h.svc.GetIncident(c.Params("id"))
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return helpers.ResponseUtils(c, http.StatusNotFound, false, "Insiden tidak ditemukan", nil)
		}
		return helpers.ResponseUtils(c, http.StatusInternalServerError, false, err.Error(), nil)
	}
	return helpers.ResponseUtils(c, http.StatusOK, true, "Detail insiden massal dimuat", det)
}

func (h *Handler) CreateIncident(c *fiber.Ctx) error {
	var req IncidentInput
	if err := c.BodyParser(&req); err != nil {
		return helpers.ResponseUtils(c, http.StatusBadRequest, false, "Body request tidak valid", nil)
	}
	actorID, _ := c.Locals("user_id").(string)
	inc, err := h.svc.CreateIncident(req, actorID)
	if err != nil {
		return helpers.ResponseUtils(c, http.StatusBadRequest, false, err.Error(), nil)
	}
	return helpers.ResponseUtils(c, http.StatusCreated, true, "Insiden massal berhasil dibuat", inc)
}

func (h *Handler) UpdateIncident(c *fiber.Ctx) error {
	var req IncidentInput
	if err := c.BodyParser(&req); err != nil {
		return helpers.ResponseUtils(c, http.StatusBadRequest, false, "Body request tidak valid", nil)
	}
	inc, err := h.svc.UpdateIncident(c.Params("id"), req)
	if err != nil {
		status := http.StatusBadRequest
		if errors.Is(err, gorm.ErrRecordNotFound) {
			status = http.StatusNotFound
		}
		return helpers.ResponseUtils(c, status, false, err.Error(), nil)
	}
	return helpers.ResponseUtils(c, http.StatusOK, true, "Insiden massal diperbarui", inc)
}

func (h *Handler) ResolveIncident(c *fiber.Ctx) error {
	inc, err := h.svc.ResolveIncident(c.Params("id"))
	if err != nil {
		status := http.StatusInternalServerError
		if errors.Is(err, gorm.ErrRecordNotFound) {
			status = http.StatusNotFound
		}
		return helpers.ResponseUtils(c, status, false, err.Error(), nil)
	}
	return helpers.ResponseUtils(c, http.StatusOK, true, "Insiden massal ditandai selesai", inc)
}

func (h *Handler) BroadcastIncident(c *fiber.Ctx) error {
	cnt, err := h.svc.BroadcastIncident(c.Params("id"))
	if err != nil {
		return helpers.ResponseUtils(c, http.StatusBadRequest, false, err.Error(), nil)
	}
	return helpers.ResponseUtils(c, http.StatusOK, true, "Broadcast notifikasi insiden dikirim", fiber.Map{
		"queued_recipients": cnt,
	})
}

func (h *Handler) DetectIncidents(c *fiber.Ctx) error {
	var opts DetectOptions
	_ = c.BodyParser(&opts)
	rep, err := h.svc.DetectAndProcess(opts)
	if err != nil {
		return helpers.ResponseUtils(c, http.StatusInternalServerError, false, err.Error(), nil)
	}
	return helpers.ResponseUtils(c, http.StatusOK, true, "Deteksi insiden massal selesai", rep)
}

func (h *Handler) GetCustomerActiveOutages(c *fiber.Ctx) error {
	customerID, _ := c.Locals("customer_id").(string)
	if customerID == "" {
		return helpers.ResponseUtils(c, http.StatusUnauthorized, false, "Sesi pelanggan tidak valid", nil)
	}
	items, err := h.svc.GetCustomerActiveOutages(customerID)
	if err != nil {
		return helpers.ResponseUtils(c, http.StatusInternalServerError, false, err.Error(), nil)
	}
	return helpers.ResponseUtils(c, http.StatusOK, true, "Informasi gangguan area aktif dimuat", items)
}
