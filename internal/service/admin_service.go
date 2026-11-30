package service

import (
	"errors"
	"log"
	"os"
	"path/filepath"
	"strings"

	"golang.org/x/crypto/bcrypt"

	"laporanharianapi/internal/domain"
	"laporanharianapi/internal/repository"
	"laporanharianapi/pkg/fcm"
)

type AdminService interface {
	GetRekapLaporanAdmin(filter repository.AdminReportFilter) (*repository.AdminReportResponse, error)
	GetLaporanExportAdmin(filter repository.AdminReportFilter) ([]domain.Laporan, error)
	GetDashboardSummaryAdmin() (*repository.DashboardSummaryResponse, error)

	// Pegawai Management
	GetPegawaiAdmin(filter repository.AdminPegawaiFilter) (*repository.AdminPegawaiResponse, error)
	GetPegawaiStatistikAdmin() (*repository.PegawaiStatistik, error)
	CreatePegawaiAdmin(req *domain.User) error
	UpdatePegawaiAdmin(userID uint, req *domain.User) error
	DeletePegawaiAdmin(userID uint) error
	ResetPasswordPegawaiAdmin(userID uint, newPassword string) error

	// Pengumuman Management
	GetPengumumanAdmin(filter repository.AdminPengumumanFilter) (*repository.AdminPengumumanResponse, error)
	GetPengumumanStatistikAdmin() (*repository.PengumumanStatistik, error)
	CreatePengumumanAdmin(pengumuman *domain.Notification) error
	UpdatePengumumanAdmin(id uint, pengumuman *domain.Notification) error
	DeletePengumumanAdmin(id uint) error

	// Supervisor Lurah
	GetSupervisorLurahAdmin() (*domain.LurahSupervisor, error)
	UpdateSupervisorLurahAdmin(nama, nip string) error
}

type adminService struct {
	adminRepo      repository.AdminRepository
	userRepo       repository.UserRepository
	supervisorRepo repository.SupervisorRepository
}

func NewAdminService(adminRepo repository.AdminRepository, userRepo repository.UserRepository, supervisorRepo repository.SupervisorRepository) AdminService {
	return &adminService{
		adminRepo:      adminRepo,
		userRepo:       userRepo,
		supervisorRepo: supervisorRepo,
	}
}

func (s *adminService) GetRekapLaporanAdmin(filter repository.AdminReportFilter) (*repository.AdminReportResponse, error) {
	// Panggil repository untuk menjalankan query dengan filter
	laporanList, err := s.adminRepo.GetRekapLaporanAdmin(filter)
	if err != nil {
		return nil, err
	}

	return laporanList, nil
}

func (s *adminService) GetLaporanExportAdmin(filter repository.AdminReportFilter) ([]domain.Laporan, error) {
	return s.adminRepo.GetLaporanExportAdmin(filter)
}

func (s *adminService) GetDashboardSummaryAdmin() (*repository.DashboardSummaryResponse, error) {
	return s.adminRepo.GetDashboardSummaryAdmin()
}

// ---------------------------------------------------------
// PEGAWAI MANAGEMENT
// ---------------------------------------------------------

func (s *adminService) GetPegawaiAdmin(filter repository.AdminPegawaiFilter) (*repository.AdminPegawaiResponse, error) {
	return s.adminRepo.GetPegawaiAdmin(filter)
}

func (s *adminService) GetPegawaiStatistikAdmin() (*repository.PegawaiStatistik, error) {
	return s.adminRepo.GetPegawaiStatistik()
}

func (s *adminService) CreatePegawaiAdmin(req *domain.User) error {
	// 1. Validasi NIP Unique
	exists, err := s.userRepo.FindByNIP(req.NIP)
	if err == nil && exists != nil {
		return errors.New("NIP sudah terdaftar")
	}

	// 2. Validasi Password wajib dan minimal 8 karakter
	if req.Password == "" {
		return errors.New("password wajib diisi")
	}
	if len(req.Password) < 8 {
		return errors.New("password minimal 8 karakter")
	}

	// 3. Hash Password
	hashedPassword, err := bcrypt.GenerateFromPassword([]byte(req.Password), bcrypt.DefaultCost)
	if err != nil {
		return errors.New("gagal mengenkripsi kata sandi")
	}
	req.Password = string(hashedPassword)

	// 4. Simpan ke database
	if err := s.userRepo.Create(req); err != nil {
		return err
	}

	// 5. Auto-reassign bawahan jika user baru adalah sekertaris
	roleLower := strings.ToLower(req.Role)
	if roleLower == "sekertaris" || roleLower == "sekretaris" {
		return reassignSubordinatesToSekretaris(s.userRepo, req.ID)
	}

	return nil
}

func (s *adminService) UpdatePegawaiAdmin(userID uint, req *domain.User) error {
	// 1. Cari user lama
	existingUser, err := s.userRepo.FindByID(userID)
	if err != nil {
		return errors.New("pegawai tidak ditemukan")
	}

	// 2. Cek NIP duplikat (jika NIP diubah)
	if existingUser.NIP != req.NIP {
		nipOwner, err := s.userRepo.FindByNIP(req.NIP)
		if err == nil && nipOwner != nil {
			return errors.New("NIP sudah terdaftar pada pengguna lain")
		}
	}

	oldRoleLower := strings.ToLower(existingUser.Role)

	// 3. Update field
	existingUser.NIP = req.NIP
	existingUser.Nama = req.Nama
	existingUser.Role = req.Role
	// Jika jabatan dan foto ingin diupdate juga, masukkan di sini
	existingUser.JabatanID = req.JabatanID
	existingUser.FotoPath = req.FotoPath

	// 4. Update Password (Hanya jika diisi/dikirim di request)
	if req.Password != "" {
		hashedPassword, err := bcrypt.GenerateFromPassword([]byte(req.Password), bcrypt.DefaultCost)
		if err != nil {
			return errors.New("gagal mengenkripsi kata sandi")
		}
		existingUser.Password = string(hashedPassword)
	}

	// 5. Simpan Perubahan
	if err := s.userRepo.Update(existingUser); err != nil {
		return err
	}

	// 6. Auto-reassign bawahan jika dipromosikan menjadi sekertaris
	newRoleLower := strings.ToLower(existingUser.Role)
	isNewSekertaris := newRoleLower == "sekertaris" || newRoleLower == "sekretaris"
	wasSekertaris := oldRoleLower == "sekertaris" || oldRoleLower == "sekretaris"
	if isNewSekertaris && !wasSekertaris {
		return reassignSubordinatesToSekretaris(s.userRepo, existingUser.ID)
	}

	return nil
}

func (s *adminService) DeletePegawaiAdmin(userID uint) error {
	// Validasi eksistensi sebelum delete
	_, err := s.userRepo.FindByID(userID)
	if err != nil {
		return errors.New("pegawai tidak ditemukan")
	}

	filePaths, err := s.userRepo.DeleteWithCleanup(userID)
	if err != nil {
		return errors.New("gagal menghapus pegawai dan data terkait")
	}

	for _, path := range filePaths {
		if path != "" {
			os.Remove(filepath.FromSlash(path))
		}
	}

	return nil
}

func (s *adminService) ResetPasswordPegawaiAdmin(userID uint, newPassword string) error {
	// 1. Validasi input: Jika kosong, gunakan default password
	if newPassword == "" {
		newPassword = "password123"
	}
	if len(newPassword) < 8 {
		return errors.New("password baru minimal 8 karakter")
	}

	// 2. Cari pegawai
	_, err := s.userRepo.FindByID(userID)
	if err != nil {
		return errors.New("pegawai tidak ditemukan")
	}

	// 3. Hash password baru
	hashedPassword, err := bcrypt.GenerateFromPassword([]byte(newPassword), bcrypt.DefaultCost)
	if err != nil {
		return errors.New("gagal mengenkripsi kata sandi baru")
	}

	// 4. Update password di database
	return s.userRepo.UpdatePassword(userID, string(hashedPassword))
}

// ---------------------------------------------------------
// PENGUMUMAN MANAGEMENT
// ---------------------------------------------------------

func (s *adminService) GetPengumumanAdmin(filter repository.AdminPengumumanFilter) (*repository.AdminPengumumanResponse, error) {
	return s.adminRepo.GetPengumumanAdmin(filter)
}

func (s *adminService) GetPengumumanStatistikAdmin() (*repository.PengumumanStatistik, error) {
	return s.adminRepo.GetPengumumanStatistikAdmin()
}

func (s *adminService) CreatePengumumanAdmin(pengumuman *domain.Notification) error {
	// 1. Simpan ke database via repository
	err := s.adminRepo.CreatePengumumanAdmin(pengumuman)
	if err != nil {
		return err
	}

	// 2. Trigger Push Notification (Berdasarkan audience)
	// Jika UserID = 0 berarti audience "Semua Pegawai"
	if pengumuman.UserID == 0 {
		users, err := s.userRepo.FindAll()
		if err == nil {
			for _, u := range users {
				if u.FCMToken != nil && *u.FCMToken != "" {
					// Kirim secara async agar tidak menghambat response API
					go func(token, title, body string) {
						defer func() {
							if r := recover(); r != nil {
								log.Printf("⚠️ Recovered from panic in FCM goroutine: %v", r)
							}
						}()
						fcm.SendPushNotification(token, title, body)
					}(*u.FCMToken, pengumuman.Judul, pengumuman.Pesan)
				}
			}
		}
	} else {
		// Jika spesifik ke satu user (UserID != 0)
		u, err := s.userRepo.FindByID(uint(pengumuman.UserID))
		if err == nil && u.FCMToken != nil && *u.FCMToken != "" {
			go func(token, title, body string) {
				defer func() {
					if r := recover(); r != nil {
						log.Printf("⚠️ Recovered from panic in FCM single announcement goroutine: %v", r)
					}
				}()
				_ = fcm.SendPushNotification(token, title, body)
			}(*u.FCMToken, pengumuman.Judul, pengumuman.Pesan)
		}
	}

	return nil
}

func (s *adminService) UpdatePengumumanAdmin(id uint, pengumuman *domain.Notification) error {
	return s.adminRepo.UpdatePengumumanAdmin(id, pengumuman)
}

func (s *adminService) DeletePengumumanAdmin(id uint) error {
	return s.adminRepo.DeletePengumumanAdmin(id)
}

// ---------------------------------------------------------
// SUPERVISOR LURAH MANAGEMENT
// ---------------------------------------------------------

func (s *adminService) GetSupervisorLurahAdmin() (*domain.LurahSupervisor, error) {
	return s.supervisorRepo.GetSupervisor()
}

func (s *adminService) UpdateSupervisorLurahAdmin(nama, nip string) error {
	if nama == "" || nip == "" {
		return errors.New("nama dan NIP atasan tidak boleh kosong")
	}
	return s.supervisorRepo.UpdateSupervisor(nama, nip)
}

