package service

import (
	"errors"
	"fmt"
	"io"
	"mime/multipart"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/google/uuid"
	"golang.org/x/crypto/bcrypt"

	"laporanharianapi/internal/apperror"
	"laporanharianapi/internal/domain"
	"laporanharianapi/internal/repository"
)

// CreateUserRequest adalah DTO untuk request pembuatan user baru.
type CreateUserRequest struct {
	NIP          string `json:"nip" validate:"required"`
	Nama         string `json:"nama" validate:"required"`
	Password     string `json:"password" validate:"required,min=8"`
	Role         string `json:"role" validate:"required"`
	JabatanID    *uint  `json:"jabatan_id"`
	SupervisorID *uint  `json:"supervisor_id"`
}

// UpdateUserRequest adalah DTO untuk request update user.
type UpdateUserRequest struct {
	NIP                      string `json:"nip"`
	Nama                     string `json:"nama"`
	Password                 string `json:"password"` // Optional, jika kosong password tidak diupdate
	Role                     string `json:"role"`
	JabatanID                *uint  `json:"jabatan_id"`
	SupervisorID             *uint  `json:"supervisor_id"`
	ReassignFromSupervisorID *uint  `json:"reassign_from_supervisor_id"`
	ReassignToSupervisorID   *uint  `json:"reassign_to_supervisor_id"`
}

// ReassignSupervisorRequest adalah DTO untuk memindahkan supervisor bawahan secara massal.
type ReassignSupervisorRequest struct {
	FromSupervisorID uint   `json:"from_supervisor_id"`
	ToSupervisorID   uint   `json:"to_supervisor_id"`
	UserIDs          []uint `json:"user_ids"`
}

// ChangePasswordRequest adalah DTO untuk request ubah password.
type ChangePasswordRequest struct {
	OldPassword string `json:"old_password" validate:"required"`
	NewPassword string `json:"new_password" validate:"required,min=8"`
}

// UserService adalah interface untuk operasi bisnis User.
type UserService interface {
	GetAllUsers() ([]domain.User, error)
	GetUserByID(id uint) (*domain.User, error)
	CreateUser(req CreateUserRequest) (*domain.User, error)
	UpdateUser(id uint, req UpdateUserRequest, requesterRole string) (*domain.User, error)
	DeleteUser(id uint, requesterRole string) error
	ChangePassword(userID uint, req ChangePasswordRequest) error
	ResetPasswordByAdmin(targetUserID uint, newPassword string, requesterRole string) error
	UpdateProfilePhoto(userID uint, fileHeader *multipart.FileHeader) (string, error)
	UpdateFCMToken(userID uint, token string) error
	GetSupervisors(roleFilter string) ([]domain.User, error)
	GetUsersByRoles(roles []string) ([]domain.User, error)
	ReassignSupervisor(req ReassignSupervisorRequest) (int64, error)
}

// userService adalah implementasi dari UserService.
type userService struct {
	userRepo       repository.UserRepository
	supervisorRepo repository.SupervisorRepository
}

// NewUserService membuat instance baru UserService.
func NewUserService(userRepo repository.UserRepository, supervisorRepo repository.SupervisorRepository) UserService {
	return &userService{
		userRepo:       userRepo,
		supervisorRepo: supervisorRepo,
	}
}

// GetAllUsers mengambil semua user.
func (s *userService) GetAllUsers() ([]domain.User, error) {
	users, err := s.userRepo.FindAll()
	if err != nil {
		return nil, err
	}
	for i := range users {
		s.fillLurahSupervisor(&users[i])
	}
	return users, nil
}

// GetUsersByRoles mengambil user berdasarkan roles.
func (s *userService) GetUsersByRoles(roles []string) ([]domain.User, error) {
	users, err := s.userRepo.FindByRoles(roles)
	if err != nil {
		return nil, err
	}
	for i := range users {
		s.fillLurahSupervisor(&users[i])
	}
	return users, nil
}

// GetUserByID mengambil user berdasarkan ID.
func (s *userService) GetUserByID(id uint) (*domain.User, error) {
	user, err := s.userRepo.FindByID(id)
	if err != nil {
		return nil, errors.New("user tidak ditemukan")
	}
	s.fillLurahSupervisor(user)
	return user, nil
}

func (s *userService) fillLurahSupervisor(user *domain.User) {
	if user != nil && (strings.ToLower(user.Role) == "lurah" || (user.Jabatan != nil && strings.ToLower(user.Jabatan.NamaJabatan) == "lurah")) {
		if user.Supervisor == nil {
			if s.supervisorRepo != nil {
				supervisorData, err := s.supervisorRepo.GetSupervisor()
				if err == nil && supervisorData != nil {
					user.Supervisor = &domain.User{
						Nama: supervisorData.Nama,
						NIP:  supervisorData.NIP,
					}
					return
				}
			}
			user.Supervisor = &domain.User{
				Nama: "Atasan Lurah",
				NIP:  "-",
			}
		}
	}
}

// CreateUser membuat user baru.
func (s *userService) CreateUser(req CreateUserRequest) (*domain.User, error) {
	// Validasi input
	if req.NIP == "" {
		return nil, errors.New("NIP wajib diisi")
	}
	if req.Nama == "" {
		return nil, errors.New("nama wajib diisi")
	}
	if req.Password == "" {
		return nil, errors.New("password wajib diisi")
	}
	if len(req.Password) < 8 {
		return nil, errors.New("password minimal 8 karakter")
	}
	if req.Role == "" {
		return nil, errors.New("role wajib diisi")
	}

	// Cek apakah NIP sudah terdaftar
	existingUser, _ := s.userRepo.FindByNIP(req.NIP)
	if existingUser != nil {
		return nil, errors.New("NIP sudah terdaftar")
	}

	// Hash password menggunakan bcrypt
	hashedPassword, err := bcrypt.GenerateFromPassword([]byte(req.Password), bcrypt.DefaultCost)
	if err != nil {
		return nil, errors.New("gagal mengenkripsi password")
	}

	// Buat objek user
	user := &domain.User{
		NIP:          req.NIP,
		Nama:         req.Nama,
		Password:     string(hashedPassword),
		Role:         req.Role,
		JabatanID:    req.JabatanID,
		SupervisorID: req.SupervisorID,
		CreatedAt:    time.Now(),
	}

	// Simpan ke database
	err = s.userRepo.Create(user)
	if err != nil {
		return nil, errors.New("gagal membuat user")
	}

	// Auto-reassign bawahan jika user baru adalah sekertaris
	roleLower := strings.ToLower(user.Role)
	if roleLower == "sekertaris" || roleLower == "sekretaris" {
		if err := reassignSubordinatesToSekretaris(s.userRepo, user.ID); err != nil {
			return nil, err
		}
	}

	// Return user yang baru dibuat
	createdUser, err := s.userRepo.FindByID(user.ID)
	if err != nil {
		return user, nil
	}

	return createdUser, nil
}

// UpdateUser memperbarui data user.
func (s *userService) UpdateUser(id uint, req UpdateUserRequest, requesterRole string) (*domain.User, error) {
	// Cek apakah user ada
	existingUser, err := s.userRepo.FindByID(id)
	if err != nil {
		return nil, apperror.ErrUserNotFound
	}

	// Proteksi hierarki: Sekertaris / non-admin tidak boleh mengedit akun pimpinan (Lurah / Admin)
	if requesterRole != "" && strings.ToLower(requesterRole) != "admin" {
		existingRoleLower := strings.ToLower(existingUser.Role)
		if existingRoleLower == "lurah" || existingRoleLower == "admin" {
			return nil, apperror.ErrForbidden
		}
		// Dan tidak boleh mempromosikan user ke role Lurah/Admin
		if req.Role != "" {
			reqRoleLower := strings.ToLower(req.Role)
			if reqRoleLower == "lurah" || reqRoleLower == "admin" {
				return nil, apperror.ErrForbidden
			}
		}
	}

	// Validasi NIP unik jika diubah
	if req.NIP != "" && req.NIP != existingUser.NIP {
		userWithNIP, _ := s.userRepo.FindByNIP(req.NIP)
		if userWithNIP != nil {
			return nil, apperror.ErrNIPAlreadyExists
		}
		existingUser.NIP = req.NIP
	}

	// Update fields jika disediakan
	oldRoleLower := strings.ToLower(existingUser.Role)
	if req.Nama != "" {
		existingUser.Nama = req.Nama
	}
	if req.Role != "" {
		existingUser.Role = req.Role
	}
	if req.JabatanID != nil {
		existingUser.JabatanID = req.JabatanID
	}
	if req.SupervisorID != nil {
		existingUser.SupervisorID = req.SupervisorID
	}

	// Update password jika disediakan
	if req.Password != "" {
		if len(req.Password) < 8 {
			return nil, errors.New("password minimal 8 karakter")
		}
		hashedPassword, err := bcrypt.GenerateFromPassword([]byte(req.Password), bcrypt.DefaultCost)
		if err != nil {
			return nil, errors.New("gagal mengenkripsi password")
		}
		existingUser.Password = string(hashedPassword)
	}

	// Simpan perubahan ke database
	err = s.userRepo.Update(existingUser)
	if err != nil {
		return nil, errors.New("gagal memperbarui data user")
	}

	// Auto-reassign bawahan saat pergantian pejabat
	if req.ReassignFromSupervisorID != nil && *req.ReassignFromSupervisorID > 0 && *req.ReassignFromSupervisorID != id {
		if _, err := s.userRepo.ReassignSupervisor(*req.ReassignFromSupervisorID, id, nil); err != nil {
			return nil, errors.New("gagal memindahkan bawahan dari supervisor lama")
		}
	} else {
		newRoleLower := strings.ToLower(existingUser.Role)
		isNewSekertaris := newRoleLower == "sekertaris" || newRoleLower == "sekretaris"
		wasSekertaris := oldRoleLower == "sekertaris" || oldRoleLower == "sekretaris"
		if isNewSekertaris && !wasSekertaris {
			if err := reassignSubordinatesToSekretaris(s.userRepo, id); err != nil {
				return nil, err
			}
		}
	}

	if req.ReassignToSupervisorID != nil && *req.ReassignToSupervisorID > 0 && *req.ReassignToSupervisorID != id {
		if _, err := s.userRepo.ReassignSupervisor(id, *req.ReassignToSupervisorID, nil); err != nil {
			return nil, errors.New("gagal memindahkan bawahan ke supervisor baru")
		}
	}

	// Return user yang sudah diupdate
	updatedUser, err := s.userRepo.FindByID(id)
	if err != nil {
		return existingUser, nil
	}

	return updatedUser, nil
}

// DeleteUser menghapus user berdasarkan ID beserta data terkait dan file fisik.
func (s *userService) DeleteUser(id uint, requesterRole string) error {
	// Cek apakah user ada
	targetUser, err := s.userRepo.FindByID(id)
	if err != nil {
		return apperror.ErrUserNotFound
	}

	// Proteksi hierarki: Sekertaris / non-admin tidak boleh menghapus akun pimpinan (Lurah, Admin, atau sesama Sekertaris)
	if requesterRole != "" && strings.ToLower(requesterRole) != "admin" {
		targetRoleLower := strings.ToLower(targetUser.Role)
		if targetRoleLower == "lurah" || targetRoleLower == "admin" || targetRoleLower == "sekertaris" {
			return apperror.ErrForbidden
		}
	}

	// Hapus user dan data terkait di database
	filePaths, err := s.userRepo.DeleteWithCleanup(id)
	if err != nil {
		return errors.New("gagal menghapus user dan data terkait")
	}

	// Hapus file fisik dari disk
	for _, path := range filePaths {
		if path != "" {
			// Pastikan path menggunakan separator yang benar untuk OS
			os.Remove(filepath.FromSlash(path))
		}
	}

	return nil
}

// ChangePassword mengubah password user dengan validasi old password.
func (s *userService) ChangePassword(userID uint, req ChangePasswordRequest) error {
	// 1. Validasi input tidak boleh kosong
	if req.OldPassword == "" {
		return errors.New("password lama wajib diisi")
	}
	if req.NewPassword == "" {
		return errors.New("password baru wajib diisi")
	}

	// 2. Validasi panjang password baru minimal 8 karakter
	if len(req.NewPassword) < 8 {
		return errors.New("password baru minimal 8 karakter")
	}

	// 3. Ambil data user dari database
	user, err := s.userRepo.FindByID(userID)
	if err != nil {
		return apperror.ErrUserNotFound
	}

	// 4. Verifikasi old_password cocok dengan hash di database
	err = bcrypt.CompareHashAndPassword([]byte(user.Password), []byte(req.OldPassword))
	if err != nil {
		return apperror.ErrOldPasswordMismatch
	}

	// Validasi password baru tidak boleh sama dengan password lama
	if req.OldPassword == req.NewPassword {
		return apperror.ErrSamePassword
	}

	// 5. Hash new_password menggunakan bcrypt
	hashedPassword, err := bcrypt.GenerateFromPassword([]byte(req.NewPassword), bcrypt.DefaultCost)
	if err != nil {
		return errors.New("gagal mengenkripsi password baru")
	}

	// 6. Update password di database (hanya field password)
	err = s.userRepo.UpdatePassword(userID, string(hashedPassword))
	if err != nil {
		return errors.New("gagal mengubah password")
	}

	return nil
}

// ResetPasswordByAdmin mereset password user oleh admin/sekertaris tanpa memerlukan password lama.
func (s *userService) ResetPasswordByAdmin(targetUserID uint, newPassword string, requesterRole string) error {
	// 1. Validasi input: Jika kosong, gunakan default password
	if newPassword == "" {
		newPassword = "password123"
	}

	if len(newPassword) < 8 {
		return errors.New("password baru minimal 8 karakter")
	}

	// 2. Cek keberadaan user
	targetUser, err := s.userRepo.FindByID(targetUserID)
	if err != nil {
		return apperror.ErrUserNotFound
	}

	// Proteksi hierarki: Sekertaris / non-admin tidak boleh mereset password akun Lurah atau Admin
	if requesterRole != "" && strings.ToLower(requesterRole) != "admin" {
		targetRoleLower := strings.ToLower(targetUser.Role)
		if targetRoleLower == "lurah" || targetRoleLower == "admin" {
			return apperror.ErrForbidden
		}
	}

	// 3. Hash password baru menggunakan bcrypt
	hashedPassword, err := bcrypt.GenerateFromPassword([]byte(newPassword), bcrypt.DefaultCost)
	if err != nil {
		return errors.New("gagal mengenkripsi password baru")
	}

	// 4. Update password di database
	err = s.userRepo.UpdatePassword(targetUserID, string(hashedPassword))
	if err != nil {
		return errors.New("gagal mereset password")
	}

	return nil
}

// UpdateProfilePhoto mengubah foto profil user.
func (s *userService) UpdateProfilePhoto(userID uint, fileHeader *multipart.FileHeader) (string, error) {
	// 1. Validasi tipe file (termasuk format kamera HP modern)
	ext := strings.ToLower(filepath.Ext(fileHeader.Filename))
	if ext != ".jpg" && ext != ".jpeg" && ext != ".png" && ext != ".webp" && ext != ".heic" {
		return "", errors.New("format file tidak didukung, gunakan JPG/JPEG/PNG/WEBP/HEIC")
	}

	// 3. Ambil data user untuk cek foto lama
	user, err := s.userRepo.FindByID(userID)
	if err != nil {
		return "", errors.New("user tidak ditemukan")
	}

	var oldPhotoPath string
	if user.FotoPath != nil && *user.FotoPath != "" {
		oldPhotoPath = filepath.FromSlash(*user.FotoPath)
	}

	// 4. Simpan file baru ke ./uploads/photos/
	uploadDir := "./uploads/photos"
	err = os.MkdirAll(uploadDir, os.ModePerm)
	if err != nil {
		return "", fmt.Errorf("gagal membuat direktori upload: %v", err)
	}

	newFileName := uuid.New().String() + ext
	destPath := filepath.Join(uploadDir, newFileName)

	src, err := fileHeader.Open()
	if err != nil {
		return "", fmt.Errorf("gagal membuka file foto: %w", err)
	}
	defer src.Close()

	dst, err := os.Create(destPath)
	if err != nil {
		return "", fmt.Errorf("gagal membuat file tujuan foto: %w", err)
	}
	defer dst.Close()

	_, err = io.Copy(dst, src)
	if err != nil {
		return "", fmt.Errorf("gagal menyalin isi file foto: %w", err)
	}

	destPathSlash := filepath.ToSlash(destPath)

	// 5. Update foto_path di database
	err = s.userRepo.UpdateFoto(userID, destPathSlash)
	if err != nil {
		// Hapus file yang baru diupload jika gagal update DB
		os.Remove(destPath)
		return "", errors.New("gagal mengupdate foto profil")
	}

	// 6. Hapus foto lama setelah foto baru sukses disimpan dan DB ter-update
	if oldPhotoPath != "" {
		os.Remove(oldPhotoPath)
	}

	return destPathSlash, nil
}

// GetSupervisors mengambil daftar atasan secara dinamis berdasarkan query parameter roleFilter.
func (s *userService) GetSupervisors(roleFilter string) ([]domain.User, error) {
	supervisors, err := s.userRepo.FindSupervisors(roleFilter)
	if err != nil {
		return nil, err
	}
	if len(supervisors) == 0 {
		return nil, errors.New("data atasan tidak ditemukan")
	}
	return supervisors, nil
}

// UpdateFCMToken memperbarui token FCM untuk pengguna tertentu
func (s *userService) UpdateFCMToken(userID uint, token string) error {
	// Validasi token tidak boleh kosong
	if token == "" {
		return errors.New("fcm token tidak boleh kosong")
	}

	// Update ke database
	err := s.userRepo.UpdateFCMToken(userID, token)
	if err != nil {
		return errors.New("gagal mengupdate fcm token")
	}

	return nil
}

func isSupervisorRole(role string) bool {
	switch strings.ToLower(role) {
	case "lurah", "sekertaris", "sekretaris", "kasi", "atasan", "admin":
		return true
	default:
		return false
	}
}

// ReassignSupervisor memindahkan supervisor_id bawahan secara massal ke supervisor baru.
func (s *userService) ReassignSupervisor(req ReassignSupervisorRequest) (int64, error) {
	if req.ToSupervisorID == 0 {
		return 0, errors.New("supervisor tujuan wajib diisi")
	}
	if req.FromSupervisorID == 0 && len(req.UserIDs) == 0 {
		return 0, errors.New("from_supervisor_id atau user_ids wajib diisi")
	}
	if req.FromSupervisorID > 0 && req.FromSupervisorID == req.ToSupervisorID {
		return 0, errors.New("supervisor asal dan tujuan tidak boleh sama")
	}

	toSupervisor, err := s.userRepo.FindByID(req.ToSupervisorID)
	if err != nil || toSupervisor == nil {
		return 0, errors.New("supervisor tujuan tidak ditemukan")
	}
	if !isSupervisorRole(toSupervisor.Role) {
		return 0, errors.New("user tujuan bukan pejabat/atasan")
	}

	return s.userRepo.ReassignSupervisor(req.FromSupervisorID, req.ToSupervisorID, req.UserIDs)
}

// reassignSubordinatesToSekretaris memindahkan bawahan dari sekertaris lama (atau staf tanpa supervisor) ke sekertaris baru.
func reassignSubordinatesToSekretaris(userRepo repository.UserRepository, newSekretarisID uint) error {
	if existingSekertaris, err := userRepo.FindByRoles([]string{"sekertaris", "sekretaris", "Sekertaris", "Sekretaris"}); err == nil {
		for _, oldSup := range existingSekertaris {
			if oldSup.ID != newSekretarisID {
				if _, err := userRepo.ReassignSupervisor(oldSup.ID, newSekretarisID, nil); err != nil {
					return errors.New("gagal memindahkan bawahan dari sekertaris lama")
				}
			}
		}
	}

	if stafUsers, err := userRepo.FindByRoles([]string{"staf", "Staf"}); err == nil {
		var unassignedIDs []uint
		for _, u := range stafUsers {
			if u.ID != newSekretarisID && u.SupervisorID == nil {
				unassignedIDs = append(unassignedIDs, u.ID)
			}
		}
		if len(unassignedIDs) > 0 {
			if _, err := userRepo.ReassignSupervisor(0, newSekretarisID, unassignedIDs); err != nil {
				return errors.New("gagal memindahkan staf tanpa atasan ke sekertaris baru")
			}
		}
	}

	return nil
}
