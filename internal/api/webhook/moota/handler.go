package moota

import (
	"os"
	"strings"

	"skripsi-be/internal/api/common/validation"
	"skripsi-be/internal/helpers"

	"github.com/gofiber/fiber/v2"
)

type WebhookMootaHandlerStruct struct {
	service WebhookMootaServiceInterface
}

func NewWebhookMootaHandler(service WebhookMootaServiceInterface) *WebhookMootaHandlerStruct {
	return &WebhookMootaHandlerStruct{service}
}

func (h WebhookMootaHandlerStruct) GetAllWebhookMootaHandler(c *fiber.Ctx) error {
	areas, err := h.service.GetAllWebhookMootaService()
	if err != nil {
		return helpers.ResponseUtils(c, fiber.StatusBadRequest, false, err.Error(), nil)
	}
	return helpers.ResponseUtils(c, fiber.StatusOK, true, "", areas)
}

func (h WebhookMootaHandlerStruct) GetByIdWebhookMootaHandler(c *fiber.Ctx) error {
	request := IdWebhookMootaRequest{Id: c.Params("id")}
	areas, err := h.service.GetByIdWebhookMootaService(request)
	if err != nil {
		return helpers.ResponseUtils(c, fiber.StatusBadRequest, false, err.Error(), nil)
	}
	return helpers.ResponseUtils(c, fiber.StatusOK, true, "", areas)
}

func (h WebhookMootaHandlerStruct) CreateWebhookMootaHandler(c *fiber.Ctx) error {
	request := []CreateWebhookMootaRequest{}
	if err := c.BodyParser(&request); err != nil {
		return helpers.ResponseUtils(c, fiber.StatusBadRequest, false, err.Error(), nil)
	}

	secret := strings.TrimSpace(os.Getenv("MOOTA_WEBHOOK_SECRET"))
	if !VerifyMootaSignature(c.Body(), c.Get("Signature"), request, secret) {
		return helpers.ResponseUtils(c, fiber.StatusUnauthorized, false, ErrInvalidMootaSignature.Error(), nil)
	}

	for _, vrequest := range request {
		if errValidation := validation.ValidationRequest(&vrequest); errValidation != nil {
			return helpers.ResponseUtils(c, fiber.StatusBadRequest, false, strings.Join(errValidation, ", "), nil)
		}
	}

	summary, err := h.service.CreateWebhookMootaService(request)
	if err != nil {
		return helpers.ResponseUtils(c, fiber.StatusBadRequest, false, err.Error(), nil)
	}

	return helpers.ResponseUtils(c, fiber.StatusOK, true, "Moota mutations processed", summary)
}

func (h WebhookMootaHandlerStruct) UpdateWebhookMootaHandler(c *fiber.Ctx) error {
	request := &UpdateWebhookMootaRequest{}
	request.Id = c.Params("id")
	if err := c.BodyParser(request); err != nil {
		return helpers.ResponseUtils(c, fiber.StatusBadRequest, false, err.Error(), nil)
	}
	if errValidation := validation.ValidationRequest(request); errValidation != nil {
		return helpers.ResponseUtils(c, fiber.StatusBadRequest, false, strings.Join(errValidation, ", "), nil)
	}
	area, err := h.service.UpdateWebhookMootaService(*request)
	if err != nil {
		return helpers.ResponseUtils(c, fiber.StatusBadRequest, false, err.Error(), nil)
	}
	return helpers.ResponseUtils(c, fiber.StatusOK, true, "Success Update Area", area)
}

func (h WebhookMootaHandlerStruct) DeleteWebhookMootaHandler(c *fiber.Ctx) error {
	request := &IdWebhookMootaRequest{Id: c.Params("id")}
	if errValidation := validation.ValidationRequest(request); errValidation != nil {
		return helpers.ResponseUtils(c, fiber.StatusBadRequest, false, strings.Join(errValidation, ", "), nil)
	}
	area, err := h.service.DeleteWebhookMootaService(*request)
	if err != nil {
		return helpers.ResponseUtils(c, fiber.StatusBadRequest, false, err.Error(), nil)
	}
	return helpers.ResponseUtils(c, fiber.StatusOK, true, "Success Delete Area", area)
}
