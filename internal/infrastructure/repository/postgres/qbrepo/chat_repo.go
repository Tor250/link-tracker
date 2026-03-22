package qbrepo

import (
	"context"
	"database/sql"
	"fmt"
	"time"

	"github.com/Masterminds/squirrel"
)

type ChatRepo struct {
	db *sql.DB
}

func NewChatRepo(db *sql.DB) *ChatRepo {
	return &ChatRepo{db: db}
}

func (r *ChatRepo) Add(chatID int64) error {
	query, args, buildErr := builder.Insert("users").Columns("chat_id", "username", "updated_at").Values(chatID, "", time.Now().UTC()).
		Suffix("ON CONFLICT (chat_id) DO UPDATE SET username = CASE WHEN users.username = '' THEN EXCLUDED.username ELSE users.username END, updated_at = NOW()").ToSql()
	if buildErr != nil {
		return fmt.Errorf("build chat upsert: %w", buildErr)
	}

	if _, execErr := r.db.ExecContext(context.Background(), query, args...); execErr != nil {
		return fmt.Errorf("add chat: %w", execErr)
	}
	return nil
}

func (r *ChatRepo) Remove(chatID int64) error {
	return execTx(context.Background(), r.db, func(tx *sql.Tx) error {
		query, args, buildErr := builder.Delete("users").Where(squirrel.Eq{"chat_id": chatID}).ToSql()
		if buildErr != nil {
			return fmt.Errorf("build chat delete: %w", buildErr)
		}
		res, execErr := tx.ExecContext(context.Background(), query, args...)
		if execErr != nil {
			return fmt.Errorf("remove chat: %w", execErr)
		}
		rows, rowsErr := res.RowsAffected()
		if rowsErr != nil {
			return fmt.Errorf("check removed chat rows: %w", rowsErr)
		}
		if rows == 0 {
			return ErrChatNotFound
		}

		if _, cleanupErr := tx.ExecContext(context.Background(), `
			DELETE FROM links
			WHERE NOT EXISTS (
				SELECT 1 FROM subscriptions WHERE link_id = links.id
			)
		`); cleanupErr != nil {
			return fmt.Errorf("cleanup orphan links: %w", cleanupErr)
		}
		return nil
	})
}

func (r *ChatRepo) Exists(chatID int64) (bool, error) {
	query, args, buildErr := builder.Select("chat_id").From("users").Where(squirrel.Eq{"chat_id": chatID}).Limit(1).ToSql()
	if buildErr != nil {
		return false, fmt.Errorf("build chat exists: %w", buildErr)
	}

	var existing int64
	if scanErr := r.db.QueryRowContext(context.Background(), query, args...).Scan(&existing); scanErr != nil {
		if scanErr == sql.ErrNoRows {
			return false, nil
		}
		return false, fmt.Errorf("check chat exists: %w", scanErr)
	}
	return true, nil
}
