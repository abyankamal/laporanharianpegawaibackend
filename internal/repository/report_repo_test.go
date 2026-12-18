package repository

import (
	"testing"
	"time"

	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"

	"laporanharianapi/internal/domain"
)

func setupReportTestDB(t *testing.T) *gorm.DB {
	t.Helper()
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	require.NoError(t, err)

	err = db.AutoMigrate(&domain.RefJabatan{}, &domain.User{}, &domain.TugasOrganisasi{}, &domain.Laporan{})
	require.NoError(t, err)
	return db
}

func TestReportRepository_GetAll_FiltersAndRBAC(t *testing.T) {
	db := setupReportTestDB(t)
	repo := NewReportRepository(db)

	jabatanA := domain.RefJabatan{NamaJabatan: "Pelayanan"}
	jabatanB := domain.RefJabatan{NamaJabatan: "Pemerintahan"}
	require.NoError(t, db.Create(&jabatanA).Error)
	require.NoError(t, db.Create(&jabatanB).Error)

	staf := domain.User{NIP: "1001", Nama: "Staf A", Password: "x", Role: "staf", JabatanID: &jabatanA.ID}
	kasi := domain.User{NIP: "1002", Nama: "Kasi B", Password: "x", Role: "kasi", JabatanID: &jabatanB.ID}
	sekretaris := domain.User{NIP: "1003", Nama: "Sekretaris", Password: "x", Role: "sekertaris", JabatanID: &jabatanA.ID}
	require.NoError(t, db.Create(&staf).Error)
	require.NoError(t, db.Create(&kasi).Error)
	require.NoError(t, db.Create(&sekretaris).Error)

	t1 := time.Date(2026, 3, 10, 9, 0, 0, 0, time.Local)
	t2 := time.Date(2026, 3, 11, 9, 0, 0, 0, time.Local)

	require.NoError(t, db.Create(&domain.Laporan{UserID: &staf.ID, JudulKegiatan: "L1", DeskripsiHasil: "D1", WaktuPelaporan: t1, Status: "disetujui", JamKerja: 4}).Error)
	require.NoError(t, db.Create(&domain.Laporan{UserID: &kasi.ID, JudulKegiatan: "L2", DeskripsiHasil: "D2", WaktuPelaporan: t1, Status: "menunggu_review", JamKerja: 3}).Error)
	require.NoError(t, db.Create(&domain.Laporan{UserID: &sekretaris.ID, JudulKegiatan: "L3", DeskripsiHasil: "D3", WaktuPelaporan: t2, Status: "disetujui", JamKerja: 5}).Error)

	// 1. Sekertaris RBAC (staf + own) + JabatanID combined (must not double-join users)
	reports, total, err := repo.GetAll(ReportFilter{
		UserRole:  domain.RoleStaf,
		OwnID:     int(sekretaris.ID),
		JabatanID: int(jabatanA.ID),
		Limit:     10,
	})
	require.NoError(t, err)
	assert.Equal(t, int64(2), total)
	assert.Len(t, reports, 2)

	// 2. Date range + UserIDs filter
	reports, total, err = repo.GetAll(ReportFilter{
		StartDate: "2026-03-10",
		EndDate:   "2026-03-10",
		UserIDs:   []int{int(staf.ID), int(kasi.ID)},
		Limit:     10,
	})
	require.NoError(t, err)
	assert.Equal(t, int64(2), total)
	assert.Len(t, reports, 2)

	// 3. GetReportRecapAggregated shares filter logic
	recap, err := repo.GetReportRecapAggregated(ReportFilter{
		UserRole: domain.RoleStaf,
		OwnID:    int(sekretaris.ID),
	})
	require.NoError(t, err)
	assert.Equal(t, 2, recap.TotalLaporan)
	assert.Equal(t, 9, recap.TotalJamKerja)
}

func TestReportRepository_GetAll_StablePaginationTieBreaker(t *testing.T) {
	db := setupReportTestDB(t)
	repo := NewReportRepository(db)

	u := domain.User{NIP: "2001", Nama: "Pegawai", Password: "x", Role: "staf"}
	require.NoError(t, db.Create(&u).Error)

	sameTime := time.Date(2026, 3, 15, 10, 0, 0, 0, time.Local)
	for i := 0; i < 4; i++ {
		require.NoError(t, db.Create(&domain.Laporan{
			UserID:         &u.ID,
			JudulKegiatan:  "Batch",
			DeskripsiHasil: "Hasil",
			WaktuPelaporan: sameTime,
		}).Error)
	}

	page1, total1, err := repo.GetAll(ReportFilter{Limit: 2, Offset: 0, SortOrder: "asc"})
	require.NoError(t, err)
	page2, total2, err := repo.GetAll(ReportFilter{Limit: 2, Offset: 2, SortOrder: "asc"})
	require.NoError(t, err)

	assert.Equal(t, int64(4), total1)
	assert.Equal(t, int64(4), total2)
	require.Len(t, page1, 2)
	require.Len(t, page2, 2)
	assert.NotEqual(t, page1[0].ID, page2[0].ID)
	assert.NotEqual(t, page1[1].ID, page2[1].ID)
	assert.Less(t, page1[0].ID, page1[1].ID)
	assert.Less(t, page1[1].ID, page2[0].ID)
}

func TestReportRepository_GetReportRecapByUsers(t *testing.T) {
	db := setupReportTestDB(t)
	repo := NewReportRepository(db)

	u1 := domain.User{NIP: "4001", Nama: "User 1", Password: "x", Role: "staf"}
	u2 := domain.User{NIP: "4002", Nama: "User 2", Password: "x", Role: "staf"}
	require.NoError(t, db.Create(&u1).Error)
	require.NoError(t, db.Create(&u2).Error)

	t1 := time.Date(2026, 3, 10, 9, 0, 0, 0, time.Local)
	require.NoError(t, db.Create(&domain.Laporan{UserID: &u1.ID, JudulKegiatan: "A", DeskripsiHasil: "D", WaktuPelaporan: t1, Status: "disetujui", JamKerja: 4}).Error)
	require.NoError(t, db.Create(&domain.Laporan{UserID: &u1.ID, JudulKegiatan: "B", DeskripsiHasil: "D", WaktuPelaporan: t1, Status: "menunggu_review", JamKerja: 2}).Error)
	require.NoError(t, db.Create(&domain.Laporan{UserID: &u2.ID, JudulKegiatan: "C", DeskripsiHasil: "D", WaktuPelaporan: t1, Status: "ditolak", JamKerja: 1}).Error)

	start := time.Date(2026, 3, 1, 0, 0, 0, 0, time.Local)
	end := time.Date(2026, 3, 31, 23, 59, 59, 0, time.Local)

	recapMap, err := repo.GetReportRecapByUsers([]uint{u1.ID, u2.ID}, start, end)
	require.NoError(t, err)
	assert.Equal(t, 2, recapMap[u1.ID].TotalLaporan)
	assert.Equal(t, 1, recapMap[u1.ID].TotalSudahDireview)
	assert.Equal(t, 1, recapMap[u1.ID].TotalMenunggu)
	assert.Equal(t, 6, recapMap[u1.ID].TotalJamKerja)

	assert.Equal(t, 1, recapMap[u2.ID].TotalLaporan)
	assert.Equal(t, 1, recapMap[u2.ID].TotalDitolak)

	emptyMap, err := repo.GetReportRecapByUsers(nil, start, end)
	require.NoError(t, err)
	assert.Empty(t, emptyMap)
}
