package broker

import (
	"context"
	"fmt"

	"github.com/redis/go-redis/v9"
	"go.uber.org/zap"

	"tweet-archive/internal/infra/logger"
	"tweet-archive/internal/usecase"
)

type ValkeyBroker struct {
	client *redis.Client
	logger *zap.Logger
}

func NewValkeyBroker(addr string, log *zap.Logger) (*ValkeyBroker, error) {
	client := redis.NewClient(&redis.Options{Addr: addr})
	if err := client.Ping(context.Background()).Err(); err != nil {
		return nil, fmt.Errorf("ping valkey at %q: %w", addr, err)
	}
	return &ValkeyBroker{client: client, logger: log}, nil
}

func (b *ValkeyBroker) Publish(ctx context.Context, channel, payload string) error {
	log := logger.WithTrace(ctx, b.logger)
	log.Info("broker: publishing message",
		zap.String("channel", channel),
		zap.Int("payload_len", len(payload)),
	)
	if err := b.client.Publish(ctx, channel, payload).Err(); err != nil {
		log.Error("broker: publish failed", zap.String("channel", channel), zap.Error(err))
		return fmt.Errorf("publish to channel %q: %w", channel, err)
	}
	log.Info("broker: message published", zap.String("channel", channel))
	return nil
}

func (b *ValkeyBroker) Subscribe(ctx context.Context, channel string) (<-chan string, error) {
	log := logger.WithTrace(ctx, b.logger)
	log.Info("broker: subscribing to channel", zap.String("channel", channel))

	pubsub := b.client.Subscribe(ctx, channel)
	if _, err := pubsub.Receive(ctx); err != nil {
		pubsub.Close()
		return nil, fmt.Errorf("subscribe to channel %q: %w", channel, err)
	}
	log.Info("broker: subscribed to channel", zap.String("channel", channel))

	out := make(chan string, 256)
	go func() {
		defer close(out)
		msgCh := pubsub.Channel()
		for {
			select {
			case msg, ok := <-msgCh:
				if !ok {
					return
				}
				log.Info("broker: message received",
					zap.String("channel", channel),
					zap.Int("payload_len", len(msg.Payload)),
				)
				out <- msg.Payload
			case <-ctx.Done():
				_ = pubsub.Close()
				return
			}
		}
	}()
	return out, nil
}

func (b *ValkeyBroker) Close() error {
	return b.client.Close()
}

var _ usecase.MessageBroker = (*ValkeyBroker)(nil)
