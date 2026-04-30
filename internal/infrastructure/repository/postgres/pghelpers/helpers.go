// Package pghelpers contains shared PostgreSQL repository helpers.
package pghelpers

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

func NormalizeUpdatedAt(updatedAt time.Time) time.Time {
	if updatedAt.IsZero() {
		return time.Now().UTC()
	}
	return updatedAt.UTC()
}

func NormalizeTags(tags []string) []string {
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

func NormalizeTag(tag string) (string, error) {
	normalized := strings.TrimSpace(tag)
	if normalized == "" {
		return "", errors.New("tag is empty")
	}
	return normalized, nil
}

func ScanLinks(rows *sql.Rows) ([]domain.Link, error) {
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

func ExecTx(ctx context.Context, db *sql.DB, fn func(*sql.Tx) error) error {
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

func EnsureChatExists(ctx context.Context, tx *sql.Tx, chatID int64) error {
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
