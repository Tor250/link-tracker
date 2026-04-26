//go:build integration

package postgres_test

import (
	"context"
	"database/sql"
	"testing"
	"time"

	"link-tracker/internal/domain"
	"link-tracker/internal/infrastructure/postgres"
	"link-tracker/internal/infrastructure/repository"
	"link-tracker/internal/infrastructure/repository/postgres/qbrepo"
	"link-tracker/internal/infrastructure/repository/postgres/sqlrepo"
	"link-tracker/internal/testutil/postgresdb"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type repoSuite struct {
	user      domain.UserRepository
	chat      domain.ChatRepository
	links     domain.LinkRepository
	tags      domain.TagRepository
	userNF    error
	chatNF    error
	linkNF    error
	tagNF     error
	tagDup    error
	duplicate error
}

func TestPostgresRepositories_SQL(t *testing.T) {
	runRepoSuite(t, func(db *sql.DB) repoSuite {
		return repoSuite{
			user:      sqlrepo.NewUserRepo(db),
			chat:      sqlrepo.NewChatRepo(db),
			links:     sqlrepo.NewLinkRepo(db),
			tags:      sqlrepo.NewTagRepo(db),
			userNF:    sqlrepo.ErrUserNotFound,
			chatNF:    sqlrepo.ErrChatNotFound,
			linkNF:    sqlrepo.ErrLinkNotFound,
			tagNF:     sqlrepo.ErrTagNotFound,
			tagDup:    sqlrepo.ErrTagAlreadyExists,
			duplicate: sqlrepo.ErrLinkAlreadyExists,
		}
	})
}

func TestPostgresRepositories_QB(t *testing.T) {
	runRepoSuite(t, func(db *sql.DB) repoSuite {
		return repoSuite{
			user:      qbrepo.NewUserRepo(db),
			chat:      qbrepo.NewChatRepo(db),
			links:     qbrepo.NewLinkRepo(db),
			tags:      qbrepo.NewTagRepo(db),
			userNF:    qbrepo.ErrUserNotFound,
			chatNF:    qbrepo.ErrChatNotFound,
			linkNF:    qbrepo.ErrLinkNotFound,
			tagNF:     qbrepo.ErrTagNotFound,
			tagDup:    qbrepo.ErrTagAlreadyExists,
			duplicate: qbrepo.ErrLinkAlreadyExists,
		}
	})
}

func TestPostgresRepositoryFactory_ChoosesImplementation(t *testing.T) {
	var db *sql.DB

	userRepo, err := repository.NewPostgresUserRepo(db, "sql")
	require.NoError(t, err)
	assert.IsType(t, &sqlrepo.UserRepo{}, userRepo)

	userRepo, err = repository.NewPostgresUserRepo(db, "orm")
	require.NoError(t, err)
	assert.IsType(t, &qbrepo.UserRepo{}, userRepo)

	chatRepo, err := repository.NewPostgresChatRepo(db, "sql")
	require.NoError(t, err)
	assert.IsType(t, &sqlrepo.ChatRepo{}, chatRepo)

	chatRepo, err = repository.NewPostgresChatRepo(db, "orm")
	require.NoError(t, err)
	assert.IsType(t, &qbrepo.ChatRepo{}, chatRepo)

	linkRepo, err := repository.NewPostgresLinkRepo(db, "sql")
	require.NoError(t, err)
	assert.IsType(t, &sqlrepo.LinkRepo{}, linkRepo)

	linkRepo, err = repository.NewPostgresLinkRepo(db, "orm")
	require.NoError(t, err)
	assert.IsType(t, &qbrepo.LinkRepo{}, linkRepo)

	tagRepo, err := repository.NewPostgresTagRepo(db, "sql")
	require.NoError(t, err)
	assert.IsType(t, &sqlrepo.TagRepo{}, tagRepo)

	tagRepo, err = repository.NewPostgresTagRepo(db, "orm")
	require.NoError(t, err)
	assert.IsType(t, &qbrepo.TagRepo{}, tagRepo)
}

func runRepoSuite(t *testing.T, newSuite func(*sql.DB) repoSuite) {
	t.Helper()

	ctx := context.Background()
	dsn, cleanup, err := postgresdb.Start(ctx)
	require.NoError(t, err)
	defer func() {
		_ = cleanup(ctx)
	}()

	db, err := postgres.Open(dsn)
	require.NoError(t, err)
	defer func() { _ = db.Close() }()

	require.NoError(t, postgres.Migrate(dsn))
	suite := newSuite(db)

	t.Run("user crud", func(t *testing.T) {
		user := &domain.User{ID: 101, Username: "alice"}
		require.NoError(t, suite.user.Upsert(ctx, user))

		gotUser, userErr := suite.user.Get(ctx, user.ID)
		require.NoError(t, userErr)
		require.NotNil(t, gotUser)
		assert.Equal(t, user.ID, gotUser.ID)
		assert.Equal(t, "alice", gotUser.Username)

		user.Username = "alice_2"
		require.NoError(t, suite.user.Upsert(ctx, user))

		gotUser, userErr = suite.user.Get(ctx, user.ID)
		require.NoError(t, userErr)
		assert.Equal(t, "alice_2", gotUser.Username)

		_, userErr = suite.user.Get(ctx, 9999)
		require.ErrorIs(t, userErr, suite.userNF)
	})

	t.Run("chat crud", func(t *testing.T) {
		require.NoError(t, suite.chat.Add(ctx, 201))

		chatExists, chatErr := suite.chat.Exists(ctx, 201)
		require.NoError(t, chatErr)
		assert.True(t, chatExists)

		require.NoError(t, suite.chat.Remove(ctx, 201))

		chatExists, chatErr = suite.chat.Exists(ctx, 201)
		require.NoError(t, chatErr)
		assert.False(t, chatExists)

		chatErr = suite.chat.Remove(ctx, 201)
		require.ErrorIs(t, chatErr, suite.chatNF)
	})

	t.Run("link crud", func(t *testing.T) {
		ctx := context.Background()
		const chatOne = int64(301)
		const chatTwo = int64(302)
		const linkURL = "https://github.com/test/repo"

		require.NoError(t, suite.chat.Add(ctx, chatOne))
		require.NoError(t, suite.chat.Add(ctx, chatTwo))

		firstLink := domain.Link{URL: linkURL, ChatID: chatOne, Tags: []string{"go", "backend"}}
		require.NoError(t, suite.links.Add(ctx, firstLink))

		linkList, linkErr := suite.links.List(ctx, chatOne, nil)
		require.NoError(t, linkErr)
		require.Len(t, linkList, 1)
		assert.Equal(t, linkURL, linkList[0].URL)
		assert.Equal(t, []string{"backend", "go"}, linkList[0].Tags)

		tag := "go"
		filteredLinks, linkErr := suite.links.List(ctx, chatOne, &tag)
		require.NoError(t, linkErr)
		require.Len(t, filteredLinks, 1)
		assert.Equal(t, linkURL, filteredLinks[0].URL)

		linksByURL, linkErr := suite.links.FindByURL(ctx, linkURL)
		require.NoError(t, linkErr)
		require.Len(t, linksByURL, 1)
		assert.Equal(t, chatOne, linksByURL[0].ChatID)

		secondLink := domain.Link{URL: linkURL, ChatID: chatTwo, Tags: []string{"go"}}
		require.NoError(t, suite.links.Add(ctx, secondLink))

		linksByURL, linkErr = suite.links.FindByURL(ctx, linkURL)
		require.NoError(t, linkErr)
		require.Len(t, linksByURL, 2)

		all, linkErr := suite.links.ListAll(ctx)
		require.NoError(t, linkErr)
		require.Len(t, all, 2)

		require.NoError(t, suite.links.Remove(ctx, chatOne, linkURL))

		linksByURL, linkErr = suite.links.FindByURL(ctx, linkURL)
		require.NoError(t, linkErr)
		require.Len(t, linksByURL, 1)
		assert.Equal(t, chatTwo, linksByURL[0].ChatID)

		require.NoError(t, suite.links.Remove(ctx, chatTwo, linkURL))

		_, linkErr = suite.links.FindByURL(ctx, linkURL)
		require.ErrorIs(t, linkErr, suite.linkNF)

		linkErr = suite.links.Remove(ctx, chatTwo, linkURL)
		require.ErrorIs(t, linkErr, suite.linkNF)
	})

	t.Run("tag crud", func(t *testing.T) {
		ctx := context.Background()
		const chatID = int64(501)
		const linkURL = "https://github.com/test/tags"

		require.NoError(t, suite.chat.Add(ctx, chatID))
		require.NoError(t, suite.links.Add(ctx, domain.Link{URL: linkURL, ChatID: chatID}))

		require.NoError(t, suite.tags.Add(ctx, domain.Tag{ChatID: chatID, URL: linkURL, Name: "go"}))
		require.NoError(t, suite.tags.Add(ctx, domain.Tag{ChatID: chatID, URL: linkURL, Name: "backend"}))

		tags, tagErr := suite.tags.List(ctx, chatID, linkURL)
		require.NoError(t, tagErr)
		assert.Equal(t, []string{"backend", "go"}, tags)

		dupErr := suite.tags.Add(ctx, domain.Tag{ChatID: chatID, URL: linkURL, Name: "go"})
		require.ErrorIs(t, dupErr, suite.tagDup)

		require.NoError(t, suite.tags.Update(ctx, chatID, linkURL, "backend", "platform"))

		tags, tagErr = suite.tags.List(ctx, chatID, linkURL)
		require.NoError(t, tagErr)
		assert.Equal(t, []string{"go", "platform"}, tags)

		require.NoError(t, suite.tags.Remove(ctx, chatID, linkURL, "go"))

		tags, tagErr = suite.tags.List(ctx, chatID, linkURL)
		require.NoError(t, tagErr)
		assert.Equal(t, []string{"platform"}, tags)

		tagErr = suite.tags.Remove(ctx, chatID, linkURL, "missing")
		require.ErrorIs(t, tagErr, suite.tagNF)
	})

	t.Run("duplicate link", func(t *testing.T) {
		ctx := context.Background()
		const chatID = int64(401)
		const linkURL = "https://github.com/test/duplicate"

		require.NoError(t, suite.chat.Add(ctx, chatID))
		require.NoError(t, suite.links.Add(ctx, domain.Link{URL: linkURL, ChatID: chatID}))

		dupErr := suite.links.Add(ctx, domain.Link{URL: linkURL, ChatID: chatID})
		require.ErrorIs(t, dupErr, suite.duplicate)
	})

	t.Run("update with outbox is atomic", func(t *testing.T) {
		const chatID = int64(601)
		const linkURL = "https://github.com/test/outbox"
		startedAt := time.Date(2026, 4, 26, 10, 0, 0, 0, time.UTC)
		updatedAt := startedAt.Add(1 * time.Hour)
		rolledBackAt := updatedAt.Add(1 * time.Hour)

		txRepo, ok := suite.links.(domain.LinkOutboxRepository)
		require.True(t, ok, "link repo should support transactional outbox")

		require.NoError(t, suite.chat.Add(ctx, chatID))
		require.NoError(t, suite.links.Add(ctx, domain.Link{
			URL:       linkURL,
			ChatID:    chatID,
			UpdatedAt: startedAt,
		}))

		require.NoError(t, txRepo.UpdateWithOutbox(ctx, domain.Link{
			URL:       linkURL,
			ChatID:    chatID,
			UpdatedAt: updatedAt,
		}, domain.LinkUpdate{
			ID:          1,
			URL:         linkURL,
			Description: "updated",
			TgChatIDs:   []int64{chatID},
		}))

		list, listErr := suite.links.List(ctx, chatID, nil)
		require.NoError(t, listErr)
		require.Len(t, list, 1)
		assert.Equal(t, updatedAt.Unix(), list[0].UpdatedAt.Unix())

		var outboxCount int
		require.NoError(t, db.QueryRowContext(ctx, `SELECT COUNT(*) FROM outbox_events`).Scan(&outboxCount))
		assert.Equal(t, 1, outboxCount)

		_, dropErr := db.ExecContext(ctx, `DROP TABLE outbox_events`)
		require.NoError(t, dropErr)

		updateErr := txRepo.UpdateWithOutbox(ctx, domain.Link{
			URL:       linkURL,
			ChatID:    chatID,
			UpdatedAt: rolledBackAt,
		}, domain.LinkUpdate{
			ID:          2,
			URL:         linkURL,
			Description: "should rollback",
			TgChatIDs:   []int64{chatID},
		})
		require.Error(t, updateErr)

		list, listErr = suite.links.List(ctx, chatID, nil)
		require.NoError(t, listErr)
		require.Len(t, list, 1)
		assert.Equal(t, updatedAt.Unix(), list[0].UpdatedAt.Unix(), "link update must be rolled back when outbox write fails")
	})
}

func TestPostgresMigrate_IsIdempotent(t *testing.T) {
	ctx := context.Background()
	dsn, cleanup, err := postgresdb.Start(ctx)
	require.NoError(t, err)
	defer func() {
		_ = cleanup(ctx)
	}()

	db, err := postgres.Open(dsn)
	require.NoError(t, err)
	defer func() { _ = db.Close() }()

	require.NoError(t, postgres.Migrate(dsn))
	require.NoError(t, postgres.Migrate(dsn))
}
