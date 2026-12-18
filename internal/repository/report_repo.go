package repository

import (
	"time"

	"gorm.io/gorm"

	"laporanharianapi/internal/domain"
)

// ReportFilter adalah struct parameter input untuk filtering laporan.
type ReportFilter struct {
	StartDate string // Format YYYY-MM-DD
	EndDate   string // Format YYYY-MM-DD
	UserID    int
	UserIDs   []int  // Filter untuk multiple user IDs (multi-select)
	JabatanID int
	UserRole  string // Filter laporan berdasarkan role user (untuk RBAC)
	OwnID     int    // Filter tambahan untuk melihat laporan milik sendiri (untuk Sekertaris)
	Limit     int
	Offset    int
	SortOrder string // "asc" atau "desc" (default: "desc")
}

// ReportRecapResponse adalah struct rekapitulasi agregat laporan.
type ReportRecapResponse struct {
	TotalLaporan       int `json:"total_laporan" gorm:"column:total_laporan"`
	TotalSudahDireview int `json:"total_sudah_direview" gorm:"column:total_sudah_direview"`
	TotalDisetujui     int `json:"total_disetujui" gorm:"-"` // Alias untuk compatibility frontend lama
	TotalMenunggu      int `json:"total_menunggu" gorm:"column:total_menunggu"`
	TotalDitolak       int `json:"total_ditolak" gorm:"column:total_ditolak"`
	TotalJamKerja      int `json:"total_jam_kerja" gorm:"column:total_jam_kerja"`
}

// ReportRepository adalah interface untuk operasi database Laporan.
type ReportRepository interface {
	Create(laporan *domain.Laporan) error
	CreateFileLaporan(file *domain.FileLaporan) error
	GetFileByReportID(reportID uint) (*domain.FileLaporan, error)
	GetAll(filter ReportFilter) ([]domain.Laporan, int64, error)
	FindDuplicateOfflineReport(userID uint, waktu time.Time, deskripsi string) (*domain.Laporan, error)
	GetByID(id uint) (*domain.Laporan, error)
	GetReportRecap(userID uint, startDate time.Time, endDate time.Time) (*ReportRecapResponse, error)
	GetReportRecapByUsers(userIDs []uint, startDate time.Time, endDate time.Time) (map[uint]ReportRecapResponse, error)
	GetReportRecapAggregated(filter ReportFilter) (*ReportRecapResponse, error)
	Update(laporan *domain.Laporan) error
	Delete(id uint) error
}

// reportRepository adalah implementasi dari ReportRepository.
type reportRepository struct {
	db *gorm.DB
}

// NewReportRepository membuat instance baru ReportRepository.
func NewReportRepository(db *gorm.DB) ReportRepository {
	return &reportRepository{db: db}
}

// Create menyimpan data laporan ke database.
func (r *reportRepository) Create(laporan *domain.Laporan) error {
	return r.db.Create(laporan).Error
}

// Update memperbarui data laporan di database (misal status/komentar).
func (r *reportRepository) Update(laporan *domain.Laporan) error {
	return r.db.Save(laporan).Error
}

// Delete menghapus data laporan dari database.
func (r *reportRepository) Delete(id uint) error {
	return r.db.Delete(&domain.Laporan{}, id).Error
}

// CreateFileLaporan menyimpan data file laporan ke database.
func (r *reportRepository) CreateFileLaporan(file *domain.FileLaporan) error {
	return r.db.Create(file).Error
}

func applyReportFilter(db *gorm.DB, filter ReportFilter) *gorm.DB {
	query := db.Model(&domain.Laporan{})

	if filter.StartDate != "" {
		query = query.Where("laporan.waktu_pelaporan >= ?", filter.StartDate+" 00:00:00")
	}

	if filter.EndDate != "" {
		query = query.Where("laporan.waktu_pelaporan <= ?", filter.EndDate+" 23:59:59")
	}

	if len(filter.UserIDs) > 0 {
		query = query.Where("laporan.user_id IN ?", filter.UserIDs)
	} else if filter.UserID > 0 {
		query = query.Where("laporan.user_id = ?", filter.UserID)
	}

	needsJoin := false
	if filter.UserRole != "" {
		needsJoin = true
		if filter.OwnID > 0 {
			query = query.Joins("JOIN users ON users.id = laporan.user_id").
				Where("(users.role = ? OR laporan.user_id = ?)", filter.UserRole, filter.OwnID)
		} else {
			query = query.Joins("JOIN users ON users.id = laporan.user_id").
				Where("users.role = ?", filter.UserRole)
		}
	}

	if filter.JabatanID > 0 {
		if !needsJoin {
			query = query.Joins("JOIN users ON users.id = laporan.user_id")
		}
		query = query.Where("users.jabatan_id = ?", filter.JabatanID)
	}

	return query
}

// GetAll mengambil semua laporan berdasarkan filter yang diberikan.
// Mengembalikan slice laporan, total count, dan error.
func (r *reportRepository) GetAll(filter ReportFilter) ([]domain.Laporan, int64, error) {
	var reports []domain.Laporan
	var total int64

	query := applyReportFilter(r.db, filter)

	// Hitung total data sebelum pagination (untuk metadata response)
	if err := query.Count(&total).Error; err != nil {
		return nil, 0, err
	}

	// Default limit jika tidak diset
	limit := filter.Limit
	if limit <= 0 {
		limit = 10
	}

	// Terapkan pagination dan sorting
	sortDir := "DESC"
	if filter.SortOrder == "asc" {
		sortDir = "ASC"
	}
	err := query.
		Preload("User").
		Preload("User.Jabatan").
		Preload("User.Supervisor").
		Preload("TugasOrganisasi").
		Order("laporan.waktu_pelaporan " + sortDir + ", laporan.id " + sortDir).
		Limit(limit).
		Offset(filter.Offset).
		Find(&reports).Error

	if err != nil {
		return nil, 0, err
	}

	return reports, total, nil
}

// FindDuplicateOfflineReport mencari laporan duplikat untuk sinkronisasi offline tanpa preload relasi.
func (r *reportRepository) FindDuplicateOfflineReport(userID uint, waktu time.Time, deskripsi string) (*domain.Laporan, error) {
	var laporan domain.Laporan
	err := r.db.
		Where("user_id = ? AND waktu_pelaporan = ? AND deskripsi_hasil = ?", userID, waktu, deskripsi).
		First(&laporan).Error
	if err != nil {
		return nil, err
	}
	return &laporan, nil
}

// GetByID mengambil satu laporan berdasarkan ID beserta relasinya.
func (r *reportRepository) GetByID(id uint) (*domain.Laporan, error) {
	var laporan domain.Laporan
	err := r.db.
		Preload("User").
		Preload("User.Jabatan").
		Preload("User.Supervisor").
		Preload("TugasOrganisasi").
		Where("id = ?", id).
		First(&laporan).Error

	if err != nil {
		return nil, err
	}
	return &laporan, nil
}

// GetFileByReportID mengambil file lampiran berdasarkan ID laporan.
func (r *reportRepository) GetFileByReportID(reportID uint) (*domain.FileLaporan, error) {
	var fileLaporan domain.FileLaporan
	err := r.db.Where("laporan_id = ?", reportID).First(&fileLaporan).Error
	if err != nil {
		return nil, err
	}
	return &fileLaporan, nil
}

// GetReportRecap menghitung agregasi status dan jam kerja laporan.
func (r *reportRepository) GetReportRecap(userID uint, startDate time.Time, endDate time.Time) (*ReportRecapResponse, error) {
	var rekap ReportRecapResponse

	err := r.db.Model(&domain.Laporan{}).
		Select("COALESCE(COUNT(id), 0) as total_laporan, "+
			"COALESCE(SUM(CASE WHEN status IN ('sudah_direview', 'disetujui', 'Disetujui') THEN 1 ELSE 0 END), 0) as total_sudah_direview, "+
			"COALESCE(SUM(CASE WHEN status IN ('menunggu_review', 'Menunggu') THEN 1 ELSE 0 END), 0) as total_menunggu, "+
			"COALESCE(SUM(CASE WHEN status IN ('ditolak', 'Ditolak') THEN 1 ELSE 0 END), 0) as total_ditolak, "+
			"COALESCE(SUM(jam_kerja), 0) as total_jam_kerja").
		Where("(? = 0 OR user_id = ?) AND waktu_pelaporan BETWEEN ? AND ?", userID, userID, startDate, endDate).
		Scan(&rekap).Error

	if err != nil {
		return nil, err
	}
	rekap.TotalDisetujui = rekap.TotalSudahDireview
	return &rekap, nil
}

// GetReportRecapAggregated menghitung agregasi status dan jam kerja laporan untuk banyak user berdasarkan filter.
func (r *reportRepository) GetReportRecapAggregated(filter ReportFilter) (*ReportRecapResponse, error) {
	var rekap ReportRecapResponse

	query := applyReportFilter(r.db, filter)

	err := query.Select("COALESCE(COUNT(laporan.id), 0) as total_laporan, " +
		"COALESCE(SUM(CASE WHEN laporan.status IN ('sudah_direview', 'disetujui', 'Disetujui') THEN 1 ELSE 0 END), 0) as total_sudah_direview, " +
		"COALESCE(SUM(CASE WHEN laporan.status IN ('menunggu_review', 'Menunggu') THEN 1 ELSE 0 END), 0) as total_menunggu, " +
		"COALESCE(SUM(CASE WHEN laporan.status IN ('ditolak', 'Ditolak') THEN 1 ELSE 0 END), 0) as total_ditolak, " +
		"COALESCE(SUM(laporan.jam_kerja), 0) as total_jam_kerja").
		Scan(&rekap).Error

	if err != nil {
		return nil, err
	}
	rekap.TotalDisetujui = rekap.TotalSudahDireview
	return &rekap, nil
}

// GetReportRecapByUsers menghitung rekap laporan per user dalam satu query GROUP BY.
func (r *reportRepository) GetReportRecapByUsers(userIDs []uint, startDate time.Time, endDate time.Time) (map[uint]ReportRecapResponse, error) {
	result := make(map[uint]ReportRecapResponse)
	if len(userIDs) == 0 {
		return result, nil
	}

	type userRecapRow struct {
		UserID uint `gorm:"column:user_id"`
		ReportRecapResponse
	}
	var rows []userRecapRow
	err := r.db.Model(&domain.Laporan{}).
		Select("user_id, "+
			"COALESCE(COUNT(id), 0) as total_laporan, "+
			"COALESCE(SUM(CASE WHEN status IN ('sudah_direview', 'disetujui', 'Disetujui') THEN 1 ELSE 0 END), 0) as total_sudah_direview, "+
			"COALESCE(SUM(CASE WHEN status IN ('menunggu_review', 'Menunggu') THEN 1 ELSE 0 END), 0) as total_menunggu, "+
			"COALESCE(SUM(CASE WHEN status IN ('ditolak', 'Ditolak') THEN 1 ELSE 0 END), 0) as total_ditolak, "+
			"COALESCE(SUM(jam_kerja), 0) as total_jam_kerja").
		Where("user_id IN ? AND waktu_pelaporan BETWEEN ? AND ?", userIDs, startDate, endDate).
		Group("user_id").
		Scan(&rows).Error
	if err != nil {
		return nil, err
	}

	for _, row := range rows {
		rec := row.ReportRecapResponse
		rec.TotalDisetujui = rec.TotalSudahDireview
		result[row.UserID] = rec
	}
	return result, nil
}

