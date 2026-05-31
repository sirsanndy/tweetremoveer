package twitter

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"time"

	"go.uber.org/zap"

	"tweet-archive/internal/infra/logger"
	"tweet-archive/internal/usecase"
)

const twitterAPIBase = "https://api.twitter.com/2"

type APIError struct {
	Title  string `json:"title"`
	Detail string `json:"detail"`
	Status int    `json:"status"`
	Type   string `json:"type"`
}

func (e *APIError) Error() string {
	return fmt.Sprintf("twitter API %d (%s): %s", e.Status, e.Title, e.Detail)
}

type Client struct {
	httpClient        *http.Client
	consumerKey       string
	consumerSecret    string
	accessToken       string
	accessTokenSecret string
	logger            *zap.Logger
}

func NewClient(creds *usecase.TwitterCredentials, log *zap.Logger) *Client {
	return &Client{
		httpClient:        &http.Client{Timeout: 30 * time.Second},
		consumerKey:       creds.APIKey,
		consumerSecret:    creds.APISecret,
		accessToken:       creds.AccessToken,
		accessTokenSecret: creds.AccessTokenSecret,
		logger:            log,
	}
}

func (c *Client) DeleteTweet(ctx context.Context, tweetID string) error {
	log := logger.WithTrace(ctx, c.logger)
	rawURL := fmt.Sprintf("%s/tweets/%s", twitterAPIBase, tweetID)

	log.Info("twitter API: DELETE tweet",
		zap.String("tweet_id", tweetID),
		zap.String("url", rawURL),
	)

	req, err := http.NewRequestWithContext(ctx, http.MethodDelete, rawURL, nil)
	if err != nil {
		return fmt.Errorf("create DELETE request for tweet %s: %w", tweetID, err)
	}
	req.Header.Set("Content-Type", "application/json")

	if err := setOAuthHeader(req, c.consumerKey, c.consumerSecret, c.accessToken, c.accessTokenSecret); err != nil {
		return fmt.Errorf("sign request: %w", err)
	}

	resp, err := c.httpClient.Do(req)
	if err != nil {
		log.Error("twitter API: HTTP request failed",
			zap.String("tweet_id", tweetID),
			zap.Error(err),
		)
		return fmt.Errorf("http DELETE for tweet %s: %w", tweetID, err)
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return fmt.Errorf("read response body: %w", err)
	}

	log.Info("twitter API: response received",
		zap.String("tweet_id", tweetID),
		zap.Int("http_status", resp.StatusCode),
	)

	if resp.StatusCode == http.StatusOK || resp.StatusCode == http.StatusNoContent {
		log.Info("twitter API: tweet deleted successfully", zap.String("tweet_id", tweetID))
		return nil
	}

	var apiErr APIError
	if jsonErr := json.Unmarshal(body, &apiErr); jsonErr == nil && apiErr.Title != "" {
		apiErr.Status = resp.StatusCode
		log.Error("twitter API: delete rejected",
			zap.String("tweet_id", tweetID),
			zap.Int("http_status", resp.StatusCode),
			zap.String("api_title", apiErr.Title),
			zap.String("api_detail", apiErr.Detail),
		)
		return &apiErr
	}

	log.Error("twitter API: non-JSON error response",
		zap.String("tweet_id", tweetID),
		zap.Int("http_status", resp.StatusCode),
		zap.String("body", string(body)),
	)
	return fmt.Errorf("twitter API returned HTTP %d: %s", resp.StatusCode, string(body))
}

var _ usecase.TwitterClient = (*Client)(nil)
