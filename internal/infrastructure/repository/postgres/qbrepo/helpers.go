package qbrepo

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	sq "github.com/Masterminds/squirrel"

	"link-tracker/internal/domain"
	"link-tracker/internal/infrastructure/repository/postgres/pghelpers"
)

var builder = sq.StatementBuilder.PlaceholderFormat(sq.Dollar)

const chatIDColumn = "chat_id"
const linkIDColumn = "link_id"
const tagColumn = "tag"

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
	query, args, buildErr := builder.Select("id").From("links").Where(sq.Eq{"url": url}).ToSql()
	if buildErr != nil {
		return 0, false, fmt.Errorf("build link lookup: %w", buildErr)
	}

	var id int64
	scanErr := tx.QueryRowContext(ctx, query, args...).Scan(&id)
	if scanErr != nil {
		if errors.Is(scanErr, sql.ErrNoRows) {
			return 0, false, nil
		}
		return 0, false, fmt.Errorf("lookup link id: %w", scanErr)
	}
	return id, true, nil
}

func subscriptionExists(ctx context.Context, tx *sql.Tx, chatID, linkID int64) (bool, error) {
	query, args, buildErr := builder.Select("1").From("subscriptions").Where(sq.Eq{chatIDColumn: chatID, linkIDColumn: linkID}).Limit(1).ToSql()
	if buildErr != nil {
		return false, fmt.Errorf("build subscription lookup: %w", buildErr)
	}

	var dummy int
	scanErr := tx.QueryRowContext(ctx, query, args...).Scan(&dummy)
	if scanErr != nil {
		if errors.Is(scanErr, sql.ErrNoRows) {
			return false, nil
		}
		return false, fmt.Errorf("check subscription exists: %w", scanErr)
	}
	return true, nil
}

func createLink(ctx context.Context, tx *sql.Tx, url string, updatedAt time.Time) (int64, error) {
	query, args, buildErr := builder.Insert("links").Columns("url", "updated_at").Values(url, updatedAt).Suffix("RETURNING id").ToSql()
	if buildErr != nil {
		return 0, fmt.Errorf("build link insert: %w", buildErr)
	}

	var id int64
	scanErr := tx.QueryRowContext(ctx, query, args...).Scan(&id)
	if scanErr != nil {
		return 0, fmt.Errorf("insert link: %w", scanErr)
	}
	return id, nil
}

func baseLinkSelect() sq.SelectBuilder {
	return builder.Select(
		"l.url",
		"s.chat_id",
		"s.updated_at",
		"COALESCE(string_agg(DISTINCT lt.tag, ',' ORDER BY lt.tag), '') AS tags_csv",
	).From("subscriptions s").Join("links l ON l.id = s.link_id").LeftJoin("link_tags lt ON lt.chat_id = s.chat_id AND lt.link_id = s.link_id").GroupBy("l.url", "s.chat_id", "s.updated_at", "s.link_id").OrderBy("l.url", "s.chat_id")
}
