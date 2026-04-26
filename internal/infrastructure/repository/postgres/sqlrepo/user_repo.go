package sqlrepo

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"link-tracker/internal/domain"
)

type UserRepo struct {
	db *sql.DB
}

func NewUserRepo(db *sql.DB) *UserRepo {
	return &UserRepo{db: db}
}

func (r *UserRepo) Upsert(ctx context.Context, user *domain.User) error {
	_, execErr := r.db.ExecContext(ctx, `
		INSERT INTO users (chat_id, username, updated_at)
		VALUES ($1, $2, NOW())
		ON CONFLICT (chat_id)
		DO UPDATE SET
			username = CASE
				WHEN EXCLUDED.username = '' THEN users.username
				ELSE EXCLUDED.username
			END,
			updated_at = NOW()
	`, user.ID, user.Username)
	if execErr != nil {
		return fmt.Errorf("upsert user: %w", execErr)
	}
	return nil
}

func (r *UserRepo) Get(ctx context.Context, id int64) (*domain.User, error) {
	row := r.db.QueryRowContext(ctx, `
		SELECT chat_id, username
		FROM users
		WHERE chat_id = $1
	`, id)

	var user domain.User
	if scanErr := row.Scan(&user.ID, &user.Username); scanErr != nil {
		if errors.Is(scanErr, sql.ErrNoRows) {
			return nil, ErrUserNotFound
		}
		return nil, fmt.Errorf("get user: %w", scanErr)
	}
	return &user, nil
}
