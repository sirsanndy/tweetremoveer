package repository

import (
	"context"
	"database/sql"
	"fmt"

	"tweet-archive/internal/entity"
	"tweet-archive/internal/usecase"
)

type TweetRepo struct {
	db *sql.DB
}

func NewTweetRepo(db *sql.DB) *TweetRepo {
	return &TweetRepo{db: db}
}

func (r *TweetRepo) Save(ctx context.Context, tweets []*entity.Tweet) error {
	const query = `
		INSERT INTO tweets (tweet_id, tweet_text, create_date, deleted_flag, lang, fav_count, retweet_count)
		VALUES             ($1,       $2,          $3,          $4,           $5,   $6,        $7)
		ON CONFLICT (tweet_id) DO NOTHING`

	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin transaction: %w", err)
	}
	defer tx.Rollback()

	stmt, err := tx.PrepareContext(ctx, query)
	if err != nil {
		return fmt.Errorf("prepare insert statement: %w", err)
	}
	defer stmt.Close()

	for _, t := range tweets {
		if _, err := stmt.ExecContext(ctx,
			t.TweetID, t.TweetText, t.CreateDate, t.DeletedFlag,
			t.Lang, t.FavoriteCount, t.RetweetCount,
		); err != nil {
			return fmt.Errorf("insert tweet %q: %w", t.TweetID, err)
		}
	}
	return tx.Commit()
}

func (r *TweetRepo) GetByDate(ctx context.Context, date string) ([]*entity.Tweet, error) {
	const query = `
		SELECT tweet_id, tweet_text, create_date, deleted_flag, lang, fav_count, retweet_count
		FROM   tweets
		WHERE  create_date::date = $1 AND deleted_flag = false
		ORDER  BY create_date ASC`

	rows, err := r.db.QueryContext(ctx, query, date)
	if err != nil {
		return nil, fmt.Errorf("query tweets by date %q: %w", date, err)
	}
	defer rows.Close()
	return scanTweets(rows)
}

func (r *TweetRepo) SearchByText(ctx context.Context, substring string) ([]*entity.Tweet, error) {
	const query = `
		SELECT tweet_id, tweet_text, create_date, deleted_flag, lang, fav_count, retweet_count
		FROM   tweets
		WHERE  tweet_text ILIKE '%' || $1 || '%' AND deleted_flag = false
		ORDER  BY create_date DESC`

	rows, err := r.db.QueryContext(ctx, query, substring)
	if err != nil {
		return nil, fmt.Errorf("search tweets by text %q: %w", substring, err)
	}
	defer rows.Close()
	return scanTweets(rows)
}

func (r *TweetRepo) GetByYearRange(ctx context.Context, fromYear, toYear int) ([]*entity.Tweet, error) {
	const query = `
		SELECT tweet_id, tweet_text, create_date, deleted_flag, lang, fav_count, retweet_count
		FROM   tweets
		WHERE  EXTRACT(YEAR FROM create_date) BETWEEN $1 AND $2 AND deleted_flag = false
		ORDER  BY create_date ASC`

	rows, err := r.db.QueryContext(ctx, query, fromYear, toYear)
	if err != nil {
		return nil, fmt.Errorf("query tweets by year range %d-%d: %w", fromYear, toYear, err)
	}
	defer rows.Close()
	return scanTweets(rows)
}

func (r *TweetRepo) GetByID(ctx context.Context, tweetID string) (*entity.Tweet, error) {
	const query = `
		SELECT tweet_id, tweet_text, create_date, deleted_flag, lang, fav_count, retweet_count
		FROM   tweets
		WHERE  tweet_id = $1`

	t := &entity.Tweet{}
	err := r.db.QueryRowContext(ctx, query, tweetID).Scan(
		&t.TweetID, &t.TweetText, &t.CreateDate, &t.DeletedFlag,
		&t.Lang, &t.FavoriteCount, &t.RetweetCount,
	)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("get tweet by id %q: %w", tweetID, err)
	}
	return t, nil
}

func (r *TweetRepo) UpdateDeletedFlag(ctx context.Context, tweetID string) error {
	const query = `UPDATE tweets SET deleted_flag = true WHERE tweet_id = $1`
	if _, err := r.db.ExecContext(ctx, query, tweetID); err != nil {
		return fmt.Errorf("update deleted_flag for tweet %q: %w", tweetID, err)
	}
	return nil
}

func scanTweets(rows *sql.Rows) ([]*entity.Tweet, error) {
	var tweets []*entity.Tweet
	for rows.Next() {
		t := &entity.Tweet{}
		if err := rows.Scan(
			&t.TweetID, &t.TweetText, &t.CreateDate, &t.DeletedFlag,
			&t.Lang, &t.FavoriteCount, &t.RetweetCount,
		); err != nil {
			return nil, fmt.Errorf("scan tweet row: %w", err)
		}
		tweets = append(tweets, t)
	}
	return tweets, rows.Err()
}

var _ usecase.TweetRepository = (*TweetRepo)(nil)
