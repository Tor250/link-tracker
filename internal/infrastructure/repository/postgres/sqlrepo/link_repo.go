package sqlrepo

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"time"

	"link-tracker/internal/domain"
)

type LinkRepo struct {
	db *sql.DB
}

const linkPageSize = 200

func NewLinkRepo(db *sql.DB) *LinkRepo {
	return &LinkRepo{db: db}
}

func (r *LinkRepo) Add(ctx context.Context, link domain.Link) error {
	return execTx(ctx, r.db, func(tx *sql.Tx) error {
		updatedAt := normalizeUpdatedAt(link.UpdatedAt)

		if err := ensureChatExists(ctx, tx, link.ChatID); err != nil {
			return err
		}

		linkID, err := r.ensureLink(ctx, tx, link.URL, link.ChatID, updatedAt)
		if err != nil {
			return err
		}

		if upsertErr := r.upsertSubscription(ctx, tx, link.ChatID, linkID, updatedAt); upsertErr != nil {
			return upsertErr
		}
		return r.replaceLinkTags(ctx, tx, link.ChatID, linkID, link.Tags)
	})
}

func (r *LinkRepo) Update(ctx context.Context, link domain.Link) error {
	return execTx(ctx, r.db, func(tx *sql.Tx) error {
		return r.updateInTx(ctx, tx, link)
	})
}

func (r *LinkRepo) UpdateWithOutbox(ctx context.Context, link domain.Link, update domain.LinkUpdate) error {
	return execTx(ctx, r.db, func(tx *sql.Tx) error {
		if updateErr := r.updateInTx(ctx, tx, link); updateErr != nil {
			return updateErr
		}
		return r.insertOutboxInTx(ctx, tx, update)
	})
}

func (r *LinkRepo) Remove(ctx context.Context, chatID int64, url string) error {
	return execTx(ctx, r.db, func(tx *sql.Tx) error {
		linkID, exists, err := findLinkID(ctx, tx, url)
		if err != nil {
			return err
		}
		if !exists {
			return ErrLinkNotFound
		}

		if removeErr := r.removeSubscription(ctx, tx, chatID, linkID); removeErr != nil {
			return removeErr
		}
		if tagsErr := r.removeLinkTags(ctx, tx, chatID, linkID); tagsErr != nil {
			return tagsErr
		}
		return r.cleanupOrphanLink(ctx, tx, linkID)
	})
}

func (r *LinkRepo) List(ctx context.Context, chatID int64, tag *string) ([]domain.Link, error) {
	baseCondition := `s.chat_id = $1`
	args := []interface{}{chatID}
	if tag != nil {
		baseCondition += ` AND EXISTS (SELECT 1 FROM link_tags lt2 WHERE lt2.chat_id = s.chat_id AND lt2.link_id = s.link_id AND lt2.tag = $2)`
		args = append(args, *tag)
	}
	return r.listWithCondition(ctx, "list links", baseCondition, args...)
}

func (r *LinkRepo) ListPage(ctx context.Context, limit, offset int) ([]domain.Link, error) {
	query, args := linkQueryPage("TRUE", limit, offset)
	rows, err := r.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("list page links: %w", err)
	}
	return scanLinks(rows)
}

func (r *LinkRepo) FindByURL(ctx context.Context, url string) ([]domain.Link, error) {
	links, err := r.listWithCondition(ctx, "find links by url", `l.url = $1`, url)
	if err != nil {
		return nil, err
	}
	if len(links) == 0 {
		return nil, ErrLinkNotFound
	}
	return links, nil
}

func (r *LinkRepo) ListAll(ctx context.Context) ([]domain.Link, error) {
	return r.listWithCondition(ctx, "list all links", "TRUE")
}

func (r *LinkRepo) listWithCondition(ctx context.Context, op, baseCondition string, args ...interface{}) ([]domain.Link, error) {
	links := make([]domain.Link, 0)
	for offset := 0; ; offset += linkPageSize {
		query, queryArgs := linkPagedQuery(baseCondition, linkPageSize, offset, args...)
		rows, err := r.db.QueryContext(ctx, query, queryArgs...)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", op, err)
		}
		batch, scanErr := scanLinks(rows)
		if scanErr != nil {
			return nil, scanErr
		}
		links = append(links, batch...)
		if len(batch) < linkPageSize {
			return links, nil
		}
	}
}

func (r *LinkRepo) ensureLink(ctx context.Context, tx *sql.Tx, url string, chatID int64, updatedAt time.Time) (int64, error) {
	linkID, exists, err := findLinkID(ctx, tx, url)
	if err != nil {
		return 0, err
	}
	if !exists {
		return createLink(ctx, tx, url, updatedAt)
	}

	linked, err := subscriptionExists(ctx, tx, chatID, linkID)
	if err != nil {
		return 0, err
	}
	if linked {
		return 0, ErrLinkAlreadyExists
	}

	if _, execErr := tx.ExecContext(ctx, `UPDATE links SET updated_at = $2 WHERE id = $1`, linkID, updatedAt); execErr != nil {
		return 0, fmt.Errorf("touch link: %w", execErr)
	}
	return linkID, nil
}

func (r *LinkRepo) updateInTx(ctx context.Context, tx *sql.Tx, link domain.Link) error {
	updatedAt := normalizeUpdatedAt(link.UpdatedAt)
	linkID, exists, err := findLinkID(ctx, tx, link.URL)
	if err != nil {
		return err
	}
	if !exists {
		return ErrLinkNotFound
	}

	linked, err := subscriptionExists(ctx, tx, link.ChatID, linkID)
	if err != nil {
		return err
	}
	if !linked {
		return ErrLinkNotFound
	}

	if _, execErr := tx.ExecContext(ctx, `UPDATE links SET updated_at = $2 WHERE id = $1`, linkID, updatedAt); execErr != nil {
		return fmt.Errorf("touch link: %w", execErr)
	}
	if _, execErr := tx.ExecContext(ctx, `UPDATE subscriptions SET updated_at = $3 WHERE chat_id = $1 AND link_id = $2`, link.ChatID, linkID, updatedAt); execErr != nil {
		return fmt.Errorf("touch subscription: %w", execErr)
	}
	return nil
}

func (r *LinkRepo) insertOutboxInTx(ctx context.Context, tx *sql.Tx, update domain.LinkUpdate) error {
	payload, err := json.Marshal(update)
	if err != nil {
		return fmt.Errorf("marshal outbox payload: %w", err)
	}
	if _, execErr := tx.ExecContext(ctx, `
		INSERT INTO outbox_events (payload, status, attempts, created_at, updated_at)
		VALUES ($1, 'pending', 0, NOW(), NOW())
	`, payload); execErr != nil {
		return fmt.Errorf("insert outbox event: %w", execErr)
	}
	return nil
}

func (r *LinkRepo) upsertSubscription(ctx context.Context, tx *sql.Tx, chatID, linkID int64, updatedAt time.Time) error {
	if _, execErr := tx.ExecContext(ctx, `
		INSERT INTO subscriptions (chat_id, link_id, updated_at)
		VALUES ($1, $2, $3)
		ON CONFLICT (chat_id, link_id)
		DO UPDATE SET updated_at = EXCLUDED.updated_at
	`, chatID, linkID, updatedAt); execErr != nil {
		return fmt.Errorf("upsert subscription: %w", execErr)
	}
	return nil
}

func (r *LinkRepo) replaceLinkTags(ctx context.Context, tx *sql.Tx, chatID, linkID int64, tags []string) error {
	if _, execErr := tx.ExecContext(ctx, `DELETE FROM link_tags WHERE chat_id = $1 AND link_id = $2`, chatID, linkID); execErr != nil {
		return fmt.Errorf("clear link tags: %w", execErr)
	}

	for _, tag := range normalizeTags(tags) {
		if _, execErr := tx.ExecContext(ctx, `
			INSERT INTO link_tags (chat_id, link_id, tag)
			VALUES ($1, $2, $3)
			ON CONFLICT DO NOTHING
		`, chatID, linkID, tag); execErr != nil {
			return fmt.Errorf("insert link tag: %w", execErr)
		}
	}
	return nil
}

func (r *LinkRepo) removeSubscription(ctx context.Context, tx *sql.Tx, chatID, linkID int64) error {
	res, execErr := tx.ExecContext(ctx, `
		DELETE FROM subscriptions
		WHERE chat_id = $1 AND link_id = $2
	`, chatID, linkID)
	if execErr != nil {
		return fmt.Errorf("remove subscription: %w", execErr)
	}
	rows, rowsErr := res.RowsAffected()
	if rowsErr != nil {
		return fmt.Errorf("check removed subscription rows: %w", rowsErr)
	}
	if rows == 0 {
		return ErrLinkNotFound
	}
	return nil
}

func (r *LinkRepo) removeLinkTags(ctx context.Context, tx *sql.Tx, chatID, linkID int64) error {
	if _, execErr := tx.ExecContext(ctx, `DELETE FROM link_tags WHERE chat_id = $1 AND link_id = $2`, chatID, linkID); execErr != nil {
		return fmt.Errorf("remove link tags: %w", execErr)
	}
	return nil
}

func (r *LinkRepo) cleanupOrphanLink(ctx context.Context, tx *sql.Tx, linkID int64) error {
	if _, execErr := tx.ExecContext(ctx, `
		DELETE FROM links
		WHERE id = $1
		AND NOT EXISTS (
			SELECT 1 FROM subscriptions WHERE link_id = $1
		)
	`, linkID); execErr != nil {
		return fmt.Errorf("cleanup link row: %w", execErr)
	}
	return nil
}
