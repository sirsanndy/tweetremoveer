package entity

import "time"

type AuditLog struct {
	ID           string    `json:"id"`
	TweetID      string    `json:"tweet_id"`
	CreatedDate  time.Time `json:"created_date"`
	Action       string    `json:"action"`
	ErrorCode    string    `json:"error_code,omitempty"`
	ErrorMessage string    `json:"error_message,omitempty"`
}

const (
	ActionDelete            = "DELETE_TWEET"
	ActionUpdateDeletedFlag = "UPDATE_DELETED_FLAG"
)
