package channels

import (
	"github.com/example/aall-api/server/internal/model"
	"gorm.io/gorm"
)

// ChannelStore abstracts database operations for channels.
type ChannelStore interface {
	List(page, perPage int) ([]model.Channel, int64, error)
	FindByID(id uint) (*model.Channel, error)
	Create(channel *model.Channel) error
	Update(channel *model.Channel) error
	Delete(id uint) error
	ListAllActive() ([]model.Channel, error)
}

type GormChannelStore struct {
	db *gorm.DB
}

func NewGormChannelStore(db *gorm.DB) *GormChannelStore {
	return &GormChannelStore{db: db}
}

func (s *GormChannelStore) List(page, perPage int) ([]model.Channel, int64, error) {
	var channels []model.Channel
	var total int64

	if err := s.db.Model(&model.Channel{}).Count(&total).Error; err != nil {
		return nil, 0, err
	}

	offset := (page - 1) * perPage
	if err := s.db.Order("weight DESC, id ASC").Offset(offset).Limit(perPage).Find(&channels).Error; err != nil {
		return nil, 0, err
	}

	return channels, total, nil
}

func (s *GormChannelStore) FindByID(id uint) (*model.Channel, error) {
	var channel model.Channel
	if err := s.db.First(&channel, id).Error; err != nil {
		return nil, err
	}
	return &channel, nil
}

func (s *GormChannelStore) Create(channel *model.Channel) error {
	return s.db.Create(channel).Error
}

func (s *GormChannelStore) Update(channel *model.Channel) error {
	return s.db.Save(channel).Error
}

func (s *GormChannelStore) Delete(id uint) error {
	return s.db.Delete(&model.Channel{}, id).Error
}

func (s *GormChannelStore) ListAllActive() ([]model.Channel, error) {
	var channels []model.Channel
	if err := s.db.Where("status = ?", model.StatusActive).Find(&channels).Error; err != nil {
		return nil, err
	}
	return channels, nil
}
