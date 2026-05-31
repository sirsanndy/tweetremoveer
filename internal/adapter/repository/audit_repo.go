package repository

import (
	"context"
	"database/sql"
	"fmt"

	"github.com/google/uuid"

	"tweet-archive/internal/entity"
	"tweet-archive/internal/usecase"
)

type AuditRepo struct {
	db *sql.DB
}

func NewAuditRepo(db *sql.DB) *AuditRepo {
	return &AuditRepo{db: db}
}

func (r *AuditRepo) Insert(ctx context.Context, log *entity.AuditLog) error {
	if log.ID == "" {
		log.ID = uuid.New().String()
	}
	const query = `
		INSERT INTO audit_logs (id, tweet_id, created_date, action, error_code, error_message)
		VALUES                 ($1, $2,       $3,           $4,     $5,         $6)`

	if _, err := r.db.ExecContext(ctx, query,
		log.ID, log.TweetID, log.CreatedDate, log.Action,
		nullableStr(log.ErrorCode), nullableStr(log.ErrorMessage),
	); err != nil {
		return fmt.Errorf("insert audit log for tweet %q: %w", log.TweetID, err)
	}
	return nil
}

func nullableStr(s string) sql.NullString {
	return sql.NullString{String: s, Valid: s != ""}
}

var _ usecase.AuditRepository = (*AuditRepo)(nil)
