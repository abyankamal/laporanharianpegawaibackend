package handler

import (
	"archive/zip"
	"bytes"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gofiber/fiber/v3"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"laporanharianapi/internal/domain"
	"laporanharianapi/internal/repository"
)

func setupExportTestApp(role string, userID float64, h *ReportHandler) *fiber.App {
	app := fiber.New()
	app.Use(func(c fiber.Ctx) error {
		c.Locals("role", role)
		c.Locals("user_id", userID)
		return c.Next()
	})
	app.Get("/export/pdf", h.ExportReportPDFHandler)
	app.Get("/export/zip", h.ExportReportAttachmentsHandler)
	app.Get("/export/excel", h.ExportReportRecapExcelHandler)
	return app
}

func TestExport_SekertarisRBAC_RejectsKasi(t *testing.T) {
	mockReportSvc := new(ReportServiceMock)
	mockUserSvc := new(UserServiceMock)
	h := NewReportHandler(mockReportSvc, mockUserSvc)

	kasiUser := &domain.User{ID: 20, NIP: "2002", Nama: "Kasi", Role: "kasi"}
	mockUserSvc.On("GetUserByID", uint(20)).Return(kasiUser, nil)

	app := setupExportTestApp("sekertaris", 10, h)

	for _, path := range []string{
		"/export/pdf?user_id=20&start_date=2026-03-01&end_date=2026-03-10",
		"/export/zip?user_id=20&start_date=2026-03-01&end_date=2026-03-10",
	} {
		req := httptest.NewRequest(http.MethodGet, path, nil)
		resp, err := app.Test(req)
		require.NoError(t, err)
		assert.Equal(t, fiber.StatusForbidden, resp.StatusCode, path)
	}
}

func TestExport_DateRangeExceeds365Days_Returns400(t *testing.T) {
	mockReportSvc := new(ReportServiceMock)
	mockUserSvc := new(UserServiceMock)
	h := NewReportHandler(mockReportSvc, mockUserSvc)

	stafUser := &domain.User{ID: 5, NIP: "1005", Nama: "Staf", Role: "staf"}
	mockUserSvc.On("GetUserByID", uint(5)).Return(stafUser, nil)

	app := setupExportTestApp("staf", 5, h)

	for _, path := range []string{
		"/export/pdf?start_date=2025-01-01&end_date=2026-01-10",
		"/export/zip?start_date=2025-01-01&end_date=2026-01-10",
	} {
		req := httptest.NewRequest(http.MethodGet, path, nil)
		resp, err := app.Test(req)
		require.NoError(t, err)
		assert.Equal(t, fiber.StatusBadRequest, resp.StatusCode, path)
	}
}

func TestExportPDF_Over31DaysWithoutUserFilter_Returns400(t *testing.T) {
	mockReportSvc := new(ReportServiceMock)
	mockUserSvc := new(UserServiceMock)
	h := NewReportHandler(mockReportSvc, mockUserSvc)

	mockUserSvc.On("GetAllUsers").Return([]domain.User{
		{ID: 1, NIP: "1001", Nama: "Pegawai", Role: "staf"},
	}, nil)

	app := setupExportTestApp("lurah", 1, h)
	req := httptest.NewRequest(http.MethodGet, "/export/pdf?start_date=2026-01-01&end_date=2026-03-01", nil)
	resp, err := app.Test(req)
	require.NoError(t, err)
	assert.Equal(t, fiber.StatusBadRequest, resp.StatusCode)
}

func TestExportPDF_Exceeds500Reports_Returns400(t *testing.T) {
	mockReportSvc := new(ReportServiceMock)
	mockUserSvc := new(UserServiceMock)
	h := NewReportHandler(mockReportSvc, mockUserSvc)

	stafUser := &domain.User{ID: 5, NIP: "1005", Nama: "Staf", Role: "staf"}
	mockUserSvc.On("GetUserByID", uint(5)).Return(stafUser, nil)

	reports := make([]domain.Laporan, 501)
	uid := uint(5)
	for i := range reports {
		reports[i] = domain.Laporan{ID: uint(i + 1), UserID: &uid, WaktuPelaporan: time.Now()}
	}
	mockReportSvc.On("GetAllReports", mock.Anything, "staf", uint(5)).Return(reports, int64(501), nil)

	app := setupExportTestApp("staf", 5, h)
	req := httptest.NewRequest(http.MethodGet, "/export/pdf?start_date=2026-03-01&end_date=2026-03-15", nil)
	resp, err := app.Test(req)
	require.NoError(t, err)
	assert.Equal(t, fiber.StatusBadRequest, resp.StatusCode)
}

func TestExportZIP_StreamsValidArchive(t *testing.T) {
	mockReportSvc := new(ReportServiceMock)
	mockUserSvc := new(UserServiceMock)
	h := NewReportHandler(mockReportSvc, mockUserSvc)

	stafUser := &domain.User{ID: 5, NIP: "1005", Nama: "Staf", Role: "staf"}
	mockUserSvc.On("GetUserByID", uint(5)).Return(stafUser, nil)
	mockReportSvc.On("GetAllReports", mock.MatchedBy(func(f repository.ReportFilter) bool {
		return f.StartDate == "2026-03-01" && f.EndDate == "2026-03-31"
	}), "staf", uint(5)).Return([]domain.Laporan{}, int64(0), nil)

	app := setupExportTestApp("staf", 5, h)
	req := httptest.NewRequest(http.MethodGet, "/export/zip?start_date=2026-03-01&end_date=2026-03-31", nil)
	resp, err := app.Test(req)
	require.NoError(t, err)
	assert.Equal(t, fiber.StatusOK, resp.StatusCode)
	assert.Equal(t, "application/zip", resp.Header.Get("Content-Type"))

	body, err := io.ReadAll(resp.Body)
	require.NoError(t, err)
	_, err = zip.NewReader(bytes.NewReader(body), int64(len(body)))
	assert.NoError(t, err)
}
