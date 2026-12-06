package auditlog

import (
	"net/http"
	"strconv"
	"strings"

	"skripsi-be/internal/helpers"

	"github.com/gofiber/fiber/v2"
)

type Handler struct {
	service ServiceInterface
}

func NewHandler(service ServiceInterface) *Handler {
	return &Handler{service: service}
}

func (h *Handler) List(c *fiber.Ctx) error {
	page, _ := strconv.Atoi(c.Query("page", "1"))
	limit, _ := strconv.Atoi(c.Query("limit", "20"))

	result, err := h.service.List(FilterParams{
		Entity:   c.Query("entity"),
		UserID:   c.Query("user_id"),
		Action:   c.Query("action"),
		RecordID: c.Query("record_id"),
		DateFrom: c.Query("date_from"),
		DateTo:   c.Query("date_to"),
		Search:   c.Query("search"),
		Page:     page,
		Limit:    limit,
	})
	if err != nil {
		return helpers.ResponseUtils(c, http.StatusInternalServerError, false, "Failed to load audit logs: "+err.Error(), nil)
	}
	return helpers.ResponseUtils(c, http.StatusOK, true, "Audit logs retrieved", result)
}

func (h *Handler) GetByID(c *fiber.Ctx) error {
	id := strings.TrimSpace(c.Params("id"))
	if id == "" {
		return helpers.ResponseUtils(c, http.StatusBadRequest, false, "Audit log ID is required", nil)
	}
	item, err := h.service.GetByID(id)
	if err != nil {
		return helpers.ResponseUtils(c, http.StatusNotFound, false, "Audit log not found", nil)
	}
	return helpers.ResponseUtils(c, http.StatusOK, true, "Audit log retrieved", item)
}

func (h *Handler) RejectImmutableMutation(c *fiber.Ctx) error {
	return helpers.ResponseUtils(c, http.StatusMethodNotAllowed, false, "audit logs are append-only and cannot be modified or deleted", nil)
}
