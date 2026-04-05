package relay

import (
	"encoding/json"
	"log"
	"net/http"
	"time"

	"github.com/example/aall-api/server/internal/middleware"
	"github.com/example/aall-api/server/internal/model"
	"github.com/example/aall-api/server/internal/modules/relay/dto"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"gorm.io/gorm"
)

const maxRequestBodySize = 10 * 1024 * 1024 // 10MB

type Handler struct {
	db       *gorm.DB
	executor Executor
}

func NewHandler(db *gorm.DB, executor Executor) *Handler {
	return &Handler{db: db, executor: executor}
}

func (h *Handler) ChatCompletions(c *gin.Context) {
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, maxRequestBodySize)

	var openaiReq dto.OpenAIChatRequest
	if err := c.ShouldBindJSON(&openaiReq); err != nil {
		writeRelayError(c, &RelayError{
			StatusCode: 400,
			Type:       "invalid_request_error",
			Code:       "invalid_body",
			Message:    "request body is invalid: " + err.Error(),
		})
		return
	}

	if openaiReq.Stream {
		writeRelayError(c, &RelayError{
			StatusCode: 400,
			Type:       "invalid_request_error",
			Code:       "streaming_not_supported",
			Message:    "streaming is not supported yet",
		})
		return
	}

	if openaiReq.Model == "" {
		writeRelayError(c, &RelayError{
			StatusCode: 400,
			Type:       "invalid_request_error",
			Code:       "model_required",
			Message:    "model field is required",
		})
		return
	}

	chatReq := toChatRequest(&openaiReq)

	chatResp, err := h.executor.Execute(c.Request.Context(), chatReq)
	if err != nil {
		if re, ok := err.(*RelayError); ok {
			writeRelayError(c, re)
		} else {
			writeRelayError(c, &RelayError{
				StatusCode: 500,
				Type:       "server_error",
				Code:       "internal_error",
				Message:    "internal server error",
			})
		}
		return
	}

	// Update last_used_at
	if tokenID, ok := middleware.CurrentAccessTokenID(c); ok && h.db != nil {
		now := time.Now()
		if err := h.db.Model(&model.AccessToken{}).Where("id = ?", tokenID).Update("last_used_at", &now).Error; err != nil {
			log.Printf("[relay] failed to update last_used_at for token %d: %v", tokenID, err)
		}
	}

	responseID := chatResp.ID
	if responseID == "" {
		responseID = "chatcmpl-" + uuid.NewString()
	}

	c.JSON(http.StatusOK, dto.OpenAIChatResponse{
		ID:      responseID,
		Object:  "chat.completion",
		Created: time.Now().Unix(),
		Model:   chatResp.Model,
		Choices: []dto.OpenAIChoice{
			{
				Index: 0,
				Message: dto.OpenAIRespMessage{
					Role:    "assistant",
					Content: chatResp.Content,
				},
				FinishReason: chatResp.FinishReason,
			},
		},
		Usage: dto.OpenAIUsage{
			PromptTokens:     chatResp.PromptTokens,
			CompletionTokens: chatResp.CompletionTokens,
			TotalTokens:      chatResp.TotalTokens,
		},
	})
}

func writeRelayError(c *gin.Context, err *RelayError) {
	c.AbortWithStatusJSON(err.StatusCode, dto.OpenAIErrorResponse{
		Error: dto.OpenAIErrorDetail{
			Message: err.Message,
			Type:    err.Type,
			Code:    err.Code,
		},
	})
}

func toChatRequest(req *dto.OpenAIChatRequest) *ChatRequest {
	messages := make([]Message, len(req.Messages))
	for i, m := range req.Messages {
		messages[i] = Message{
			Role:    m.Role,
			Content: m.Content,
		}
	}

	var stop []string
	if req.Stop != nil {
		// Try as string
		var s string
		if err := json.Unmarshal(req.Stop, &s); err == nil {
			stop = []string{s}
		} else {
			// Try as []string
			_ = json.Unmarshal(req.Stop, &stop)
		}
	}

	return &ChatRequest{
		Model:       req.Model,
		Messages:    messages,
		MaxTokens:   req.MaxTokens,
		Temperature: req.Temperature,
		TopP:        req.TopP,
		Stop:        stop,
	}
}
