package deletion

import (
	"context"
	"encoding/json"
	"fmt"
	"sync"
	"time"

	"go.uber.org/zap"

	"tweet-archive/internal/entity"
	"tweet-archive/internal/infra/logger"
	"tweet-archive/internal/usecase"
)

const (
	ChannelDelete  = "tweet:delete"
	ChannelUpdate  = "tweet:update"
	defaultTimeout = 5 * time.Minute
)

type DeleteEvent struct {
	TweetID string `json:"tweet_id"`
}

type UpdateEvent struct {
	TweetID string `json:"tweet_id"`
}

type DeletionResult struct {
	TweetID string
	Err     error
}

type DeleteTweetsUseCase struct {
	tweetRepo usecase.TweetRepository
	auditRepo usecase.AuditRepository
	broker    usecase.MessageBroker
	twitter   usecase.TwitterClient
	logger    *zap.Logger
}

func NewDeleteTweetsUseCase(
	tweetRepo usecase.TweetRepository,
	auditRepo usecase.AuditRepository,
	broker usecase.MessageBroker,
	twitter usecase.TwitterClient,
	log *zap.Logger,
) *DeleteTweetsUseCase {
	return &DeleteTweetsUseCase{
		tweetRepo: tweetRepo,
		auditRepo: auditRepo,
		broker:    broker,
		twitter:   twitter,
		logger:    log,
	}
}

func (uc *DeleteTweetsUseCase) Execute(ctx context.Context, tweetIDs []string) ([]DeletionResult, error) {
	log := logger.WithTrace(ctx, uc.logger)
	log.Info("DeleteTweetsUseCase.Execute started", zap.Strings("tweet_ids", tweetIDs))

	tweets, err := uc.fetchValidTweets(ctx, tweetIDs, log)
	if err != nil {
		return nil, err
	}
	if len(tweets) == 0 {
		log.Info("no eligible tweets to delete")
		return nil, nil
	}

	workerCtx, cancel := context.WithTimeout(ctx, defaultTimeout)
	defer cancel()

	var (
		wg        sync.WaitGroup
		results   []DeletionResult
		resultsMu sync.Mutex
	)
	wg.Add(len(tweets))

	addResult := func(tweetID string, err error) {
		resultsMu.Lock()
		results = append(results, DeletionResult{TweetID: tweetID, Err: err})
		resultsMu.Unlock()
	}

	log.Info("subscribing to update channel", zap.String("channel", ChannelUpdate))
	updateCh, err := uc.broker.Subscribe(workerCtx, ChannelUpdate)
	if err != nil {
		return nil, fmt.Errorf("subscribe to %q: %w", ChannelUpdate, err)
	}
	log.Info("subscribed to update channel", zap.String("channel", ChannelUpdate))

	log.Info("subscribing to delete channel", zap.String("channel", ChannelDelete))
	deleteCh, err := uc.broker.Subscribe(workerCtx, ChannelDelete)
	if err != nil {
		return nil, fmt.Errorf("subscribe to %q: %w", ChannelDelete, err)
	}
	log.Info("subscribed to delete channel", zap.String("channel", ChannelDelete))

	go uc.runUpdateSubscriber(workerCtx, updateCh, &wg, addResult, log)
	go uc.runDeleteSubscriber(workerCtx, deleteCh, &wg, addResult, log)

	for _, t := range tweets {
		if err := uc.publishDeleteEvent(workerCtx, t.TweetID, log); err != nil {
			return nil, fmt.Errorf("publish delete event for tweet %q: %w", t.TweetID, err)
		}
	}

	done := make(chan struct{})
	go func() { wg.Wait(); close(done) }()

	select {
	case <-done:
		log.Info("DeleteTweetsUseCase.Execute finished",
			zap.Int("total", len(tweets)),
		)
	case <-workerCtx.Done():
		return results, fmt.Errorf("deletion workflow timed out after %s", defaultTimeout)
	}

	return results, nil
}

func (uc *DeleteTweetsUseCase) fetchValidTweets(ctx context.Context, tweetIDs []string, log *zap.Logger) ([]*entity.Tweet, error) {
	var tweets []*entity.Tweet
	for _, id := range tweetIDs {
		log.Info("retrieving tweet from database", zap.String("tweet_id", id))
		t, err := uc.tweetRepo.GetByID(ctx, id)
		if err != nil {
			return nil, fmt.Errorf("get tweet %q: %w", id, err)
		}
		if t == nil {
			log.Warn("tweet not found in database, skipping", zap.String("tweet_id", id))
			continue
		}
		if t.DeletedFlag {
			log.Warn("tweet already deleted, skipping", zap.String("tweet_id", id))
			continue
		}
		log.Info("tweet retrieved and eligible for deletion", zap.String("tweet_id", id))
		tweets = append(tweets, t)
	}
	return tweets, nil
}

func (uc *DeleteTweetsUseCase) publishDeleteEvent(ctx context.Context, tweetID string, log *zap.Logger) error {
	payload, err := json.Marshal(DeleteEvent{TweetID: tweetID})
	if err != nil {
		return fmt.Errorf("marshal delete event: %w", err)
	}
	log.Info("publishing delete event",
		zap.String("tweet_id", tweetID),
		zap.String("channel", ChannelDelete),
	)
	if err := uc.broker.Publish(ctx, ChannelDelete, string(payload)); err != nil {
		return fmt.Errorf("broker publish: %w", err)
	}
	log.Info("delete event published",
		zap.String("tweet_id", tweetID),
		zap.String("channel", ChannelDelete),
	)
	return nil
}

func (uc *DeleteTweetsUseCase) runDeleteSubscriber(ctx context.Context, ch <-chan string, wg *sync.WaitGroup, addResult func(string, error), log *zap.Logger) {
	log.Info("delete event subscriber running", zap.String("channel", ChannelDelete))
	for {
		select {
		case payload, ok := <-ch:
			if !ok {
				return
			}
			var event DeleteEvent
			if err := json.Unmarshal([]byte(payload), &event); err != nil {
				log.Error("unmarshal delete event failed", zap.Error(err))
				addResult("", fmt.Errorf("unmarshal delete event: %w", err))
				wg.Done()
				continue
			}
			uc.handleDeleteEvent(ctx, event, wg, addResult, log)
		case <-ctx.Done():
			return
		}
	}
}

func (uc *DeleteTweetsUseCase) handleDeleteEvent(ctx context.Context, event DeleteEvent, wg *sync.WaitGroup, addResult func(string, error), log *zap.Logger) {
	log.Info("deleting tweet via Twitter API", zap.String("tweet_id", event.TweetID))

	if err := uc.twitter.DeleteTweet(ctx, event.TweetID); err != nil {
		log.Error("Twitter API delete failed",
			zap.String("tweet_id", event.TweetID),
			zap.Error(err),
		)
		uc.insertAuditLog(ctx, event.TweetID, entity.ActionDelete, err)
		addResult(event.TweetID, err)
		wg.Done()
		return
	}

	log.Info("tweet deleted via Twitter API", zap.String("tweet_id", event.TweetID))

	payload, err := json.Marshal(UpdateEvent{TweetID: event.TweetID})
	if err != nil {
		log.Error("marshal update event failed", zap.Error(err))
		addResult(event.TweetID, err)
		wg.Done()
		return
	}

	log.Info("publishing update event",
		zap.String("tweet_id", event.TweetID),
		zap.String("channel", ChannelUpdate),
	)
	if err := uc.broker.Publish(ctx, ChannelUpdate, string(payload)); err != nil {
		log.Error("publish update event failed",
			zap.String("tweet_id", event.TweetID),
			zap.Error(err),
		)
		addResult(event.TweetID, err)
		wg.Done()
	}
}

func (uc *DeleteTweetsUseCase) runUpdateSubscriber(ctx context.Context, ch <-chan string, wg *sync.WaitGroup, addResult func(string, error), log *zap.Logger) {
	log.Info("update event subscriber running", zap.String("channel", ChannelUpdate))
	for {
		select {
		case payload, ok := <-ch:
			if !ok {
				return
			}
			var event UpdateEvent
			if err := json.Unmarshal([]byte(payload), &event); err != nil {
				log.Error("unmarshal update event failed", zap.Error(err))
				addResult("", fmt.Errorf("unmarshal update event: %w", err))
				wg.Done()
				continue
			}
			uc.handleUpdateEvent(ctx, event, wg, addResult, log)
		case <-ctx.Done():
			return
		}
	}
}

func (uc *DeleteTweetsUseCase) handleUpdateEvent(ctx context.Context, event UpdateEvent, wg *sync.WaitGroup, addResult func(string, error), log *zap.Logger) {
	defer wg.Done()

	log.Info("updating deleted_flag in database", zap.String("tweet_id", event.TweetID))

	if err := uc.tweetRepo.UpdateDeletedFlag(ctx, event.TweetID); err != nil {
		log.Error("UpdateDeletedFlag failed",
			zap.String("tweet_id", event.TweetID),
			zap.Error(err),
		)
		uc.insertAuditLog(ctx, event.TweetID, entity.ActionUpdateDeletedFlag, err)
		addResult(event.TweetID, err)
		return
	}

	log.Info("deleted_flag updated successfully", zap.String("tweet_id", event.TweetID))
	addResult(event.TweetID, nil)
}

func (uc *DeleteTweetsUseCase) insertAuditLog(ctx context.Context, tweetID, action string, originalErr error) {
	log := logger.WithTrace(ctx, uc.logger)
	entry := &entity.AuditLog{
		TweetID:      tweetID,
		CreatedDate:  time.Now().UTC(),
		Action:       action,
		ErrorCode:    "TWITTER_API_ERROR",
		ErrorMessage: originalErr.Error(),
	}
	if err := uc.auditRepo.Insert(ctx, entry); err != nil {
		log.Error("failed to insert audit log",
			zap.String("tweet_id", tweetID),
			zap.Error(err),
		)
	} else {
		log.Info("audit log inserted",
			zap.String("tweet_id", tweetID),
			zap.String("action", action),
		)
	}
}
