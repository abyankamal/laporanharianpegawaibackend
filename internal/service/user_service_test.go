package service

import (
	"errors"
	"os"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"golang.org/x/crypto/bcrypt"

	"laporanharianapi/internal/domain"
	"laporanharianapi/internal/repository/mocks"
)

// ============================================================
// Test Login (AuthService)
// ============================================================

func TestLogin_Success(t *testing.T) {
	// Setup
	mockUserRepo := new(mocks.UserRepositoryMock)

	// Set JWT_SECRET agar tidak error
	os.Setenv("JWT_SECRET", "test-secret-key-for-unit-test")
	defer os.Unsetenv("JWT_SECRET")

	// Hash password untuk simulasi data di database (password seeder: 123456)
	hashedPassword, _ := bcrypt.GenerateFromPassword([]byte("123456"), bcrypt.DefaultCost)

	expectedUser := &domain.User{
		ID:       1,
		NIP:      "198106152014102004",
		Nama:     "Iis Yuniawardani, S.IP",
		Password: string(hashedPassword),
		Role:     "lurah",
	}

	// Mock: FindByNIP harus dipanggil dengan NIP yang benar dan mengembalikan user
	mockUserRepo.On("FindByNIP", "198106152014102004").Return(expectedUser, nil)

	// Buat service
	authSvc := NewAuthService(mockUserRepo)

	// Execute
	token, err := authSvc.Login("198106152014102004", "123456")

	// Assert
	assert.NoError(t, err)
	assert.NotEmpty(t, token, "Token JWT harus dikembalikan")
	mockUserRepo.AssertExpectations(t)
}

func TestLogin_Fail_NIPNotFound(t *testing.T) {
	// Setup
	mockUserRepo := new(mocks.UserRepositoryMock)

	// Mock: FindByNIP mengembalikan error (user tidak ditemukan)
	mockUserRepo.On("FindByNIP", "000000000").Return(nil, errors.New("record not found"))

	// Buat service
	authSvc := NewAuthService(mockUserRepo)

	// Execute
	token, err := authSvc.Login("000000000", "123456")

	// Assert
	assert.Error(t, err)
	assert.Empty(t, token)
	assert.Equal(t, "NIP atau password salah", err.Error())
	mockUserRepo.AssertExpectations(t)
}

func TestLogin_Fail_WrongPassword(t *testing.T) {
	// Setup
	mockUserRepo := new(mocks.UserRepositoryMock)

	hashedPassword, _ := bcrypt.GenerateFromPassword([]byte("123456"), bcrypt.DefaultCost)

	expectedUser := &domain.User{
		ID:       1,
		NIP:      "198106152014102004",
		Nama:     "Iis Yuniawardani, S.IP",
		Password: string(hashedPassword),
		Role:     "lurah",
	}

	// Mock: FindByNIP berhasil menemukan user
	mockUserRepo.On("FindByNIP", "198106152014102004").Return(expectedUser, nil)

	// Buat service
	authSvc := NewAuthService(mockUserRepo)

	// Execute: login dengan password yang salah (password seeder: 123456)
	token, err := authSvc.Login("198106152014102004", "wrongpassword")

	// Assert
	assert.Error(t, err)
	assert.Empty(t, token)
	assert.Equal(t, "NIP atau password salah", err.Error())
	mockUserRepo.AssertExpectations(t)
}

func TestRefreshToken_Success(t *testing.T) {
	mockUserRepo := new(mocks.UserRepositoryMock)

	os.Setenv("JWT_SECRET", "test-secret-key-for-unit-test")
	defer os.Unsetenv("JWT_SECRET")

	// Generate valid refresh token
	refreshClaims := jwt.MapClaims{
		"user_id":    float64(1),
		"role":       "staf",
		"token_type": "refresh",
		"exp":        time.Now().Add(30 * 24 * time.Hour).Unix(),
	}
	tokenString, _ := jwt.NewWithClaims(jwt.SigningMethodHS256, refreshClaims).SignedString([]byte("test-secret-key-for-unit-test"))

	mockUserRepo.On("FindByID", uint(1)).Return(&domain.User{
		ID:   1,
		Nama: "Pegawai Aktif",
		Role: "kasi", // Role updated in DB
	}, nil)

	authSvc := NewAuthService(mockUserRepo)

	res, err := authSvc.RefreshToken(tokenString)

	assert.NoError(t, err)
	assert.NotNil(t, res)
	assert.NotEmpty(t, res["access_token"])
	assert.NotEmpty(t, res["refresh_token"])
	mockUserRepo.AssertExpectations(t)
}

func TestRefreshToken_Fail_UserNotFound(t *testing.T) {
	mockUserRepo := new(mocks.UserRepositoryMock)

	os.Setenv("JWT_SECRET", "test-secret-key-for-unit-test")
	defer os.Unsetenv("JWT_SECRET")

	refreshClaims := jwt.MapClaims{
		"user_id":    float64(99),
		"role":       "staf",
		"token_type": "refresh",
		"exp":        time.Now().Add(30 * 24 * time.Hour).Unix(),
	}
	tokenString, _ := jwt.NewWithClaims(jwt.SigningMethodHS256, refreshClaims).SignedString([]byte("test-secret-key-for-unit-test"))

	mockUserRepo.On("FindByID", uint(99)).Return(nil, errors.New("user not found"))

	authSvc := NewAuthService(mockUserRepo)

	res, err := authSvc.RefreshToken(tokenString)

	assert.Error(t, err)
	assert.Nil(t, res)
	assert.Equal(t, "user tidak ditemukan atau akun tidak aktif", err.Error())
	mockUserRepo.AssertExpectations(t)
}

// ============================================================
// Test ChangePassword (UserService)
// ============================================================

func TestChangePassword_Success(t *testing.T) {
	// Setup
	mockUserRepo := new(mocks.UserRepositoryMock)

	hashedPassword, _ := bcrypt.GenerateFromPassword([]byte("oldpassword123"), bcrypt.DefaultCost)

	existingUser := &domain.User{
		ID:       1,
		NIP:      "198106152014102004",
		Nama:     "Iis Yuniawardani, S.IP",
		Password: string(hashedPassword),
		Role:     "lurah",
	}

	// Mock: FindByID mengembalikan user yang ada
	mockUserRepo.On("FindByID", uint(1)).Return(existingUser, nil)
	// Mock: UpdatePassword berhasil
	mockUserRepo.On("UpdatePassword", uint(1), mock.AnythingOfType("string")).Return(nil)

	// Buat service
	userSvc := NewUserService(mockUserRepo, nil)

	// Execute
	req := ChangePasswordRequest{
		OldPassword: "oldpassword123",
		NewPassword: "newpassword456",
	}
	err := userSvc.ChangePassword(1, req)

	// Assert
	assert.NoError(t, err)
	mockUserRepo.AssertExpectations(t)
}

func TestChangePassword_Fail_WrongOldPassword(t *testing.T) {
	// Setup
	mockUserRepo := new(mocks.UserRepositoryMock)

	hashedPassword, _ := bcrypt.GenerateFromPassword([]byte("oldpassword123"), bcrypt.DefaultCost)

	existingUser := &domain.User{
		ID:       1,
		NIP:      "198106152014102004",
		Nama:     "Iis Yuniawardani, S.IP",
		Password: string(hashedPassword),
		Role:     "lurah",
	}

	// Mock: FindByID mengembalikan user yang ada
	mockUserRepo.On("FindByID", uint(1)).Return(existingUser, nil)

	// Buat service
	userSvc := NewUserService(mockUserRepo, nil)

	// Execute: kirim old password yang salah
	req := ChangePasswordRequest{
		OldPassword: "wrongoldpassword",
		NewPassword: "newpassword456",
	}
	err := userSvc.ChangePassword(1, req)

	// Assert
	assert.Error(t, err)
	assert.Equal(t, "password lama tidak sesuai", err.Error())
	mockUserRepo.AssertExpectations(t)
	// UpdatePassword TIDAK boleh dipanggil karena old password salah
	mockUserRepo.AssertNotCalled(t, "UpdatePassword")
}

func TestChangePassword_Fail_EmptyOldPassword(t *testing.T) {
	// Setup
	mockUserRepo := new(mocks.UserRepositoryMock)
	userSvc := NewUserService(mockUserRepo, nil)

	// Execute: old password kosong
	req := ChangePasswordRequest{
		OldPassword: "",
		NewPassword: "newpassword456",
	}
	err := userSvc.ChangePassword(1, req)

	// Assert
	assert.Error(t, err)
	assert.Equal(t, "password lama wajib diisi", err.Error())
}

func TestChangePassword_Fail_NewPasswordTooShort(t *testing.T) {
	// Setup
	mockUserRepo := new(mocks.UserRepositoryMock)
	userSvc := NewUserService(mockUserRepo, nil)

	// Execute: password baru kurang dari 8 karakter
	req := ChangePasswordRequest{
		OldPassword: "oldpassword123",
		NewPassword: "short",
	}
	err := userSvc.ChangePassword(1, req)

	// Assert
	assert.Error(t, err)
	assert.Equal(t, "password baru minimal 8 karakter", err.Error())
}

func TestChangePassword_Fail_SameAsOldPassword(t *testing.T) {
	// Setup
	mockUserRepo := new(mocks.UserRepositoryMock)

	hashedPassword, _ := bcrypt.GenerateFromPassword([]byte("samepassword123"), bcrypt.DefaultCost)

	existingUser := &domain.User{
		ID:       1,
		Password: string(hashedPassword),
	}

	mockUserRepo.On("FindByID", uint(1)).Return(existingUser, nil)
	userSvc := NewUserService(mockUserRepo, nil)

	// Execute: password baru sama dengan password lama
	req := ChangePasswordRequest{
		OldPassword: "samepassword123",
		NewPassword: "samepassword123",
	}
	err := userSvc.ChangePassword(1, req)

	// Assert
	assert.Error(t, err)
	assert.Equal(t, "password baru tidak boleh sama dengan password lama", err.Error())
}

// ============================================================
// Test DeleteUser (UserService)
// ============================================================

func TestDeleteUser_Success(t *testing.T) {
	// Setup
	mockUserRepo := new(mocks.UserRepositoryMock)
	userSvc := NewUserService(mockUserRepo, nil)

	existingUser := &domain.User{ID: 1, NIP: "123", Role: "staf"}
	mockUserRepo.On("FindByID", uint(1)).Return(existingUser, nil)

	// Mock returning related file paths
	filePaths := []string{"uploads/photos/test.jpg", "uploads/reports/doc.pdf"}
	mockUserRepo.On("DeleteWithCleanup", uint(1)).Return(filePaths, nil)

	// Execute
	err := userSvc.DeleteUser(1, "admin")

	// Assert
	assert.NoError(t, err)
	mockUserRepo.AssertExpectations(t)
}

func TestDeleteUser_Fail_SecretaryCannotDeleteLurah(t *testing.T) {
	// Setup
	mockUserRepo := new(mocks.UserRepositoryMock)
	userSvc := NewUserService(mockUserRepo, nil)

	lurahUser := &domain.User{ID: 1, NIP: "123", Role: "lurah"}
	mockUserRepo.On("FindByID", uint(1)).Return(lurahUser, nil)

	// Execute (Secretary trying to delete Lurah)
	err := userSvc.DeleteUser(1, "sekertaris")

	// Assert
	assert.Error(t, err)
	mockUserRepo.AssertNotCalled(t, "DeleteWithCleanup")
}

func TestDeleteUser_Fail_UserNotFound(t *testing.T) {
	// Setup
	mockUserRepo := new(mocks.UserRepositoryMock)
	userSvc := NewUserService(mockUserRepo, nil)

	mockUserRepo.On("FindByID", uint(1)).Return(nil, errors.New("not found"))

	// Execute
	err := userSvc.DeleteUser(1, "admin")

	// Assert
	assert.Error(t, err)
	mockUserRepo.AssertNotCalled(t, "DeleteWithCleanup")
}

func TestGetUserByID_LurahDynamicSupervisor(t *testing.T) {
	mockUserRepo := new(mocks.UserRepositoryMock)
	mockSupervisorRepo := new(mocks.SupervisorRepositoryMock)

	lurahUser := &domain.User{ID: 1, Nama: "Iis Yuniawardani", Role: "lurah"}
	mockUserRepo.On("FindByID", uint(1)).Return(lurahUser, nil)

	mockSupervisorRepo.On("GetSupervisor").Return(&domain.LurahSupervisor{
		Nama: "Drs. H. Camat Sukajadi",
		NIP:  "196501011990031001",
	}, nil)

	userSvc := NewUserService(mockUserRepo, mockSupervisorRepo)

	res, err := userSvc.GetUserByID(1)

	assert.NoError(t, err)
	assert.NotNil(t, res)
	assert.NotNil(t, res.Supervisor)
	assert.Equal(t, "Drs. H. Camat Sukajadi", res.Supervisor.Nama)
	assert.Equal(t, "196501011990031001", res.Supervisor.NIP)
	mockUserRepo.AssertExpectations(t)
	mockSupervisorRepo.AssertExpectations(t)
}

func TestReassignSupervisor(t *testing.T) {
	t.Run("Success - bulk reassign from old supervisor to new sekertaris", func(t *testing.T) {
		mockUserRepo := new(mocks.UserRepositoryMock)
		mockSupervisorRepo := new(mocks.SupervisorRepositoryMock)

		newSup := &domain.User{ID: 10, Nama: "Sekertaris Baru", Role: "sekertaris"}
		mockUserRepo.On("FindByID", uint(10)).Return(newSup, nil)
		mockUserRepo.On("ReassignSupervisor", uint(5), uint(10), []uint(nil)).Return(int64(4), nil)

		userSvc := NewUserService(mockUserRepo, mockSupervisorRepo)
		affected, err := userSvc.ReassignSupervisor(ReassignSupervisorRequest{
			FromSupervisorID: 5,
			ToSupervisorID:   10,
		})

		assert.NoError(t, err)
		assert.Equal(t, int64(4), affected)
		mockUserRepo.AssertExpectations(t)
	})

	t.Run("Fail - target supervisor is staf", func(t *testing.T) {
		mockUserRepo := new(mocks.UserRepositoryMock)
		mockSupervisorRepo := new(mocks.SupervisorRepositoryMock)

		stafUser := &domain.User{ID: 10, Nama: "Staf Biasa", Role: "staf"}
		mockUserRepo.On("FindByID", uint(10)).Return(stafUser, nil)

		userSvc := NewUserService(mockUserRepo, mockSupervisorRepo)
		affected, err := userSvc.ReassignSupervisor(ReassignSupervisorRequest{
			FromSupervisorID: 5,
			ToSupervisorID:   10,
		})

		assert.Error(t, err)
		assert.Equal(t, int64(0), affected)
		assert.Equal(t, "user tujuan bukan pejabat/atasan", err.Error())
		mockUserRepo.AssertNotCalled(t, "ReassignSupervisor")
	})

	t.Run("Fail - missing source and user_ids", func(t *testing.T) {
		mockUserRepo := new(mocks.UserRepositoryMock)
		mockSupervisorRepo := new(mocks.SupervisorRepositoryMock)

		userSvc := NewUserService(mockUserRepo, mockSupervisorRepo)
		_, err := userSvc.ReassignSupervisor(ReassignSupervisorRequest{
			ToSupervisorID: 10,
		})

		assert.Error(t, err)
		assert.Equal(t, "from_supervisor_id atau user_ids wajib diisi", err.Error())
	})
}

func TestUpdateUser_AutoReassignSekertaris(t *testing.T) {
	t.Run("Auto-reassign subordinates when user promoted to sekertaris", func(t *testing.T) {
		mockUserRepo := new(mocks.UserRepositoryMock)
		mockSupervisorRepo := new(mocks.SupervisorRepositoryMock)

		targetUser := &domain.User{ID: 10, NIP: "123", Nama: "Budi", Role: "staf"}
		oldSekertaris := domain.User{ID: 5, NIP: "456", Nama: "Siti", Role: "sekertaris"}
		updatedUser := &domain.User{ID: 10, NIP: "123", Nama: "Budi", Role: "sekertaris"}

		mockUserRepo.On("FindByID", uint(10)).Return(targetUser, nil).Once()
		mockUserRepo.On("Update", mock.MatchedBy(func(u *domain.User) bool {
			return u.ID == 10 && u.Role == "sekertaris"
		})).Return(nil).Once()
		mockUserRepo.On("FindByRoles", []string{"sekertaris", "sekretaris", "Sekertaris", "Sekretaris"}).
			Return([]domain.User{oldSekertaris, *updatedUser}, nil).Once()
		mockUserRepo.On("ReassignSupervisor", uint(5), uint(10), []uint(nil)).Return(int64(3), nil).Once()
		mockUserRepo.On("FindByRoles", []string{"staf", "Staf"}).
			Return([]domain.User{{ID: 11, Role: "staf", SupervisorID: nil}}, nil).Once()
		mockUserRepo.On("ReassignSupervisor", uint(0), uint(10), []uint{11}).Return(int64(1), nil).Once()
		mockUserRepo.On("FindByID", uint(10)).Return(updatedUser, nil).Once()

		userSvc := NewUserService(mockUserRepo, mockSupervisorRepo)
		res, err := userSvc.UpdateUser(10, UpdateUserRequest{Role: "sekertaris"}, "lurah")

		assert.NoError(t, err)
		assert.Equal(t, "sekertaris", res.Role)
		mockUserRepo.AssertExpectations(t)
	})

	t.Run("Explicit reassign_from_supervisor_id on UpdateUser", func(t *testing.T) {
		mockUserRepo := new(mocks.UserRepositoryMock)
		mockSupervisorRepo := new(mocks.SupervisorRepositoryMock)

		fromID := uint(5)
		targetUser := &domain.User{ID: 10, NIP: "123", Nama: "Budi", Role: "staf"}
		updatedUser := &domain.User{ID: 10, NIP: "123", Nama: "Budi", Role: "sekertaris"}

		mockUserRepo.On("FindByID", uint(10)).Return(targetUser, nil).Once()
		mockUserRepo.On("Update", mock.AnythingOfType("*domain.User")).Return(nil).Once()
		mockUserRepo.On("ReassignSupervisor", uint(5), uint(10), []uint(nil)).Return(int64(2), nil).Once()
		mockUserRepo.On("FindByID", uint(10)).Return(updatedUser, nil).Once()

		userSvc := NewUserService(mockUserRepo, mockSupervisorRepo)
		res, err := userSvc.UpdateUser(10, UpdateUserRequest{
			Role:                     "sekertaris",
			ReassignFromSupervisorID: &fromID,
		}, "lurah")

		assert.NoError(t, err)
		assert.Equal(t, "sekertaris", res.Role)
		mockUserRepo.AssertExpectations(t)
	})

	t.Run("Auto-reassign subordinates when creating new sekertaris", func(t *testing.T) {
		mockUserRepo := new(mocks.UserRepositoryMock)
		mockSupervisorRepo := new(mocks.SupervisorRepositoryMock)

		oldSekertaris := domain.User{ID: 5, NIP: "456", Nama: "Siti", Role: "sekertaris"}

		mockUserRepo.On("FindByNIP", "789").Return(nil, errors.New("not found")).Once()
		mockUserRepo.On("Create", mock.AnythingOfType("*domain.User")).Run(func(args mock.Arguments) {
			u := args.Get(0).(*domain.User)
			u.ID = 12
		}).Return(nil).Once()
		mockUserRepo.On("FindByRoles", []string{"sekertaris", "sekretaris", "Sekertaris", "Sekretaris"}).
			Return([]domain.User{oldSekertaris}, nil).Once()
		mockUserRepo.On("ReassignSupervisor", uint(5), uint(12), []uint(nil)).Return(int64(2), nil).Once()
		mockUserRepo.On("FindByRoles", []string{"staf", "Staf"}).
			Return([]domain.User{{ID: 13, Role: "staf", SupervisorID: nil}}, nil).Once()
		mockUserRepo.On("ReassignSupervisor", uint(0), uint(12), []uint{13}).Return(int64(1), nil).Once()
		mockUserRepo.On("FindByID", uint(12)).Return(&domain.User{ID: 12, NIP: "789", Nama: "Sekretaris Baru", Role: "sekertaris"}, nil).Once()

		userSvc := NewUserService(mockUserRepo, mockSupervisorRepo)
		res, err := userSvc.CreateUser(CreateUserRequest{
			NIP:      "789",
			Nama:     "Sekretaris Baru",
			Password: "password123",
			Role:     "sekertaris",
		})

		assert.NoError(t, err)
		assert.Equal(t, uint(12), res.ID)
		mockUserRepo.AssertExpectations(t)
	})
}

