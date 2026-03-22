package qbrepo

import (
	"context"
	"database/sql"
	"fmt"

	sq "github.com/Masterminds/squirrel"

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

		query, args, buildErr := builder.Insert("link_tags").Columns("chat_id", "link_id", "tag").Values(tag.ChatID, linkID, normalizedTag).Suffix("ON CONFLICT DO NOTHING").ToSql()
		if buildErr != nil {
			return fmt.Errorf("build add tag: %w", buildErr)
		}
		res, execErr := tx.ExecContext(context.Background(), query, args...)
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

		query, args, buildErr := builder.Update("link_tags").Set("tag", newName).Where(sq.Eq{"chat_id": chatID, "link_id": linkID, "tag": oldName}).ToSql()
		if buildErr != nil {
			return fmt.Errorf("build update tag: %w", buildErr)
		}
		res, execErr := tx.ExecContext(context.Background(), query, args...)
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

		query, args, buildErr := builder.Delete("link_tags").Where(sq.Eq{"chat_id": chatID, "link_id": linkID, "tag": normalizedTag}).ToSql()
		if buildErr != nil {
			return fmt.Errorf("build delete tag: %w", buildErr)
		}
		res, execErr := tx.ExecContext(context.Background(), query, args...)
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
	linkID, exists, err := lookupLinkID(context.Background(), r.db, url)
	if err != nil {
		return nil, err
	}
	if !exists {
		return nil, ErrLinkNotFound
	}

	query, args, buildErr := builder.Select("tag").From("link_tags").Where(sq.Eq{"chat_id": chatID, "link_id": linkID}).OrderBy("tag").ToSql()
	if buildErr != nil {
		return nil, fmt.Errorf("build list tags: %w", buildErr)
	}
	rows, queryErr := r.db.QueryContext(context.Background(), query, args...)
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

func tagExists(ctx context.Context, tx *sql.Tx, chatID, linkID int64, name string) (bool, error) {
	query, args, buildErr := builder.Select("1").From("link_tags").Where(sq.Eq{"chat_id": chatID, "link_id": linkID, "tag": name}).Limit(1).ToSql()
	if buildErr != nil {
		return false, fmt.Errorf("build tag lookup: %w", buildErr)
	}

	var dummy int
	scanErr := tx.QueryRowContext(ctx, query, args...).Scan(&dummy)
	if scanErr != nil {
		if scanErr == sql.ErrNoRows {
			return false, nil
		}
		return false, fmt.Errorf("check tag exists: %w", scanErr)
	}
	return true, nil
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
