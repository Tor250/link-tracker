package sqlrepo

import (
	"context"
	"database/sql"
	"fmt"

	"link-tracker/internal/domain"
)

type TagRepo struct {
	db *sql.DB
}

func NewTagRepo(db *sql.DB) *TagRepo {
	return &TagRepo{db: db}
}

func (r *TagRepo) Add(tag domain.Tag) error {
	normalizedTag, err := normalizeTag(tag.Name)
	if err != nil {
		return err
	}

	return execTx(context.Background(), r.db, func(tx *sql.Tx) error {
		linkID, exists, findErr := findLinkID(context.Background(), tx, tag.URL)
		if findErr != nil {
			return findErr
		}
		if !exists {
			return ErrLinkNotFound
		}

		linked, existsErr := subscriptionExists(context.Background(), tx, tag.ChatID, linkID)
		if existsErr != nil {
			return existsErr
		}
		if !linked {
			return ErrLinkNotFound
		}

		res, execErr := tx.ExecContext(context.Background(), `
			INSERT INTO link_tags (chat_id, link_id, tag)
			VALUES ($1, $2, $3)
			ON CONFLICT DO NOTHING
		`, tag.ChatID, linkID, normalizedTag)
		if execErr != nil {
			return fmt.Errorf("add tag: %w", execErr)
		}
		rows, rowsErr := res.RowsAffected()
		if rowsErr != nil {
			return fmt.Errorf("check added tag rows: %w", rowsErr)
		}
		if rows == 0 {
			return ErrTagAlreadyExists
		}
		return nil
	})
}

func (r *TagRepo) Update(chatID int64, url, oldTag, newTag string) error {
	oldName, err := normalizeTag(oldTag)
	if err != nil {
		return err
	}
	newName, err := normalizeTag(newTag)
	if err != nil {
		return err
	}
	if oldName == newName {
		return nil
	}

	return execTx(context.Background(), r.db, func(tx *sql.Tx) error {
		linkID, exists, findErr := findLinkID(context.Background(), tx, url)
		if findErr != nil {
			return findErr
		}
		if !exists {
			return ErrLinkNotFound
		}

		linked, existsErr := subscriptionExists(context.Background(), tx, chatID, linkID)
		if existsErr != nil {
			return existsErr
		}
		if !linked {
			return ErrLinkNotFound
		}

		exists, existsErr = tagExists(context.Background(), tx, chatID, linkID, newName)
		if existsErr != nil {
			return existsErr
		}
		if exists {
			return ErrTagAlreadyExists
		}

		res, execErr := tx.ExecContext(context.Background(), `
			UPDATE link_tags
			SET tag = $4
			WHERE chat_id = $1 AND link_id = $2 AND tag = $3
		`, chatID, linkID, oldName, newName)
		if execErr != nil {
			return fmt.Errorf("update tag: %w", execErr)
		}
		rows, rowsErr := res.RowsAffected()
		if rowsErr != nil {
			return fmt.Errorf("check updated tag rows: %w", rowsErr)
		}
		if rows == 0 {
			return ErrTagNotFound
		}
		return nil
	})
}

func (r *TagRepo) Remove(chatID int64, url, name string) error {
	normalizedTag, err := normalizeTag(name)
	if err != nil {
		return err
	}

	return execTx(context.Background(), r.db, func(tx *sql.Tx) error {
		linkID, exists, findErr := findLinkID(context.Background(), tx, url)
		if findErr != nil {
			return findErr
		}
		if !exists {
			return ErrLinkNotFound
		}

		res, execErr := tx.ExecContext(context.Background(), `
			DELETE FROM link_tags
			WHERE chat_id = $1 AND link_id = $2 AND tag = $3
		`, chatID, linkID, normalizedTag)
		if execErr != nil {
			return fmt.Errorf("remove tag: %w", execErr)
		}
		rows, rowsErr := res.RowsAffected()
		if rowsErr != nil {
			return fmt.Errorf("check removed tag rows: %w", rowsErr)
		}
		if rows == 0 {
			return ErrTagNotFound
		}
		return nil
	})
}

func (r *TagRepo) List(chatID int64, url string) ([]string, error) {
	return listTags(context.Background(), r.db, chatID, url)
}

func tagExists(ctx context.Context, tx *sql.Tx, chatID, linkID int64, name string) (bool, error) {
	var exists bool
	scanErr := tx.QueryRowContext(ctx, `
		SELECT EXISTS(
			SELECT 1
			FROM link_tags
			WHERE chat_id = $1 AND link_id = $2 AND tag = $3
		)
	`, chatID, linkID, name).Scan(&exists)
	if scanErr != nil {
		return false, fmt.Errorf("check tag exists: %w", scanErr)
	}
	return exists, nil
}

func listTags(ctx context.Context, db *sql.DB, chatID int64, url string) ([]string, error) {
	linkID, exists, err := lookupLinkID(ctx, db, url)
	if err != nil {
		return nil, err
	}
	if !exists {
		return nil, ErrLinkNotFound
	}

	rows, queryErr := db.QueryContext(ctx, `
		SELECT tag
		FROM link_tags
		WHERE chat_id = $1 AND link_id = $2
		ORDER BY tag
	`, chatID, linkID)
	if queryErr != nil {
		return nil, fmt.Errorf("list tags: %w", queryErr)
	}
	defer func() {
		_ = rows.Close()
	}()

	tags := make([]string, 0)
	for rows.Next() {
		var name string
		if scanErr := rows.Scan(&name); scanErr != nil {
			return nil, fmt.Errorf("scan tag row: %w", scanErr)
		}
		tags = append(tags, name)
	}
	if rowsErr := rows.Err(); rowsErr != nil {
		return nil, fmt.Errorf("iterate tag rows: %w", rowsErr)
	}
	return tags, nil
}

func lookupLinkID(ctx context.Context, db *sql.DB, url string) (int64, bool, error) {
	var id int64
	scanErr := db.QueryRowContext(ctx, `SELECT id FROM links WHERE url = $1`, url).Scan(&id)
	if scanErr != nil {
		if scanErr == sql.ErrNoRows {
			return 0, false, nil
		}
		return 0, false, fmt.Errorf("lookup link id: %w", scanErr)
	}
	return id, true, nil
}
