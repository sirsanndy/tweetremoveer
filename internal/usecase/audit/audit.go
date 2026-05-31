package audit

import (
	"context"
	"fmt"
	"time"

	"github.com/google/uuid"
	"go.uber.org/zap"

	"tweet-archive/internal/entity"
	"tweet-archive/internal/infra/logger"
	"tweet-archive/internal/usecase"
)

type AuditUseCase struct {
	auditRepo usecase.AuditRepository
	logger    *zap.Logger
}

func NewAuditUseCase(auditRepo usecase.AuditRepository, log *zap.Logger) *AuditUseCase {
	return &AuditUseCase{auditRepo: auditRepo, logger: log}
}

func (uc *AuditUseCase) LogError(ctx context.Context, tweetID, action, errorCode, errorMessage string) error {
	log := logger.WithTrace(ctx, uc.logger)
	log.Info("AuditUseCase.LogError started",
		zap.String("tweet_id", tweetID),
		zap.String("action", action),
		zap.String("error_code", errorCode),
	)

	entry := &entity.AuditLog{
		ID:           uuid.New().String(),
		TweetID:      tweetID,
		CreatedDate:  time.Now().UTC(),
		Action:       action,
		ErrorCode:    errorCode,
		ErrorMessage: errorMessage,
	}

	if err := uc.auditRepo.Insert(ctx, entry); err != nil {
		log.Error("AuditUseCase.LogError insert failed",
			zap.String("tweet_id", tweetID),
			zap.Error(err),
		)
		return fmt.Errorf("insert audit log: %w", err)
	}

	log.Info("AuditUseCase.LogError finished",
		zap.String("tweet_id", tweetID),
		zap.String("audit_id", entry.ID),
	)
	return nil
}
