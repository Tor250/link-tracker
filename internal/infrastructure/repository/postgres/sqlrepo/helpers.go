package sqlrepo

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"link-tracker/internal/domain"
	"link-tracker/internal/infrastructure/repository/postgres/pghelpers"
)

const pageArgumentCount = 2

func normalizeUpdatedAt(updatedAt time.Time) time.Time {
	return pghelpers.NormalizeUpdatedAt(updatedAt)
}

func normalizeTags(tags []string) []string {
	return pghelpers.NormalizeTags(tags)
}

func normalizeTag(tag string) (string, error) {
	normalized, err := pghelpers.NormalizeTag(tag)
	if err != nil {
		return "", fmt.Errorf("normalize tag: %w", err)
	}
	return normalized, nil
}

func scanLinks(rows *sql.Rows) ([]domain.Link, error) {
	links, err := pghelpers.ScanLinks(rows)
	if err != nil {
		return nil, fmt.Errorf("scan links: %w", err)
	}
	return links, nil
}

func execTx(ctx context.Context, db *sql.DB, fn func(*sql.Tx) error) error {
	if err := pghelpers.ExecTx(ctx, db, fn); err != nil {
		return fmt.Errorf("exec transaction: %w", err)
	}
	return nil
}

func ensureChatExists(ctx context.Context, tx *sql.Tx, chatID int64) error {
	if err := pghelpers.EnsureChatExists(ctx, tx, chatID); err != nil {
		return fmt.Errorf("ensure chat exists: %w", err)
	}
	return nil
}

func findLinkID(ctx context.Context, tx *sql.Tx, url string) (int64, bool, error) {
	var id int64
	scanErr := tx.QueryRowContext(ctx, `SELECT id FROM links WHERE url = $1`, url).Scan(&id)
	if scanErr != nil {
		if errors.Is(scanErr, sql.ErrNoRows) {
			return 0, false, nil
		}
		return 0, false, fmt.Errorf("lookup link id: %w", scanErr)
	}
	return id, true, nil
}

func subscriptionExists(ctx context.Context, tx *sql.Tx, chatID, linkID int64) (bool, error) {
	var exists bool
	scanErr := tx.QueryRowContext(ctx, `
		SELECT EXISTS(
			SELECT 1
			FROM subscriptions
			WHERE chat_id = $1 AND link_id = $2
		)
	`, chatID, linkID).Scan(&exists)
	if scanErr != nil {
		return false, fmt.Errorf("check subscription exists: %w", scanErr)
	}
	return exists, nil
}

func createLink(ctx context.Context, tx *sql.Tx, url string, updatedAt time.Time) (int64, error) {
	var id int64
	scanErr := tx.QueryRowContext(ctx, `
		INSERT INTO links (url, updated_at)
		VALUES ($1, $2)
		RETURNING id
	`, url, updatedAt).Scan(&id)
	if scanErr != nil {
		return 0, fmt.Errorf("insert link: %w", scanErr)
	}
	return id, nil
}

func linkQuery(baseCondition string, args ...interface{}) (string, []interface{}) {
	query := fmt.Sprintf(`
		SELECT
			l.url,
			s.chat_id,
			s.updated_at,
			COALESCE(string_agg(DISTINCT lt.tag, ',' ORDER BY lt.tag), '') AS tags_csv
		FROM subscriptions s
		JOIN links l ON l.id = s.link_id
		LEFT JOIN link_tags lt ON lt.chat_id = s.chat_id AND lt.link_id = s.link_id
		WHERE %s
		GROUP BY l.url, s.chat_id, s.updated_at, s.link_id
		ORDER BY l.url, s.chat_id
	`, baseCondition)
	return query, args
}

func linkQueryPage(baseCondition string, limit, offset int, args ...interface{}) (string, []interface{}) {
	return linkPagedQuery(baseCondition, limit, offset, args...)
}

func linkPagedQuery(baseCondition string, limit, offset int, args ...interface{}) (string, []interface{}) {
	query, queryArgs := linkQuery(baseCondition, args...)
	limitPos := len(queryArgs) + 1
	offsetPos := len(queryArgs) + pageArgumentCount
	query += fmt.Sprintf(" LIMIT $%d OFFSET $%d", limitPos, offsetPos)
	queryArgs = append(queryArgs, limit, offset)
	return query, queryArgs
}
