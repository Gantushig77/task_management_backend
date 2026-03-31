package middleware

import (
	"errors"
	"net/http"

	"github.com/gofiber/fiber/v2"
)

type APIError struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

func ErrorHandler() fiber.ErrorHandler {
	return func(c *fiber.Ctx, err error) error {
		var fe *fiber.Error
		if errors.As(err, &fe) {
			return c.Status(fe.Code).JSON(APIError{
				Code:    http.StatusText(fe.Code),
				Message: fe.Message,
			})
		}

		return c.Status(http.StatusInternalServerError).JSON(APIError{
			Code:    http.StatusText(http.StatusInternalServerError),
			Message: "internal server error",
		})
	}
}

