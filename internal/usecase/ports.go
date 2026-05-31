package usecase

import (
	"context"
	"tweet-archive/internal/entity"
)

type TweetRepository interface {
	Save(ctx context.Context, tweets []*entity.Tweet) error
	GetByDate(ctx context.Context, date string) ([]*entity.Tweet, error)
	SearchByText(ctx context.Context, substring string) ([]*entity.Tweet, error)
	GetByYearRange(ctx context.Context, fromYear, toYear int) ([]*entity.Tweet, error)
	GetByID(ctx context.Context, tweetID string) (*entity.Tweet, error)
	UpdateDeletedFlag(ctx context.Context, tweetID string) error
}

type AuditRepository interface {
	Insert(ctx context.Context, log *entity.AuditLog) error
}

type MessageBroker interface {
	Publish(ctx context.Context, channel, payload string) error
	Subscribe(ctx context.Context, channel string) (<-chan string, error)
	Close() error
}

type TwitterClient interface {
	DeleteTweet(ctx context.Context, tweetID string) error
}

type VaultLoader interface {
	LoadCredentials(ctx context.Context) (*TwitterCredentials, error)
}

type ArchiveLoader interface {
	Load(ctx context.Context, path string) ([]*entity.Tweet, error)
}

type TwitterCredentials struct {
	APIKey            string
	APISecret         string
	AccessToken       string
	AccessTokenSecret string
}
