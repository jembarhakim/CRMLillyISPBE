package midtrans

import (
	"errors"

	"skripsi-be/internal/helpers"

	"github.com/gofiber/fiber/v2"
)

type WebhookMidtransHandlerStruct struct {
	service WebhookMidtransServiceInterface
}

func NewWebhookMidtransHandler(service WebhookMidtransServiceInterface) *WebhookMidtransHandlerStruct {
	return &WebhookMidtransHandlerStruct{service}
}

func (h WebhookMidtransHandlerStruct) GetAllWebhookMidtransHandler(c *fiber.Ctx) error {
	areas, err := h.service.GetAllWebhookMidtransService()
	if err != nil {
		return helpers.ResponseUtils(c, fiber.StatusBadRequest, false, err.Error(), nil)
	}
	return helpers.ResponseUtils(c, fiber.StatusOK, true, "", areas)
}

func (h WebhookMidtransHandlerStruct) ReceivedWebhookMidtransHandler(c *fiber.Ctx) error {
	request := &MidtransNotification{}
	if err := c.BodyParser(request); err != nil {
		return helpers.ResponseUtils(c, fiber.StatusBadRequest, false, err.Error(), nil)
	}

	result, err := h.service.ReceivedWebhookMidtransService(request)
	if err != nil {
		switch {
		case errors.Is(err, ErrInvalidSignature):
			return helpers.ResponseUtils(c, fiber.StatusUnauthorized, false, err.Error(), nil)
		case errors.Is(err, ErrMisconfigured):
			return helpers.ResponseUtils(c, fiber.StatusInternalServerError, false, err.Error(), nil)
		default:
			return helpers.ResponseUtils(c, fiber.StatusBadRequest, false, err.Error(), nil)
		}
	}
	if result.AlreadyProcessed {
		return helpers.ResponseUtils(c, fiber.StatusOK, true, "Webhook already processed (idempotent)", result)
	}
	return helpers.ResponseUtils(c, fiber.StatusOK, true, "Webhook Received", result)
}
