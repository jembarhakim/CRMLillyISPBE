package authapi

import (
	"skripsi-be/internal/api/common/validation"
	"skripsi-be/internal/helpers"
	"strings"

	"github.com/gofiber/fiber/v2"
)

type AuthHandlerStruct struct {
	service *AuthServiceStruct
}

func NewAuthHandler(service *AuthServiceStruct) *AuthHandlerStruct {
	return &AuthHandlerStruct{service}
}

func (s AuthHandlerStruct) LoginAuthHandler(c *fiber.Ctx) error {
	// Handler logic here
	request := new(LoginRequest)
	if err := c.BodyParser(request); err != nil {
		return helpers.ResponseUtils(c, fiber.StatusUnauthorized, false, err.Error(), "")

	}
	// Validate the request
	errorMessages := validation.ValidationRequest(request)
	if errorMessages != nil {
		return helpers.ResponseUtils(c, fiber.StatusUnauthorized, false, strings.Join(errorMessages, ", "), "")
	}

	// Call the service
	user, err := s.service.LoginAuthService(*request)
	if err != nil {
		return helpers.ResponseUtils(c, fiber.StatusUnauthorized, false, err.Error(), "")
	}
	if user == nil {
		return helpers.ResponseUtils(c, fiber.StatusUnauthorized, false, "User Not Found", "")
	}
	// Return the user data
	return helpers.ResponseUtils(c, fiber.StatusOK, true, "Login successful", user)
}

func (s AuthHandlerStruct) LoginCustomerAuthHandler(c *fiber.Ctx) error {
	// Handler logic here
	request := new(LoginCustomerRequest)
	if err := c.BodyParser(request); err != nil {
		return helpers.ResponseUtils(c, fiber.StatusUnauthorized, false, err.Error(), "")
	}
	// Validate the request
	errorMessages := validation.ValidationRequest(request)
	if errorMessages != nil {
		return helpers.ResponseUtils(c, fiber.StatusUnauthorized, false, strings.Join(errorMessages, ", "), "")
	}

	// Call the service
	user, err := s.service.LoginCustomerAuthService(*request)
	if err != nil {
		return helpers.ResponseUtils(c, fiber.StatusUnauthorized, false, err.Error(), "")
	}
	if user == nil {
		return helpers.ResponseUtils(c, fiber.StatusUnauthorized, false, "User Not Found", "")
	}
	// Return the user data
	return helpers.ResponseUtils(c, fiber.StatusOK, true, "Login successful", user)
}

func (s AuthHandlerStruct) ChangeCustomerPasswordHandler(c *fiber.Ctx) error {
	request := new(ChangeCustomerPasswordRequest)
	if err := c.BodyParser(request); err != nil {
		return helpers.ResponseUtils(c, fiber.StatusBadRequest, false, "Invalid request body", err.Error())
	}
	if errorMessages := validation.ValidationRequest(request); errorMessages != nil {
		return helpers.ResponseUtils(c, fiber.StatusBadRequest, false, strings.Join(errorMessages, ", "), nil)
	}

	customerID, ok := c.Locals("customer_id").(string)
	if !ok || customerID == "" {
		return helpers.ResponseUtils(c, fiber.StatusUnauthorized, false, "Customer authentication required", nil)
	}
	if err := s.service.ChangeCustomerPasswordService(customerID, request.NewPassword); err != nil {
		return helpers.ResponseUtils(c, fiber.StatusBadRequest, false, err.Error(), nil)
	}

	return helpers.ResponseUtils(c, fiber.StatusOK, true, "Password berhasil diperbarui", nil)
}

type Verify struct {
	UserId             string `json:"user_id"`
	Role               string `json:"role"`
	MustChangePassword bool   `json:"must_change_password"`
}

func (h *AuthHandlerStruct) VerifyAuthHandler(c *fiber.Ctx) error {
	UserId := c.Locals("user_id").(string)
	Role := c.Locals("role").(string)
	mustChangePassword, _ := c.Locals("must_change_password").(bool)
	// if UserId == "" || Role == "" {
	// 	return helpers.ResponseUtils(c, fiber.StatusUnauthorized, false, "Unauthorized", nil)
	// }
	verify := Verify{
		UserId:             UserId,
		Role:               Role,
		MustChangePassword: mustChangePassword,
	}
	return helpers.ResponseUtils(c, fiber.StatusOK, true, "", verify)
}

// RequestOTPHandler handles POST /api/auth/request-otp
// It sends a 6 digit code to the customer's WhatsApp number.
func (h *AuthHandlerStruct) RequestOTPHandler(c *fiber.Ctx) error {
	request := new(RequestOTPRequest)
	if err := c.BodyParser(request); err != nil {
		return helpers.ResponseUtils(c, fiber.StatusBadRequest, false, err.Error(), nil)
	}

	if errorMessages := validation.ValidationRequest(request); errorMessages != nil {
		return helpers.ResponseUtils(c, fiber.StatusBadRequest, false, strings.Join(errorMessages, ", "), nil)
	}

	result, err := h.service.RequestOTPService(*request)
	if err != nil {
		// Rate limit / invalid phone / unknown number are all client errors.
		return helpers.ResponseUtils(c, fiber.StatusTooManyRequests, false, err.Error(), nil)
	}

	return helpers.ResponseUtils(c, fiber.StatusOK, true, "Kode OTP telah dikirim ke WhatsApp Anda", result)
}

// VerifyOTPHandler handles POST /api/auth/verify-otp
// A successful verification returns a JWT scoped to the CUSTOMER role.
func (h *AuthHandlerStruct) VerifyOTPHandler(c *fiber.Ctx) error {
	request := new(VerifyOTPRequest)
	if err := c.BodyParser(request); err != nil {
		return helpers.ResponseUtils(c, fiber.StatusBadRequest, false, err.Error(), nil)
	}

	if errorMessages := validation.ValidationRequest(request); errorMessages != nil {
		return helpers.ResponseUtils(c, fiber.StatusBadRequest, false, strings.Join(errorMessages, ", "), nil)
	}

	login, err := h.service.VerifyOTPService(*request)
	if err != nil {
		return helpers.ResponseUtils(c, fiber.StatusUnauthorized, false, err.Error(), nil)
	}

	return helpers.ResponseUtils(c, fiber.StatusOK, true, "Login successful", login)
}
