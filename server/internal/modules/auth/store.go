package auth

import (
	"errors"
	"strings"

	"github.com/example/aall-api/server/internal/model"
	"gorm.io/gorm"
)

// GormUserStore implements UserStore using GORM.
type GormUserStore struct {
	db *gorm.DB
}

func NewGormUserStore(db *gorm.DB) *GormUserStore {
	return &GormUserStore{db: db}
}

func (s *GormUserStore) FindByEmail(email string) (*model.User, error) {
	var user model.User
	if err := s.db.Where("email = ?", strings.ToLower(strings.TrimSpace(email))).First(&user).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrUserNotFound
		}
		return nil, err
	}
	return &user, nil
}

func (s *GormUserStore) FindByEmailUnscoped(email string) (*model.User, error) {
	var user model.User
	if err := s.db.Unscoped().Where("email = ?", strings.ToLower(strings.TrimSpace(email))).First(&user).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrUserNotFound
		}
		return nil, err
	}
	return &user, nil
}

func (s *GormUserStore) FindByID(id uint) (*model.User, error) {
	var user model.User
	if err := s.db.First(&user, id).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrUserNotFound
		}
		return nil, err
	}
	return &user, nil
}

func (s *GormUserStore) CreateUser(user *model.User) error {
	if err := s.db.Create(user).Error; err != nil {
		if strings.Contains(err.Error(), "duplicate") || strings.Contains(err.Error(), "UNIQUE") {
			return ErrEmailExists
		}
		return err
	}
	return nil
}

func (s *GormUserStore) UpdateUser(user *model.User) error {
	return s.db.Save(user).Error
}

// GormCodeStore implements CodeStore using GORM.
type GormCodeStore struct {
	db *gorm.DB
}

func NewGormCodeStore(db *gorm.DB) *GormCodeStore {
	return &GormCodeStore{db: db}
}

func (s *GormCodeStore) SaveCode(code *model.VerificationCode) error {
	return s.db.Create(code).Error
}

func (s *GormCodeStore) FindLatestCode(email, purpose string) (*model.VerificationCode, error) {
	var code model.VerificationCode
	if err := s.db.Where("email = ? AND purpose = ?", email, purpose).
		Order("created_at DESC").First(&code).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrCodeNotFound
		}
		return nil, err
	}
	return &code, nil
}

func (s *GormCodeStore) UpdateCode(code *model.VerificationCode) error {
	return s.db.Save(code).Error
}
