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

func TestUserRepository_DeleteWithCleanup_PreservesOtherPenilaianAndNullifiesTaskRef(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	require.NoError(t, err)

	err = db.AutoMigrate(
		&domain.RefJabatan{},
		&domain.RefKategoriPegawai{},
		&domain.User{},
		&domain.TugasOrganisasi{},
		&domain.Laporan{},
		&domain.FileLaporan{},
		&domain.Penilaian{},
		&domain.RefSkorPenilaian{},
		&domain.Notification{},
		&domain.NotificationRead{},
		&domain.Absensi{},
		&domain.PengajuanIzin{},
	)
	require.NoError(t, err)

	repo := NewUserRepository(db)

	kasi := domain.User{NIP: "3001", Nama: "Kasi", Password: "x", Role: "kasi"}
	staf := domain.User{NIP: "3002", Nama: "Staf", Password: "x", Role: "staf"}
	require.NoError(t, db.Create(&kasi).Error)
	require.NoError(t, db.Create(&staf).Error)

	// Kasi menilai staf
	penilaianStaf := domain.Penilaian{
		UserID:         &staf.ID,
		PenilaiID:      &kasi.ID,
		JenisPeriode:   "Bulanan",
		Bulan:          3,
		Tahun:          2026,
		TanggalMulai:   time.Now(),
		TanggalSelesai: time.Now(),
	}
	require.NoError(t, db.Create(&penilaianStaf).Error)

	// Kasi membuat tugas organisasi yang dilaporkan oleh staf
	task := domain.TugasOrganisasi{JudulTugas: "Tugas Kasi", CreatedBy: &kasi.ID}
	require.NoError(t, db.Create(&task).Error)
	lapStaf := domain.Laporan{
		UserID:            &staf.ID,
		TugasOrganisasiID: &task.ID,
		JudulKegiatan:     "Lapor",
		DeskripsiHasil:    "Selesai",
		WaktuPelaporan:    time.Now(),
	}
	require.NoError(t, db.Create(&lapStaf).Error)

	_, err = repo.DeleteWithCleanup(kasi.ID)
	require.NoError(t, err)

	// Penilaian staf harus tetap ada dengan penilai_id = nil
	var gotPenilaian domain.Penilaian
	require.NoError(t, db.First(&gotPenilaian, penilaianStaf.ID).Error)
	assert.Nil(t, gotPenilaian.PenilaiID)

	// Laporan staf harus tetap ada dengan tugas_organisasi_id = nil
	var gotLap domain.Laporan
	require.NoError(t, db.First(&gotLap, lapStaf.ID).Error)
	assert.Nil(t, gotLap.TugasOrganisasiID)
}
