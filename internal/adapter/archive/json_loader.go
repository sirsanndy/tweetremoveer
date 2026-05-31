package archive

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"
	"time"

	"tweet-archive/internal/entity"
)

const twitterDateLayout = "Mon Jan 02 15:04:05 -0700 2006"
const tweetJSPrefix = "window.YTD.tweets.part0 = "

type rawArchiveEntry struct {
	Tweet rawTweet `json:"tweet"`
}

type rawTweet struct {
	ID            string `json:"id"`
	IDStr         string `json:"id_str"`
	FullText      string `json:"full_text"`
	CreatedAt     string `json:"created_at"`
	Lang          string `json:"lang"`
	FavoriteCount string `json:"favorite_count"`
	RetweetCount  string `json:"retweet_count"`
}

type JSONLoader struct{}

func NewJSONLoader() *JSONLoader {
	return &JSONLoader{}
}

func (l *JSONLoader) Load(ctx context.Context, path string) ([]*entity.Tweet, error) {
	if strings.HasSuffix(strings.ToLower(path), ".zip") {
		return l.loadFromZip(path)
	}
	return l.loadFromFile(path)
}

func (l *JSONLoader) loadFromZip(path string) ([]*entity.Tweet, error) {
	r, err := zip.OpenReader(path)
	if err != nil {
		return nil, fmt.Errorf("open zip archive %q: %w", path, err)
	}
	defer r.Close()

	for _, f := range r.File {
		if f.Name == "data/tweet.js" || f.Name == "data/tweets.js" {
			rc, err := f.Open()
			if err != nil {
				return nil, fmt.Errorf("open %s inside zip: %w", f.Name, err)
			}
			defer rc.Close()
			data, err := io.ReadAll(rc)
			if err != nil {
				return nil, fmt.Errorf("read %s: %w", f.Name, err)
			}
			return l.parseRaw(data)
		}
	}
	return nil, fmt.Errorf("tweet.js not found in archive %q", path)
}

func (l *JSONLoader) loadFromFile(path string) ([]*entity.Tweet, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, fmt.Errorf("open file %q: %w", path, err)
	}
	defer f.Close()
	data, err := io.ReadAll(f)
	if err != nil {
		return nil, fmt.Errorf("read file %q: %w", path, err)
	}
	return l.parseRaw(data)
}

func (l *JSONLoader) parseRaw(data []byte) ([]*entity.Tweet, error) {
	trimmed := bytes.TrimSpace(data)
	if bytes.HasPrefix(trimmed, []byte(tweetJSPrefix)) {
		trimmed = trimmed[len(tweetJSPrefix):]
		trimmed = bytes.TrimRight(trimmed, ";\r\n ")
	}

	var entries []rawArchiveEntry
	if err := json.Unmarshal(trimmed, &entries); err != nil {
		return nil, fmt.Errorf("unmarshal tweet archive JSON: %w", err)
	}

	tweets := make([]*entity.Tweet, 0, len(entries))
	for i, e := range entries {
		t, err := l.mapEntry(e)
		if err != nil {
			return nil, fmt.Errorf("map tweet at index %d: %w", i, err)
		}
		tweets = append(tweets, t)
	}
	return tweets, nil
}

func (l *JSONLoader) mapEntry(e rawArchiveEntry) (*entity.Tweet, error) {
	id := e.Tweet.IDStr
	if id == "" {
		id = e.Tweet.ID
	}
	if id == "" {
		return nil, fmt.Errorf("tweet has no id or id_str field")
	}
	if e.Tweet.FullText == "" {
		return nil, fmt.Errorf("tweet %s has empty full_text", id)
	}
	createdAt, err := time.Parse(twitterDateLayout, e.Tweet.CreatedAt)
	if err != nil {
		return nil, fmt.Errorf("parse created_at %q for tweet %s: %w", e.Tweet.CreatedAt, id, err)
	}
	favCount, _ := strconv.Atoi(e.Tweet.FavoriteCount)
	rtCount, _ := strconv.Atoi(e.Tweet.RetweetCount)
	return &entity.Tweet{
		TweetID:       id,
		TweetText:     e.Tweet.FullText,
		CreateDate:    createdAt.UTC(),
		DeletedFlag:   false,
		Lang:          e.Tweet.Lang,
		FavoriteCount: favCount,
		RetweetCount:  rtCount,
	}, nil
}
