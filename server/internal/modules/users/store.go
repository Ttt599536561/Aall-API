package users

import (
	"errors"
	"fmt"

	"github.com/example/aall-api/server/internal/model"
	"github.com/shopspring/decimal"
	"gorm.io/gorm"
)

// GormUserAdminStore implements UserAdminStore using GORM.
type GormUserAdminStore struct {
	db *gorm.DB
}

func NewGormUserAdminStore(db *gorm.DB) *GormUserAdminStore {
	return &GormUserAdminStore{db: db}
}

func (s *GormUserAdminStore) ListUsers(page, perPage int) ([]model.User, int64, error) {
	var total int64
	if err := s.db.Model(&model.User{}).Count(&total).Error; err != nil {
		return nil, 0, err
	}

	var users []model.User
	offset := (page - 1) * perPage
	if err := s.db.Order("created_at desc").Offset(offset).Limit(perPage).Find(&users).Error; err != nil {
		return nil, 0, err
	}

	return users, total, nil
}

func (s *GormUserAdminStore) FindUserByID(id uint) (*model.User, error) {
	var user model.User
	if err := s.db.First(&user, id).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, fmt.Errorf("user not found")
		}
		return nil, err
	}
	return &user, nil
}

func (s *GormUserAdminStore) UpdateUser(user *model.User) error {
	return s.db.Save(user).Error
}

func (s *GormUserAdminStore) DeleteUser(id uint) error {
	return s.db.Delete(&model.User{}, id).Error
}

func (s *GormUserAdminStore) TopUpBalance(userID uint, amount decimal.Decimal, description string, operatorID uint) error {
	return s.db.Transaction(func(tx *gorm.DB) error {
		// Atomic balance update
		if err := tx.Model(&model.User{}).Where("id = ?", userID).
			Update("balance", gorm.Expr("balance + ?", amount)).Error; err != nil {
			return err
		}

		// Record ledger entry
		ledger := model.BalanceLedger{
			UserID:      userID,
			Amount:      amount,
			Type:        "admin_topup",
			Description: description,
			OperatorID:  &operatorID,
		}
		return tx.Create(&ledger).Error
	})
}
