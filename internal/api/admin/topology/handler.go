package topology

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

func (h *Handler) ListNodes(c *fiber.Ctx) error {
	nodes, err := h.svc.ListNodes(c.Query("node_type"), c.Query("area_id"), c.Query("parent_id"), c.Query("search"))
	if err != nil {
		return helpers.ResponseUtils(c, http.StatusInternalServerError, false, err.Error(), nil)
	}
	return helpers.ResponseUtils(c, http.StatusOK, true, "Daftar node topologi berhasil dimuat", nodes)
}

func (h *Handler) GetTree(c *fiber.Ctx) error {
	tree, err := h.svc.GetTree()
	if err != nil {
		return helpers.ResponseUtils(c, http.StatusInternalServerError, false, err.Error(), nil)
	}
	return helpers.ResponseUtils(c, http.StatusOK, true, "Diagram pohon topologi berhasil dimuat", tree)
}

func (h *Handler) CreateNode(c *fiber.Ctx) error {
	var req NodeCreateInput
	if err := c.BodyParser(&req); err != nil {
		return helpers.ResponseUtils(c, http.StatusBadRequest, false, "Body request tidak valid", nil)
	}
	node, err := h.svc.CreateNode(req)
	if err != nil {
		return helpers.ResponseUtils(c, http.StatusBadRequest, false, err.Error(), nil)
	}
	return helpers.ResponseUtils(c, http.StatusCreated, true, "Node topologi berhasil dibuat", node)
}

func (h *Handler) UpdateNode(c *fiber.Ctx) error {
	var req NodeCreateInput
	if err := c.BodyParser(&req); err != nil {
		return helpers.ResponseUtils(c, http.StatusBadRequest, false, "Body request tidak valid", nil)
	}
	node, err := h.svc.UpdateNode(c.Params("id"), req)
	if err != nil {
		status := http.StatusBadRequest
		if errors.Is(err, gorm.ErrRecordNotFound) {
			status = http.StatusNotFound
		}
		return helpers.ResponseUtils(c, status, false, err.Error(), nil)
	}
	return helpers.ResponseUtils(c, http.StatusOK, true, "Node topologi berhasil diperbarui", node)
}

func (h *Handler) DeleteNode(c *fiber.Ctx) error {
	if err := h.svc.DeleteNode(c.Params("id")); err != nil {
		status := http.StatusBadRequest
		if errors.Is(err, gorm.ErrRecordNotFound) {
			status = http.StatusNotFound
		}
		return helpers.ResponseUtils(c, status, false, err.Error(), nil)
	}
	return helpers.ResponseUtils(c, http.StatusOK, true, "Node topologi berhasil dihapus", nil)
}

func (h *Handler) GetODPCapacity(c *fiber.Ctx) error {
	summary, err := h.svc.GetODPCapacitySummary(c.Query("area_id"))
	if err != nil {
		return helpers.ResponseUtils(c, http.StatusInternalServerError, false, err.Error(), nil)
	}
	return helpers.ResponseUtils(c, http.StatusOK, true, "Kapasitas ODP berhasil dimuat", summary)
}

func (h *Handler) AssignServiceToODP(c *fiber.Ctx) error {
	var req struct {
		ServiceID string `json:"service_id"`
	}
	if err := c.BodyParser(&req); err != nil || req.ServiceID == "" {
		return helpers.ResponseUtils(c, http.StatusBadRequest, false, "service_id wajib diisi", nil)
	}
	node, err := h.svc.AssignServiceToODP(c.Params("id"), req.ServiceID)
	if err != nil {
		return helpers.ResponseUtils(c, http.StatusConflict, false, err.Error(), nil)
	}
	return helpers.ResponseUtils(c, http.StatusOK, true, "Port ODP berhasil dikunci untuk layanan pelanggan", node)
}

func (h *Handler) ReleaseServiceFromODP(c *fiber.Ctx) error {
	var req struct {
		ServiceID string `json:"service_id"`
	}
	if err := c.BodyParser(&req); err != nil || req.ServiceID == "" {
		return helpers.ResponseUtils(c, http.StatusBadRequest, false, "service_id wajib diisi", nil)
	}
	node, err := h.svc.ReleaseServiceFromODP(c.Params("id"), req.ServiceID)
	if err != nil {
		return helpers.ResponseUtils(c, http.StatusBadRequest, false, err.Error(), nil)
	}
	return helpers.ResponseUtils(c, http.StatusOK, true, "Port ODP berhasil dilepas", node)
}

func (h *Handler) ListLinks(c *fiber.Ctx) error {
	links, err := h.svc.ListLinks(c.Query("link_type"))
	if err != nil {
		return helpers.ResponseUtils(c, http.StatusInternalServerError, false, err.Error(), nil)
	}
	return helpers.ResponseUtils(c, http.StatusOK, true, "Daftar jalur kabel FO berhasil dimuat", links)
}

func (h *Handler) CreateLink(c *fiber.Ctx) error {
	var req LinkCreateInput
	if err := c.BodyParser(&req); err != nil {
		return helpers.ResponseUtils(c, http.StatusBadRequest, false, "Body request tidak valid", nil)
	}
	link, err := h.svc.CreateLink(req)
	if err != nil {
		return helpers.ResponseUtils(c, http.StatusBadRequest, false, err.Error(), nil)
	}
	return helpers.ResponseUtils(c, http.StatusCreated, true, "Jalur kabel FO berhasil disimpan", link)
}

func (h *Handler) UpdateLink(c *fiber.Ctx) error {
	var req LinkCreateInput
	if err := c.BodyParser(&req); err != nil {
		return helpers.ResponseUtils(c, http.StatusBadRequest, false, "Body request tidak valid", nil)
	}
	link, err := h.svc.UpdateLink(c.Params("id"), req)
	if err != nil {
		status := http.StatusBadRequest
		if errors.Is(err, gorm.ErrRecordNotFound) {
			status = http.StatusNotFound
		}
		return helpers.ResponseUtils(c, status, false, err.Error(), nil)
	}
	return helpers.ResponseUtils(c, http.StatusOK, true, "Jalur kabel FO berhasil diperbarui", link)
}

func (h *Handler) DeleteLink(c *fiber.Ctx) error {
	if err := h.svc.DeleteLink(c.Params("id")); err != nil {
		status := http.StatusBadRequest
		if errors.Is(err, gorm.ErrRecordNotFound) {
			status = http.StatusNotFound
		}
		return helpers.ResponseUtils(c, status, false, err.Error(), nil)
	}
	return helpers.ResponseUtils(c, http.StatusOK, true, "Jalur kabel FO berhasil dihapus", nil)
}

func (h *Handler) GetMapOverlay(c *fiber.Ctx) error {
	overlay, err := h.svc.GetMapOverlay()
	if err != nil {
		return helpers.ResponseUtils(c, http.StatusInternalServerError, false, err.Error(), nil)
	}
	return helpers.ResponseUtils(c, http.StatusOK, true, "Overlay GIS topologi berhasil dimuat", overlay)
}
