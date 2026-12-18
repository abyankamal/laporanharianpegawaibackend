package service

import (
	"bytes"
	"errors"
	"mime/multipart"
	"os"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"

	"laporanharianapi/internal/domain"
	"laporanharianapi/internal/repository"
	"laporanharianapi/internal/repository/mocks"
)

func createMockFileHeader(filename, content string) *multipart.FileHeader {
	body := new(bytes.Buffer)
	writer := multipart.NewWriter(body)
	part, _ := writer.CreateFormFile("foto", filename)
	part.Write([]byte(content))
	writer.Close()

	reader := multipart.NewReader(body, writer.Boundary())
	form, _ := reader.ReadForm(1024 * 1024)
	if form != nil && len(form.File["foto"]) > 0 {
		return form.File["foto"][0]
	}
	return &multipart.FileHeader{Filename: filename}
}

// ============================================================
// Test CreateReport (ReportService)
// ============================================================

func TestCreateReport_Success_DocumentMode(t *testing.T) {
	t.Run("Sukses membuat laporan mode dokumen (tanpa lokasi, tanpa file)", func(t *testing.T) {
		// Setup
		mockReportRepo := new(mocks.ReportRepositoryMock)
		mockHolidayRepo := new(mocks.HolidayRepositoryMock)
		mockWorkHourRepo := new(mocks.WorkHourRepositoryMock)

		// Mock: Bukan hari libur
		mockHolidayRepo.On("CheckIsHoliday", mock.AnythingOfType("time.Time")).Return(false, nil)
		// Mock: Pengaturan jam kerja default
		mockWorkHourRepo.On("Get").Return(&domain.WorkHour{JamPulang: "16:00", JamPulangJumat: "15:00"}, nil)
		// Mock: Simpan laporan berhasil
		mockReportRepo.On("Create", mock.Anything).Return(nil)

		reportSvc := NewReportService(mockReportRepo, mockHolidayRepo, mockWorkHourRepo, nil, nil, nil)

		// Execute: input tanpa lokasi (mode dokumen dari meja kantor)
		input := ReportInput{
			UserID:         1,
			TipeLaporan:    true, // pokok
			JudulKegiatan:  "Menyusun Laporan Bulanan",
			DeskripsiHasil: "Laporan bulanan telah diselesaikan",
			WaktuPelaporan: time.Now(),
			LokasiLat:      "", // kosong (opsional)
			LokasiLong:     "", // kosong (opsional)
			AlamatLokasi:   "", // kosong (opsional)
			FileFoto:       createMockFileHeader("dummy.jpg", "image bytes"),
			FileDokumen:    nil,
		}

		laporan, err := reportSvc.CreateReport(input)

		// Assert
		assert.NoError(t, err)
		assert.NotNil(t, laporan)
		assert.Nil(t, laporan.LokasiLat, "LokasiLat harus nil karena kosong")
		assert.Nil(t, laporan.LokasiLong, "LokasiLong harus nil karena kosong")
		assert.Nil(t, laporan.AlamatLokasi, "AlamatLokasi harus nil karena kosong")
		mockReportRepo.AssertExpectations(t)
	})
}

func TestCreateReport_Success_WithLocation(t *testing.T) {
	t.Run("Sukses membuat laporan dengan data lokasi", func(t *testing.T) {
		// Setup
		mockReportRepo := new(mocks.ReportRepositoryMock)
		mockHolidayRepo := new(mocks.HolidayRepositoryMock)
		mockWorkHourRepo := new(mocks.WorkHourRepositoryMock)

		mockHolidayRepo.On("CheckIsHoliday", mock.AnythingOfType("time.Time")).Return(false, nil)
		mockWorkHourRepo.On("Get").Return(&domain.WorkHour{JamPulang: "16:00"}, nil)
		mockReportRepo.On("Create", mock.Anything).Return(nil)

		reportSvc := NewReportService(mockReportRepo, mockHolidayRepo, mockWorkHourRepo, nil, nil, nil)

		// Execute: input dengan lokasi lengkap
		input := ReportInput{
			UserID:         1,
			TipeLaporan:    false, // tambahan
			JudulKegiatan:  "Survei Lapangan",
			DeskripsiHasil: "Survei lokasi telah dilakukan",
			WaktuPelaporan: time.Now(),
			LokasiLat:      "-6.2088",
			LokasiLong:     "106.8456",
			AlamatLokasi:   "Kantor Kelurahan",
			FileFoto:       createMockFileHeader("dummy.jpg", "image bytes"),
			FileDokumen:    nil,
		}

		laporan, err := reportSvc.CreateReport(input)

		// Assert
		assert.NoError(t, err)
		assert.NotNil(t, laporan)
		assert.NotNil(t, laporan.LokasiLat, "LokasiLat harus terisi")
		assert.Equal(t, "-6.2088", *laporan.LokasiLat)
		mockReportRepo.AssertExpectations(t)
	})
}

func TestCreateReport_Holiday_Overtime(t *testing.T) {
	t.Run("Sukses: Laporan pada hari libur otomatis ditandai lembur", func(t *testing.T) {
		// Setup
		mockReportRepo := new(mocks.ReportRepositoryMock)
		mockHolidayRepo := new(mocks.HolidayRepositoryMock)
		mockWorkHourRepo := new(mocks.WorkHourRepositoryMock)

		// Mock: Hari ini adalah hari libur
		mockHolidayRepo.On("CheckIsHoliday", mock.AnythingOfType("time.Time")).Return(true, nil)
		mockWorkHourRepo.On("Get").Return(&domain.WorkHour{JamPulang: "16:00"}, nil)
		mockReportRepo.On("Create", mock.Anything).Return(nil)

		reportSvc := NewReportService(mockReportRepo, mockHolidayRepo, mockWorkHourRepo, nil, nil, nil)

		input := ReportInput{
			UserID:         1,
			TipeLaporan:    true,
			JudulKegiatan:  "Laporan hari libur",
			DeskripsiHasil: "Laporan hari libur",
			WaktuPelaporan: time.Now(),
			FileFoto:       createMockFileHeader("dummy.jpg", "image bytes"),
		}

		laporan, err := reportSvc.CreateReport(input)

		// Assert
		assert.NoError(t, err)
		assert.NotNil(t, laporan)
		assert.True(t, laporan.IsOvertime)
		mockReportRepo.AssertExpectations(t)
	})
}

func TestCreateReport_Fail_MissingJudulForTambahan(t *testing.T) {
	t.Run("Gagal membuat laporan tambahan tanpa judul kegiatan", func(t *testing.T) {
		// Setup
		mockReportRepo := new(mocks.ReportRepositoryMock)
		mockHolidayRepo := new(mocks.HolidayRepositoryMock)
		mockWorkHourRepo := new(mocks.WorkHourRepositoryMock)

		mockHolidayRepo.On("CheckIsHoliday", mock.AnythingOfType("time.Time")).Return(false, nil)

		reportSvc := NewReportService(mockReportRepo, mockHolidayRepo, mockWorkHourRepo, nil, nil, nil)

		// Execute: tipe laporan = tambahan (false) tapi judul kegiatan kosong
		input := ReportInput{
			UserID:         1,
			TipeLaporan:    false, // tambahan
			JudulKegiatan:  "",    // kosong — harus gagal
			DeskripsiHasil: "Deskripsi tanpa judul",
			WaktuPelaporan: time.Now(),
		}

		laporan, err := reportSvc.CreateReport(input)

		// Assert
		assert.Error(t, err)
		assert.Nil(t, laporan)
		assert.Equal(t, "judul kegiatan wajib diisi untuk laporan tambahan", err.Error())
		mockReportRepo.AssertNotCalled(t, "Create")
	})
}

func TestCreateReport_Fail_CheckHolidayError(t *testing.T) {
	t.Run("Gagal ketika pengecekan hari libur error", func(t *testing.T) {
		// Setup
		mockReportRepo := new(mocks.ReportRepositoryMock)
		mockHolidayRepo := new(mocks.HolidayRepositoryMock)
		mockWorkHourRepo := new(mocks.WorkHourRepositoryMock)

		// Mock: CheckIsHoliday mengembalikan error
		mockHolidayRepo.On("CheckIsHoliday", mock.AnythingOfType("time.Time")).Return(false, errors.New("db error"))

		reportSvc := NewReportService(mockReportRepo, mockHolidayRepo, mockWorkHourRepo, nil, nil, nil)

		input := ReportInput{
			UserID:         1,
			TipeLaporan:    true,
			DeskripsiHasil: "Laporan test",
			WaktuPelaporan: time.Now(),
		}

		laporan, err := reportSvc.CreateReport(input)

		// Assert
		assert.Error(t, err)
		assert.Nil(t, laporan)
		assert.Equal(t, "gagal mengecek status hari libur", err.Error())
	})
}

func TestCreateReport_FridayOvertime(t *testing.T) {
	t.Run("Verifikasi lembur hari Jumat menggunakan jam_pulang_jumat", func(t *testing.T) {
		mockReportRepo := new(mocks.ReportRepositoryMock)
		mockHolidayRepo := new(mocks.HolidayRepositoryMock)
		mockWorkHourRepo := new(mocks.WorkHourRepositoryMock)

		mockHolidayRepo.On("CheckIsHoliday", mock.AnythingOfType("time.Time")).Return(false, nil)
		// Mock: Jumat pulang jam 15:00, Senin-Kamis jam 16:00
		mockWorkHourRepo.On("Get").Return(&domain.WorkHour{JamPulang: "16:00", JamPulangJumat: "15:00"}, nil)
		mockReportRepo.On("Create", mock.Anything).Return(nil)

		reportSvc := NewReportService(mockReportRepo, mockHolidayRepo, mockWorkHourRepo, nil, nil, nil)

		// Create a Friday date: 2024-03-08 (Friday)
		friday := time.Date(2024, 3, 8, 15, 30, 0, 0, time.Local)

		input := ReportInput{
			UserID:         1,
			UserRole:       "lurah",
			TipeLaporan:    true,
			JudulKegiatan:  "Tugas Jumat",
			DeskripsiHasil: "Selesai jam 15:30",
			WaktuPelaporan: friday,
			FileFoto:       createMockFileHeader("dummy.jpg", "image bytes"),
		}

		laporan, err := reportSvc.CreateReport(input)

		assert.NoError(t, err)
		assert.True(t, laporan.IsOvertime, "Harusnya lembur karena 15:30 > 15:00 (Jumat)")
		mockReportRepo.AssertExpectations(t)
	})
}

func TestCreateReport_Fail_Backdating_NonLurah(t *testing.T) {
	t.Run("Gagal: non-lurah backdating lebih dari 30 menit", func(t *testing.T) {
		mockReportRepo := new(mocks.ReportRepositoryMock)
		mockHolidayRepo := new(mocks.HolidayRepositoryMock)
		mockWorkHourRepo := new(mocks.WorkHourRepositoryMock)

		reportSvc := NewReportService(mockReportRepo, mockHolidayRepo, mockWorkHourRepo, nil, nil, nil)

		// Waktu 1 jam yg lalu
		pastTime := time.Now().Add(-1 * time.Hour)

		input := ReportInput{
			UserID:         1,
			UserRole:       "staf",
			TipeLaporan:    true,
			JudulKegiatan:  "Tugas Lama",
			DeskripsiHasil: "Selesai 1 jam lalu",
			WaktuPelaporan: pastTime,
		}

		laporan, err := reportSvc.CreateReport(input)

		assert.Error(t, err)
		assert.Nil(t, laporan)
		assert.Equal(t, "pelaporan non-real-time (backdating) hanya diperbolehkan untuk role Lurah", err.Error())
		mockReportRepo.AssertNotCalled(t, "Create")
	})
}

func TestCreateReport_Success_Backdating_Lurah(t *testing.T) {
	t.Run("Sukses: lurah backdating lebih dari 30 menit", func(t *testing.T) {
		mockReportRepo := new(mocks.ReportRepositoryMock)
		mockHolidayRepo := new(mocks.HolidayRepositoryMock)
		mockWorkHourRepo := new(mocks.WorkHourRepositoryMock)

		mockHolidayRepo.On("CheckIsHoliday", mock.Anything).Return(false, nil)
		mockWorkHourRepo.On("Get").Return(&domain.WorkHour{JamPulang: "16:00"}, nil)
		mockReportRepo.On("Create", mock.Anything).Return(nil)

		reportSvc := NewReportService(mockReportRepo, mockHolidayRepo, mockWorkHourRepo, nil, nil, nil)

		// Waktu 2 hari yg lalu
		pastTime := time.Now().Add(-48 * time.Hour)

		input := ReportInput{
			UserID:         1,
			UserRole:       "lurah",
			TipeLaporan:    true,
			JudulKegiatan:  "Tugas 2 hari yg lalu",
			DeskripsiHasil: "Selesai 2 hari lalu",
			WaktuPelaporan: pastTime,
			FileFoto:       createMockFileHeader("dummy.jpg", "image bytes"),
		}

		laporan, err := reportSvc.CreateReport(input)

		assert.NoError(t, err)
		assert.NotNil(t, laporan)
		mockReportRepo.AssertExpectations(t)
	})
}

func TestCreateReport_Success_Backdating_OfflineSync(t *testing.T) {
	t.Run("Sukses: non-lurah backdating lebih dari 30 menit karena sinkronisasi offline", func(t *testing.T) {
		mockReportRepo := new(mocks.ReportRepositoryMock)
		mockHolidayRepo := new(mocks.HolidayRepositoryMock)
		mockWorkHourRepo := new(mocks.WorkHourRepositoryMock)

		mockHolidayRepo.On("CheckIsHoliday", mock.Anything).Return(false, nil)
		mockWorkHourRepo.On("Get").Return(&domain.WorkHour{JamPulang: "16:00"}, nil)
		mockReportRepo.On("FindDuplicateOfflineReport", uint(1), mock.Anything, "Selesai 2 hari lalu offline").Return(nil, nil)
		mockReportRepo.On("Create", mock.Anything).Return(nil)

		reportSvc := NewReportService(mockReportRepo, mockHolidayRepo, mockWorkHourRepo, nil, nil, nil)

		// Waktu 2 hari yg lalu
		pastTime := time.Now().Add(-48 * time.Hour)

		input := ReportInput{
			UserID:         1,
			UserRole:       "staf",
			TipeLaporan:    true,
			JudulKegiatan:  "Tugas offline",
			DeskripsiHasil: "Selesai 2 hari lalu offline",
			WaktuPelaporan: pastTime,
			FileFoto:       createMockFileHeader("dummy.jpg", "image bytes"),
			IsOfflineSync:  true,
		}

		laporan, err := reportSvc.CreateReport(input)

		assert.NoError(t, err)
		assert.NotNil(t, laporan)
		mockReportRepo.AssertExpectations(t)
	})

	t.Run("Sukses: Idempotent return existing report jika offline sync dikirim ganda", func(t *testing.T) {
		mockReportRepo := new(mocks.ReportRepositoryMock)
		mockHolidayRepo := new(mocks.HolidayRepositoryMock)
		mockWorkHourRepo := new(mocks.WorkHourRepositoryMock)

		pastTime := time.Now().Add(-24 * time.Hour)
		existingReport := domain.Laporan{
			ID:             99,
			JudulKegiatan:  "Tugas offline duplicate",
			DeskripsiHasil: "Selesai kemarin offline",
			WaktuPelaporan: pastTime,
		}

		mockReportRepo.On("FindDuplicateOfflineReport", uint(1), pastTime, "Selesai kemarin offline").Return(&existingReport, nil)

		reportSvc := NewReportService(mockReportRepo, mockHolidayRepo, mockWorkHourRepo, nil, nil, nil)

		input := ReportInput{
			UserID:         1,
			UserRole:       "staf",
			TipeLaporan:    true,
			JudulKegiatan:  "Tugas offline duplicate",
			DeskripsiHasil: "Selesai kemarin offline",
			WaktuPelaporan: pastTime,
			FileFoto:       createMockFileHeader("dummy.jpg", "image bytes"),
			IsOfflineSync:  true,
		}

		laporan, err := reportSvc.CreateReport(input)

		assert.NoError(t, err)
		assert.NotNil(t, laporan)
		assert.Equal(t, uint(99), laporan.ID)
		mockReportRepo.AssertExpectations(t)
	})
}

// ============================================================
// Test EvaluateReport (ReportService)
// ============================================================

func TestEvaluateReport_Success_Lurah(t *testing.T) {
	t.Run("Sukses: Lurah bebas menyetujui laporan siapa saja", func(t *testing.T) {
		mockReportRepo := new(mocks.ReportRepositoryMock)
		mockHolidayRepo := new(mocks.HolidayRepositoryMock)
		mockWorkHourRepo := new(mocks.WorkHourRepositoryMock)
		reportSvc := NewReportService(mockReportRepo, mockHolidayRepo, mockWorkHourRepo, nil, nil, nil)

		laporan := &domain.Laporan{
			ID:     1,
			UserID: func(i uint) *uint { return &i }(3),
			User: &domain.User{
				ID:   3,
				Role: "staf",
			},
		}

		mockReportRepo.On("GetByID", uint(1)).Return(laporan, nil)
		mockReportRepo.On("Update", mock.Anything).Return(nil)

		req := EvaluateReportRequest{
			ReportID: 1,
			Status:   "disetujui",
			Komentar: "Bagus",
		}
		err := reportSvc.EvaluateReport(1, "lurah", req)

		assert.NoError(t, err)
		assert.Equal(t, "disetujui", laporan.Status)
		assert.Equal(t, "Bagus", *laporan.KomentarAtasan)
		mockReportRepo.AssertCalled(t, "Update", mock.Anything)
	})
}

func TestEvaluateReport_Success_SekertarisToStaf(t *testing.T) {
	t.Run("Sukses: Sekertaris menilai laporan Staf", func(t *testing.T) {
		mockReportRepo := new(mocks.ReportRepositoryMock)
		mockHolidayRepo := new(mocks.HolidayRepositoryMock)
		mockWorkHourRepo := new(mocks.WorkHourRepositoryMock)
		reportSvc := NewReportService(mockReportRepo, mockHolidayRepo, mockWorkHourRepo, nil, nil, nil)

		laporan := &domain.Laporan{
			ID:     2,
			UserID: func(i uint) *uint { return &i }(4),
			User: &domain.User{
				ID:   4,
				Role: "staf",
			},
		}

		mockReportRepo.On("GetByID", uint(2)).Return(laporan, nil)
		mockReportRepo.On("Update", mock.Anything).Return(nil)

		req := EvaluateReportRequest{
			ReportID: 2,
			Status:   "disetujui",
			Komentar: "Perbaiki format",
		}
		err := reportSvc.EvaluateReport(2, "sekertaris", req)

		assert.NoError(t, err)
		assert.Equal(t, "disetujui", laporan.Status)
		assert.Equal(t, "Perbaiki format", *laporan.KomentarAtasan)
	})
}

func TestEvaluateReport_Fail_SekertarisToKasiWithoutSupervisorID(t *testing.T) {
	t.Run("Gagal: Sekertaris menilai Kasi yang bukan bawahannya", func(t *testing.T) {
		mockReportRepo := new(mocks.ReportRepositoryMock)
		mockHolidayRepo := new(mocks.HolidayRepositoryMock)
		mockWorkHourRepo := new(mocks.WorkHourRepositoryMock)
		reportSvc := NewReportService(mockReportRepo, mockHolidayRepo, mockWorkHourRepo, nil, nil, nil)

		laporan := &domain.Laporan{
			ID:     3,
			UserID: func(i uint) *uint { return &i }(5),
			User: &domain.User{
				ID:           5,
				Role:         "kasi",
				SupervisorID: func(i uint) *uint { return &i }(99), // bukan 2 (AssessorID)
			},
		}

		mockReportRepo.On("GetByID", uint(3)).Return(laporan, nil)

		req := EvaluateReportRequest{
			ReportID: 3,
			Status:   "disetujui",
			Komentar: "Mantap",
		}
		err := reportSvc.EvaluateReport(2, "sekertaris", req)

		assert.Error(t, err)
		assert.Equal(t, "Sekertaris hanya memiliki hak untuk mengevaluasi laporan Staf", err.Error())
		mockReportRepo.AssertNotCalled(t, "Update")
	})
}

func TestEvaluateReport_Fail_Kasi(t *testing.T) {
	t.Run("Gagal: Kasi/Staf mencoba melakukan evaluasi", func(t *testing.T) {
		mockReportRepo := new(mocks.ReportRepositoryMock)
		mockHolidayRepo := new(mocks.HolidayRepositoryMock)
		mockWorkHourRepo := new(mocks.WorkHourRepositoryMock)
		reportSvc := NewReportService(mockReportRepo, mockHolidayRepo, mockWorkHourRepo, nil, nil, nil)

		laporan := &domain.Laporan{
			ID:     4,
			UserID: func(i uint) *uint { return &i }(6),
			User: &domain.User{
				ID:   6,
				Role: "staf",
			},
		}

		mockReportRepo.On("GetByID", uint(4)).Return(laporan, nil)

		req := EvaluateReportRequest{
			ReportID: 4,
			Status:   "disetujui",
			Komentar: "Tes",
		}
		err := reportSvc.EvaluateReport(5, "kasi", req)

		assert.Error(t, err)
		assert.Equal(t, "akses ditolak", err.Error())
	})
}

// ============================================================
// Test UpdateReport (ReportService)
// ============================================================

func TestUpdateReport(t *testing.T) {
	t.Run("Sukses: User update laporan sendiri", func(t *testing.T) {
		mockReportRepo := new(mocks.ReportRepositoryMock)
		svc := NewReportService(mockReportRepo, nil, nil, nil, nil, nil)

		userID := uint(1)
		laporan := &domain.Laporan{ID: 1, UserID: &userID, JudulKegiatan: "Lama", DeskripsiHasil: "Lama"}

		mockReportRepo.On("GetByID", uint(1)).Return(laporan, nil)
		mockReportRepo.On("Update", mock.Anything).Return(nil)

		err := svc.UpdateReport(1, "Baru", "Baru", nil, userID, "staf")

		assert.NoError(t, err)
		assert.Equal(t, "Baru", laporan.JudulKegiatan)
		mockReportRepo.AssertExpectations(t)
	})

	t.Run("Gagal: User update laporan orang lain", func(t *testing.T) {
		mockReportRepo := new(mocks.ReportRepositoryMock)
		svc := NewReportService(mockReportRepo, nil, nil, nil, nil, nil)

		ownerID := uint(1)
		otherID := uint(2)
		laporan := &domain.Laporan{ID: 1, UserID: &ownerID}

		mockReportRepo.On("GetByID", uint(1)).Return(laporan, nil)

		err := svc.UpdateReport(1, "Baru", "Baru", nil, otherID, "staf")

		assert.Error(t, err)
		assert.Contains(t, err.Error(), "akses ditolak")
		mockReportRepo.AssertNotCalled(t, "Update", mock.Anything)
	})

	t.Run("Sukses: Admin update laporan siapapun", func(t *testing.T) {
		mockReportRepo := new(mocks.ReportRepositoryMock)
		svc := NewReportService(mockReportRepo, nil, nil, nil, nil, nil)

		ownerID := uint(1)
		adminID := uint(10)
		laporan := &domain.Laporan{ID: 1, UserID: &ownerID}

		mockReportRepo.On("GetByID", uint(1)).Return(laporan, nil)
		mockReportRepo.On("Update", mock.Anything).Return(nil)

		err := svc.UpdateReport(1, "Edit Admin", "", nil, adminID, "admin")

		assert.NoError(t, err)
		assert.Equal(t, "Edit Admin", laporan.JudulKegiatan)
	})
}

// ============================================================
// Test DeleteReport (ReportService)
// ============================================================

func TestDeleteReport(t *testing.T) {
	t.Run("Sukses: Lurah hapus laporan", func(t *testing.T) {
		mockReportRepo := new(mocks.ReportRepositoryMock)
		svc := NewReportService(mockReportRepo, nil, nil, nil, nil, nil)

		laporan := &domain.Laporan{ID: 1}
		mockReportRepo.On("GetByID", uint(1)).Return(laporan, nil)
		mockReportRepo.On("Delete", uint(1)).Return(nil)

		err := svc.DeleteReport(1, 10, "lurah")

		assert.NoError(t, err)
		mockReportRepo.AssertExpectations(t)
	})

	t.Run("Sukses: Lurah hapus laporan dan membersihkan file fisik di disk", func(t *testing.T) {
		mockReportRepo := new(mocks.ReportRepositoryMock)
		svc := NewReportService(mockReportRepo, nil, nil, nil, nil, nil)

		// Buat file sementara
		tmpFoto := "uploads/reports/test_foto_del.jpg"
		os.MkdirAll("uploads/reports", 0755)
		os.WriteFile(tmpFoto, []byte("foto-data"), 0644)
		defer os.Remove(tmpFoto)

		laporan := &domain.Laporan{ID: 2, FotoURL: &tmpFoto}
		mockReportRepo.On("GetByID", uint(2)).Return(laporan, nil)
		mockReportRepo.On("Delete", uint(2)).Return(nil)

		err := svc.DeleteReport(2, 10, "lurah")

		assert.NoError(t, err)
		// Pastikan file sudah terhapus
		_, statErr := os.Stat(tmpFoto)
		assert.True(t, os.IsNotExist(statErr))
		mockReportRepo.AssertExpectations(t)
	})

	t.Run("Gagal: Non-Lurah (Sekertaris) hapus laporan", func(t *testing.T) {
		mockReportRepo := new(mocks.ReportRepositoryMock)
		svc := NewReportService(mockReportRepo, nil, nil, nil, nil, nil)

		laporan := &domain.Laporan{ID: 1}
		mockReportRepo.On("GetByID", uint(1)).Return(laporan, nil)

		err := svc.DeleteReport(1, 10, "sekertaris")

		assert.Error(t, err)
		assert.Contains(t, err.Error(), "hanya role Lurah")
		mockReportRepo.AssertNotCalled(t, "Delete", mock.Anything)
	})
}

// ============================================================
// Test GetReportDetail (ReportService)
// ============================================================

func TestGetReportDetail(t *testing.T) {
	t.Run("Sukses: GetReportDetail milik sendiri", func(t *testing.T) {
		mockReportRepo := new(mocks.ReportRepositoryMock)
		svc := NewReportService(mockReportRepo, nil, nil, nil, nil, nil)

		userID := uint(1)
		lat := "-6.2088"
		long := "106.8456"
		alamat := "Kantor Kelurahan"
		laporan := &domain.Laporan{
			ID:           1,
			UserID:       &userID,
			LokasiLat:    &lat,
			LokasiLong:   &long,
			AlamatLokasi: &alamat,
			User: &domain.User{
				ID:   1,
				Role: "staf",
			},
		}

		mockReportRepo.On("GetByID", uint(1)).Return(laporan, nil)

		res, err := svc.GetReportDetail(1, "staf", userID)

		assert.NoError(t, err)
		assert.NotNil(t, res)
		assert.Equal(t, "-6.2088", *res.LokasiLat)
		assert.Equal(t, "106.8456", *res.LokasiLong)
		assert.Equal(t, "Kantor Kelurahan", *res.AlamatLokasi)
		mockReportRepo.AssertExpectations(t)
	})
}

// ============================================================
// Test CreateReport with Supervisor Notification
// ============================================================

func TestCreateReport_SendsNotificationToSupervisor(t *testing.T) {
	t.Run("Sukses mengirim notifikasi ke supervisor saat bawahan submit laporan", func(t *testing.T) {
		mockReportRepo := new(mocks.ReportRepositoryMock)
		mockHolidayRepo := new(mocks.HolidayRepositoryMock)
		mockWorkHourRepo := new(mocks.WorkHourRepositoryMock)
		mockUserRepo := new(mocks.UserRepositoryMock)
		mockNotifRepo := new(mocks.NotificationRepositoryMock)

		mockHolidayRepo.On("CheckIsHoliday", mock.AnythingOfType("time.Time")).Return(false, nil)
		mockWorkHourRepo.On("Get").Return(&domain.WorkHour{JamPulang: "16:00"}, nil)
		mockReportRepo.On("Create", mock.Anything).Return(nil)

		supervisorID := uint(2)
		fcmToken := "supervisor-token-123"
		userStaff := &domain.User{ID: 1, Nama: "Budi Santoso", Role: "staf", SupervisorID: &supervisorID}
		userSupervisor := &domain.User{ID: 2, Nama: "Pak Kasi", Role: "kasi", FCMToken: &fcmToken}

		mockUserRepo.On("FindByID", uint(1)).Return(userStaff, nil)
		mockUserRepo.On("FindByID", uint(2)).Return(userSupervisor, nil)
		mockNotifRepo.On("Create", mock.Anything).Return(nil)

		reportSvc := NewReportService(mockReportRepo, mockHolidayRepo, mockWorkHourRepo, nil, mockUserRepo, mockNotifRepo)

		input := ReportInput{
			UserID:         1,
			UserRole:       "staf",
			TipeLaporan:    true,
			JudulKegiatan:  "Penanganan Berkas",
			DeskripsiHasil: "Berkas telah selesai diproses",
			WaktuPelaporan: time.Now(),
			FileFoto:       createMockFileHeader("dummy.jpg", "image bytes"),
		}

		laporan, err := reportSvc.CreateReport(input)

		assert.NoError(t, err)
		assert.NotNil(t, laporan)
		mockNotifRepo.AssertCalled(t, "Create", mock.MatchedBy(func(n *domain.Notification) bool {
			return n.UserID == 2 && n.Kategori == "Laporan" && n.Judul == "Laporan Harian Baru"
		}))
	})
}

// ============================================================
// Test GetAllReports Lurah Supervisor Prefetch
// ============================================================

func TestGetAllReports_SupervisorPrefetch(t *testing.T) {
	t.Run("Fetches supervisor at most once when multiple reports belong to Lurah", func(t *testing.T) {
		mockReportRepo := new(mocks.ReportRepositoryMock)
		mockSupervisorRepo := new(mocks.SupervisorRepositoryMock)

		svc := NewReportService(mockReportRepo, nil, nil, mockSupervisorRepo, nil, nil)

		lurahUser := domain.User{
			ID:   10,
			Nama: "Pak Lurah",
			Role: "lurah",
		}
		reports := []domain.Laporan{
			{ID: 1, User: &lurahUser},
			{ID: 2, User: &lurahUser},
			{ID: 3, User: &lurahUser},
		}

		mockReportRepo.On("GetAll", mock.Anything).Return(reports, int64(3), nil).Once()
		// GetSupervisor should only be called ONCE despite having 3 reports from Lurah
		mockSupervisorRepo.On("GetSupervisor").Return(&domain.LurahSupervisor{
			Nama: "Camat Hebat",
			NIP:  "198001012005011001",
		}, nil).Once()

		res, total, err := svc.GetAllReports(repository.ReportFilter{}, "admin", 1)

		assert.NoError(t, err)
		assert.Equal(t, int64(3), total)
		assert.Len(t, res, 3)
		for _, r := range res {
			assert.NotNil(t, r.User.Supervisor)
			assert.Equal(t, "Camat Hebat", r.User.Supervisor.Nama)
			assert.Equal(t, "198001012005011001", r.User.Supervisor.NIP)
		}

		mockReportRepo.AssertExpectations(t)
		mockSupervisorRepo.AssertExpectations(t)
	})

	t.Run("Does not fetch supervisor when reports do not belong to Lurah", func(t *testing.T) {
		mockReportRepo := new(mocks.ReportRepositoryMock)
		mockSupervisorRepo := new(mocks.SupervisorRepositoryMock)

		svc := NewReportService(mockReportRepo, nil, nil, mockSupervisorRepo, nil, nil)

		staffUser := domain.User{
			ID:   11,
			Nama: "Budi Staf",
			Role: "staf",
		}
		reports := []domain.Laporan{
			{ID: 1, User: &staffUser},
			{ID: 2, User: &staffUser},
		}

		mockReportRepo.On("GetAll", mock.Anything).Return(reports, int64(2), nil).Once()
		// GetSupervisor should NOT be called at all

		res, total, err := svc.GetAllReports(repository.ReportFilter{}, "admin", 1)

		assert.NoError(t, err)
		assert.Equal(t, int64(2), total)
		assert.Len(t, res, 2)

		mockReportRepo.AssertExpectations(t)
		mockSupervisorRepo.AssertExpectations(t)
	})
}


