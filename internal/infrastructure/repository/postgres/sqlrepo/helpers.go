package sqlrepo

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"

	"link-tracker/internal/domain"
)

func normalizeUpdatedAt(updatedAt time.Time) time.Time {
	if updatedAt.IsZero() {
		return time.Now().UTC()
	}
	return updatedAt.UTC()
}

func normalizeTags(tags []string) []string {
	if len(tags) == 0 {
		return nil
	}

	seen := make(map[string]struct{}, len(tags))
	cleaned := make([]string, 0, len(tags))
	for _, tag := range tags {
		t := strings.TrimSpace(tag)
		if t == "" {
			continue
		}
		if _, ok := seen[t]; ok {
			continue
		}
		seen[t] = struct{}{}
		cleaned = append(cleaned, t)
	}
	sort.Strings(cleaned)
	return cleaned
}

func normalizeTag(tag string) (string, error) {
	normalized := strings.TrimSpace(tag)
	if normalized == "" {
		return "", errors.New("tag is empty")
	}
	return normalized, nil
}

func scanLinks(rows *sql.Rows) ([]domain.Link, error) {
	defer func() {
		_ = rows.Close()
	}()

	links := make([]domain.Link, 0)
	for rows.Next() {
		var link domain.Link
		var tagsCSV sql.NullString
		if scanErr := rows.Scan(&link.URL, &link.ChatID, &link.UpdatedAt, &tagsCSV); scanErr != nil {
			return nil, fmt.Errorf("scan link row: %w", scanErr)
		}
		if tagsCSV.Valid && tagsCSV.String != "" {
			link.Tags = strings.Split(tagsCSV.String, ",")
		}
		links = append(links, link)
	}
	if rowsErr := rows.Err(); rowsErr != nil {
		return nil, fmt.Errorf("iterate link rows: %w", rowsErr)
	}
	return links, nil
}

func execTx(ctx context.Context, db *sql.DB, fn func(*sql.Tx) error) error {
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin transaction: %w", err)
	}
	defer func() {
		_ = tx.Rollback()
	}()

	if txErr := fn(tx); txErr != nil {
		return txErr
	}
	if commitErr := tx.Commit(); commitErr != nil {
		return fmt.Errorf("commit transaction: %w", commitErr)
	}
	return nil
}

func ensureChatExists(ctx context.Context, tx *sql.Tx, chatID int64) error {
	var exists bool
	scanErr := tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM users WHERE chat_id = $1)`, chatID).Scan(&exists)
	if scanErr != nil {
		return fmt.Errorf("check chat exists: %w", scanErr)
	}
	if !exists {
		return ErrChatNotFound
	}
	return nil
}

func findLinkID(ctx context.Context, tx *sql.Tx, url string) (int64, bool, error) {
	var id int64
	scanErr := tx.QueryRowContext(ctx, `SELECT id FROM links WHERE url = $1`, url).Scan(&id)
	if scanErr != nil {
		if scanErr == sql.ErrNoRows {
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
	const pageParamCount = 2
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
		LIMIT $%d OFFSET $%d
	`, baseCondition, len(args)+1, len(args)+pageParamCount)
	args = append(args, limit, offset)
	return query, args
}
