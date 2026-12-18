package handler

import (
	"archive/zip"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"github.com/gofiber/fiber/v3"
	"github.com/xuri/excelize/v2"

	"laporanharianapi/internal/repository"
)

func (h *ReportHandler) ExportReportRecapExcelHandler(c fiber.Ctx) error {
	// 1. Ambil requester
	requesterRole, ok := c.Locals("role").(string)
	if !ok {
		return SendError(c, fiber.StatusUnauthorized, "Role tidak ditemukan")
	}
	requesterIDFloat, ok := c.Locals("user_id").(float64)
	if !ok {
		return SendError(c, fiber.StatusUnauthorized, "User tidak terautentikasi")
	}
	requesterID := uint(requesterIDFloat)

	targetUsers, _, statusErr, msgErr := h.resolveExportTargets(c, requesterID, requesterRole)
	if statusErr != 0 {
		return SendError(c, statusErr, msgErr)
	}

	// 2. Parse query parameters (maksimal 365 hari)
	startDate, endDate, dateErr := parseExportDateRange(c)
	if dateErr != "" {
		return SendError(c, fiber.StatusBadRequest, dateErr)
	}

	// 3. Setup excelize
	f := excelize.NewFile()
	defer f.Close()
	sheetName := "Rekap Laporan"
	f.SetSheetName("Sheet1", sheetName)

	headers := []string{"No", "NIP", "Nama Pegawai", "Jabatan", "Total Laporan", "Sudah Direview", "Menunggu Review", "Total Jam Kerja"}
	for i, head := range headers {
		cell, _ := excelize.CoordinatesToCellName(i+1, 1)
		f.SetCellValue(sheetName, cell, head)
	}

	// Style header
	style, _ := f.NewStyle(&excelize.Style{
		Font: &excelize.Font{Bold: true},
	})
	f.SetRowStyle(sheetName, 1, 1, style)

	userIDs := make([]uint, 0, len(targetUsers))
	for _, u := range targetUsers {
		userIDs = append(userIDs, u.ID)
	}
	recapMap, err := h.reportService.GetReportRecapByUsers(userIDs, startDate, endDate)
	if err != nil {
		return SendError(c, fiber.StatusInternalServerError, "Gagal mengambil rekap laporan")
	}

	row := 2
	for index, user := range targetUsers {
		rekap := recapMap[user.ID]

		f.SetCellValue(sheetName, fmt.Sprintf("A%d", row), index+1)
		f.SetCellValue(sheetName, fmt.Sprintf("B%d", row), user.NIP)
		f.SetCellValue(sheetName, fmt.Sprintf("C%d", row), user.Nama)
		if user.Jabatan != nil {
			f.SetCellValue(sheetName, fmt.Sprintf("D%d", row), user.Jabatan.NamaJabatan)
		} else {
			f.SetCellValue(sheetName, fmt.Sprintf("D%d", row), "-")
		}

		f.SetCellValue(sheetName, fmt.Sprintf("E%d", row), rekap.TotalLaporan)
		f.SetCellValue(sheetName, fmt.Sprintf("F%d", row), rekap.TotalSudahDireview)
		f.SetCellValue(sheetName, fmt.Sprintf("G%d", row), rekap.TotalMenunggu)
		f.SetCellValue(sheetName, fmt.Sprintf("H%d", row), rekap.TotalJamKerja)
		row++
	}

	// 4. Send to client as download
	buffer, err := f.WriteToBuffer()
	if err != nil {
		return SendError(c, fiber.StatusInternalServerError, "Gagal generate excel")
	}

	c.Set("Content-Disposition", fmt.Sprintf("attachment; filename=rekap_laporan_%s_to_%s.xlsx", startDate.Format("20060102"), endDate.Format("20060102")))
	return c.Type("xlsx").Send(buffer.Bytes())
}

// ExportReportAttachmentsHandler mendownload semua lampiran laporan dalam bentuk ZIP secara streaming.
func (h *ReportHandler) ExportReportAttachmentsHandler(c fiber.Ctx) error {
	requesterIDFloat, ok := c.Locals("user_id").(float64)
	if !ok {
		return SendError(c, fiber.StatusUnauthorized, "User tidak terautentikasi")
	}
	requesterID := uint(requesterIDFloat)
	requesterRole, ok := c.Locals("role").(string)
	if !ok {
		return SendError(c, fiber.StatusUnauthorized, "Role tidak ditemukan")
	}

	targetUsers, targetUserIDs, statusErr, msgErr := h.resolveExportTargets(c, requesterID, requesterRole)
	if statusErr != 0 {
		return SendError(c, statusErr, msgErr)
	}

	startDate, endDate, dateErr := parseExportDateRange(c)
	if dateErr != "" {
		return SendError(c, fiber.StatusBadRequest, dateErr)
	}

	startDateStr := startDate.Format("2006-01-02")
	endDateStr := endDate.Format("2006-01-02")

	filter := repository.ReportFilter{
		StartDate: startDateStr,
		EndDate:   endDateStr,
		JabatanID: 0,
		Limit:     10000,
		Offset:    0,
	}
	if len(targetUserIDs) > 0 {
		var ids []int
		for _, u := range targetUsers {
			ids = append(ids, int(u.ID))
		}
		filter.UserIDs = ids
	}

	reports, _, err := h.reportService.GetAllReports(filter, requesterRole, requesterID)
	if err != nil {
		return SendError(c, fiber.StatusInternalServerError, "Gagal mengambil data laporan")
	}

	c.Set("Content-Disposition", fmt.Sprintf("attachment; filename=lampiran_laporan_%s_to_%s.zip", startDateStr, endDateStr))
	c.Set("Content-Type", "application/zip")

	// Stream ZIP langsung ke response agar lampiran tidak menumpuk di RAM
	pr, pw := io.Pipe()
	go func() {
		zipWriter := zip.NewWriter(pw)
		addFileToZip := func(fileUrl string, folder string) error {
			if fileUrl == "" {
				return nil
			}
			localPath := filepath.Join(".", fileUrl)
			if _, statErr := os.Stat(localPath); statErr != nil {
				return nil
			}
			f, openErr := os.Open(localPath)
			if openErr != nil {
				return openErr
			}
			defer f.Close()

			filename := filepath.Base(fileUrl)
			zipEntryPath := filepath.Join(folder, filename)
			w, createErr := zipWriter.Create(zipEntryPath)
			if createErr != nil {
				return createErr
			}
			if _, copyErr := io.Copy(w, f); copyErr != nil {
				return copyErr
			}
			return nil
		}

		for _, laporan := range reports {
			dateFolder := laporan.WaktuPelaporan.Format("20060102")
			employeeName := "Unknown"
			if laporan.User != nil {
				employeeName = laporan.User.Nama
			}
			folderName := fmt.Sprintf("%s_%s", dateFolder, employeeName)

			if laporan.FotoURL != nil {
				if err := addFileToZip(*laporan.FotoURL, folderName); err != nil {
					_ = zipWriter.Close()
					_ = pw.CloseWithError(err)
					return
				}
			}
			if laporan.DokumenURL != nil {
				if err := addFileToZip(*laporan.DokumenURL, folderName); err != nil {
					_ = zipWriter.Close()
					_ = pw.CloseWithError(err)
					return
				}
			}
		}

		if err := zipWriter.Close(); err != nil {
			_ = pw.CloseWithError(err)
			return
		}
		_ = pw.Close()
	}()

	return c.SendStream(pr)
}
