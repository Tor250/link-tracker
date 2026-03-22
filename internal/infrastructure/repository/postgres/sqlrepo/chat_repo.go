package sqlrepo

import (
	"context"
	"database/sql"
	"fmt"
)

type ChatRepo struct {
	db *sql.DB
}

func NewChatRepo(db *sql.DB) *ChatRepo {
	return &ChatRepo{db: db}
}

func (r *ChatRepo) Add(chatID int64) error {
	_, execErr := r.db.ExecContext(context.Background(), `
		INSERT INTO users (chat_id, username, updated_at)
		VALUES ($1, '', NOW())
		ON CONFLICT (chat_id)
		DO UPDATE SET
			username = CASE
				WHEN users.username = '' THEN EXCLUDED.username
				ELSE users.username
			END,
			updated_at = NOW()
	`, chatID)
	if execErr != nil {
		return fmt.Errorf("add chat: %w", execErr)
	}
	return nil
}

func (r *ChatRepo) Remove(chatID int64) error {
	return execTx(context.Background(), r.db, func(tx *sql.Tx) error {
		res, execErr := tx.ExecContext(context.Background(), `
			DELETE FROM users
			WHERE chat_id = $1
		`, chatID)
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
	row := r.db.QueryRowContext(context.Background(), `
		SELECT EXISTS(
			SELECT 1
			FROM users
			WHERE chat_id = $1
		)
	`, chatID)

	var exists bool
	if scanErr := row.Scan(&exists); scanErr != nil {
		return false, fmt.Errorf("check chat exists: %w", scanErr)
	}
	return exists, nil
}
