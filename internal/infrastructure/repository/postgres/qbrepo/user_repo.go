package qbrepo

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"link-tracker/internal/domain"
)

type UserRepo struct {
	db *sql.DB
}

func NewUserRepo(db *sql.DB) *UserRepo {
	return &UserRepo{db: db}
}

func (r *UserRepo) Upsert(ctx context.Context, user *domain.User) error {
	query, args, buildErr := builder.Insert("users").Columns(chatIDColumn, "username", "updated_at").Values(user.ID, user.Username, time.Now().UTC()).
		Suffix("ON CONFLICT (" + chatIDColumn + ") DO UPDATE SET username = CASE WHEN EXCLUDED.username = '' THEN users.username ELSE EXCLUDED.username END, updated_at = NOW()").ToSql()
	if buildErr != nil {
		return fmt.Errorf("build user upsert: %w", buildErr)
	}

	if _, execErr := r.db.ExecContext(ctx, query, args...); execErr != nil {
		return fmt.Errorf("upsert user: %w", execErr)
	}
	return nil
}

func (r *UserRepo) Get(ctx context.Context, id int64) (*domain.User, error) {
	query, args, buildErr := builder.Select(chatIDColumn, "username").From("users").Where(map[string]interface{}{chatIDColumn: id}).ToSql()
	if buildErr != nil {
		return nil, fmt.Errorf("build user lookup: %w", buildErr)
	}

	row := r.db.QueryRowContext(ctx, query, args...)

	var user domain.User
	if scanErr := row.Scan(&user.ID, &user.Username); scanErr != nil {
		if errors.Is(scanErr, sql.ErrNoRows) {
			return nil, ErrUserNotFound
		}
		return nil, fmt.Errorf("get user: %w", scanErr)
	}
	return &user, nil
}
