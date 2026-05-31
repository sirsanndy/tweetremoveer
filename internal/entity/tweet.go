package entity

import "time"

type Tweet struct {
	TweetID       string    `json:"tweet_id"`
	TweetText     string    `json:"tweet_text"`
	CreateDate    time.Time `json:"create_date"`
	DeletedFlag   bool      `json:"deleted_flag"`
	Lang          string    `json:"lang"`
	FavoriteCount int       `json:"favorite_count"`
	RetweetCount  int       `json:"retweet_count"`
}
