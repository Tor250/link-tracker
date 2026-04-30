package repository

import (
	"database/sql"

	"link-tracker/internal/domain"
	"link-tracker/internal/infrastructure/config"
	"link-tracker/internal/infrastructure/repository/postgres/qbrepo"
	"link-tracker/internal/infrastructure/repository/postgres/sqlrepo"
)

const accessTypeORM = "orm"

func NewPostgresUserRepo(db *sql.DB, accessType string) (domain.UserRepository, error) {
	switch config.NormalizeAccessType(accessType) {
	case accessTypeORM:
		return qbrepo.NewUserRepo(db), nil
	default:
		return sqlrepo.NewUserRepo(db), nil
	}
}

func NewPostgresChatRepo(db *sql.DB, accessType string) (domain.ChatRepository, error) {
	switch config.NormalizeAccessType(accessType) {
	case accessTypeORM:
		return qbrepo.NewChatRepo(db), nil
	default:
		return sqlrepo.NewChatRepo(db), nil
	}
}

func NewPostgresLinkRepo(db *sql.DB, accessType string) (domain.LinkRepository, error) {
	switch config.NormalizeAccessType(accessType) {
	case accessTypeORM:
		return qbrepo.NewLinkRepo(db), nil
	default:
		return sqlrepo.NewLinkRepo(db), nil
	}
}

func NewPostgresTagRepo(db *sql.DB, accessType string) (domain.TagRepository, error) {
	switch config.NormalizeAccessType(accessType) {
	case accessTypeORM:
		return qbrepo.NewTagRepo(db), nil
	default:
		return sqlrepo.NewTagRepo(db), nil
	}
}
