package relay

import (
	"strings"

	"github.com/example/aall-api/server/internal/model"
	"gorm.io/gorm"
)

// ModelResolver is the interface for resolving model names to channels.
type ModelResolver interface {
	Resolve(modelName string) ([]model.Channel, error)
}

type ModelRouter struct {
	db *gorm.DB
}

func NewModelRouter(db *gorm.DB) *ModelRouter {
	return &ModelRouter{db: db}
}

// Resolve returns all healthy channels that support the given model.
// Uses exact matching on comma-separated supported_models field.
func (r *ModelRouter) Resolve(modelName string) ([]model.Channel, error) {
	var allHealthy []model.Channel
	if err := r.db.Where("status = ?", model.ChannelStatusHealthy).Find(&allHealthy).Error; err != nil {
		return nil, &RelayError{
			StatusCode: 500,
			Type:       "server_error",
			Code:       "database_error",
			Message:    "internal error while resolving model",
		}
	}

	var matched []model.Channel
	for _, ch := range allHealthy {
		models := strings.Split(ch.SupportedModels, ",")
		for _, m := range models {
			if strings.TrimSpace(m) == modelName {
				matched = append(matched, ch)
				break
			}
		}
	}

	if len(matched) == 0 {
		return nil, &RelayError{
			StatusCode: 404,
			Type:       "invalid_request_error",
			Code:       "model_not_found",
			Message:    "model '" + modelName + "' is not available on any healthy channel",
		}
	}

	return matched, nil
}
