package handler

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gofiber/fiber/v3"
	"github.com/stretchr/testify/assert"

	"laporanharianapi/internal/service"
)

func TestUserHandler_ReassignSupervisor(t *testing.T) {
	t.Run("Success - returns 200 and affected_rows", func(t *testing.T) {
		mockUserSvc := new(UserServiceMock)
		h := NewUserHandler(mockUserSvc)

		reqBody := service.ReassignSupervisorRequest{
			FromSupervisorID: 5,
			ToSupervisorID:   10,
		}
		mockUserSvc.On("ReassignSupervisor", reqBody).Return(int64(4), nil).Once()

		app := fiber.New()
		app.Patch("/users/reassign-supervisor", h.ReassignSupervisor)

		payload, _ := json.Marshal(reqBody)
		req := httptest.NewRequest(http.MethodPatch, "/users/reassign-supervisor", bytes.NewReader(payload))
		req.Header.Set("Content-Type", "application/json")

		resp, err := app.Test(req)
		assert.NoError(t, err)
		assert.Equal(t, http.StatusOK, resp.StatusCode)
		mockUserSvc.AssertExpectations(t)
	})

	t.Run("Fail - invalid JSON returns 400", func(t *testing.T) {
		mockUserSvc := new(UserServiceMock)
		h := NewUserHandler(mockUserSvc)

		app := fiber.New()
		app.Patch("/users/reassign-supervisor", h.ReassignSupervisor)

		req := httptest.NewRequest(http.MethodPatch, "/users/reassign-supervisor", bytes.NewReader([]byte(`{invalid`)))
		req.Header.Set("Content-Type", "application/json")

		resp, err := app.Test(req)
		assert.NoError(t, err)
		assert.Equal(t, http.StatusBadRequest, resp.StatusCode)
		mockUserSvc.AssertNotCalled(t, "ReassignSupervisor")
	})
}
