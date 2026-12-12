package faq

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

func (h *Handler) ListAdmin(c *fiber.Ctx) error {
	activeOnly := c.Query("active_only") == "true"
	rows, err := h.svc.ListArticles(c.Query("category"), c.Query("search"), activeOnly)
	if err != nil {
		return helpers.ResponseUtils(c, http.StatusInternalServerError, false, err.Error(), nil)
	}
	return helpers.ResponseUtils(c, http.StatusOK, true, "Daftar artikel FAQ dimuat", rows)
}

func (h *Handler) CreateAdmin(c *fiber.Ctx) error {
	var req FAQInput
	if err := c.BodyParser(&req); err != nil {
		return helpers.ResponseUtils(c, http.StatusBadRequest, false, "Body request tidak valid", nil)
	}
	dto, err := h.svc.CreateArticle(req)
	if err != nil {
		return helpers.ResponseUtils(c, http.StatusBadRequest, false, err.Error(), nil)
	}
	return helpers.ResponseUtils(c, http.StatusCreated, true, "Artikel FAQ berhasil ditambahkan", dto)
}

func (h *Handler) UpdateAdmin(c *fiber.Ctx) error {
	var req FAQInput
	if err := c.BodyParser(&req); err != nil {
		return helpers.ResponseUtils(c, http.StatusBadRequest, false, "Body request tidak valid", nil)
	}
	dto, err := h.svc.UpdateArticle(c.Params("id"), req)
	if err != nil {
		status := http.StatusBadRequest
		if errors.Is(err, gorm.ErrRecordNotFound) {
			status = http.StatusNotFound
		}
		return helpers.ResponseUtils(c, status, false, err.Error(), nil)
	}
	return helpers.ResponseUtils(c, http.StatusOK, true, "Artikel FAQ diperbarui", dto)
}

func (h *Handler) DeleteAdmin(c *fiber.Ctx) error {
	if err := h.svc.DeleteArticle(c.Params("id")); err != nil {
		status := http.StatusBadRequest
		if errors.Is(err, gorm.ErrRecordNotFound) {
			status = http.StatusNotFound
		}
		return helpers.ResponseUtils(c, status, false, err.Error(), nil)
	}
	return helpers.ResponseUtils(c, http.StatusOK, true, "Artikel FAQ dihapus", nil)
}

func (h *Handler) ListCustomer(c *fiber.Ctx) error {
	rows, err := h.svc.ListArticles(c.Query("category"), c.Query("search"), true)
	if err != nil {
		return helpers.ResponseUtils(c, http.StatusInternalServerError, false, err.Error(), nil)
	}
	return helpers.ResponseUtils(c, http.StatusOK, true, "Pusat bantuan FAQ dimuat", rows)
}

func (h *Handler) MarkHelpful(c *fiber.Ctx) error {
	cnt, err := h.svc.MarkHelpful(c.Params("id"))
	if err != nil {
		status := http.StatusBadRequest
		if errors.Is(err, gorm.ErrRecordNotFound) {
			status = http.StatusNotFound
		}
		return helpers.ResponseUtils(c, status, false, err.Error(), nil)
	}
	return helpers.ResponseUtils(c, http.StatusOK, true, "Terima kasih atas masukan Anda", fiber.Map{
		"helpful_count": cnt,
	})
}

func (h *Handler) CustomerChatbot(c *fiber.Ctx) error {
	var req struct {
		Message string `json:"message"`
	}
	if err := c.BodyParser(&req); err != nil {
		return helpers.ResponseUtils(c, http.StatusBadRequest, false, "Body request tidak valid", nil)
	}
	custID, _ := c.Locals("customer_id").(string)
	res, err := h.svc.HandleChatbot(custID, req.Message)
	if err != nil {
		return helpers.ResponseUtils(c, http.StatusBadRequest, false, err.Error(), nil)
	}
	return helpers.ResponseUtils(c, http.StatusOK, true, "Respon asisten mandiri", res)
}
