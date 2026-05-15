package qbrepo

import (
	"context"
	"database/sql"
	"errors"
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

func (r *ChatRepo) Add(ctx context.Context, chatID int64) error {
	query, args, buildErr := builder.Insert("users").Columns(chatIDColumn, "username", "updated_at").Values(chatID, "", time.Now().UTC()).
		Suffix("ON CONFLICT (" + chatIDColumn + ") DO UPDATE SET username = CASE WHEN users.username = '' THEN EXCLUDED.username ELSE users.username END, updated_at = NOW()").ToSql()
	if buildErr != nil {
		return fmt.Errorf("build chat upsert: %w", buildErr)
	}

	if _, execErr := r.db.ExecContext(ctx, query, args...); execErr != nil {
		return fmt.Errorf("add chat: %w", execErr)
	}
	return nil
}

func (r *ChatRepo) Remove(ctx context.Context, chatID int64) error {
	return execTx(ctx, r.db, func(tx *sql.Tx) error {
		query, args, buildErr := builder.Delete("users").Where(squirrel.Eq{chatIDColumn: chatID}).ToSql()
		if buildErr != nil {
			return fmt.Errorf("build chat delete: %w", buildErr)
		}
		res, execErr := tx.ExecContext(ctx, query, args...)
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

		if _, cleanupErr := tx.ExecContext(ctx, `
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

func (r *ChatRepo) Exists(ctx context.Context, chatID int64) (bool, error) {
	query, args, buildErr := builder.Select(chatIDColumn).From("users").Where(squirrel.Eq{chatIDColumn: chatID}).Limit(1).ToSql()
	if buildErr != nil {
		return false, fmt.Errorf("build chat exists: %w", buildErr)
	}

	var existing int64
	if scanErr := r.db.QueryRowContext(ctx, query, args...).Scan(&existing); scanErr != nil {
		if errors.Is(scanErr, sql.ErrNoRows) {
			return false, nil
		}
		return false, fmt.Errorf("check chat exists: %w", scanErr)
	}
	return true, nil
}
