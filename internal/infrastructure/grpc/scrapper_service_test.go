package grpcinfra_test

import (
	"context"
	"testing"

	pb "link-tracker/api/grpc"
	grpcinfra "link-tracker/internal/infrastructure/grpc"
	"link-tracker/internal/infrastructure/repository"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

func TestScrapperService_AddListRemoveFlow(t *testing.T) {
	t.Parallel()

	linkRepo := repository.NewInMemoryLinkRepo()
	chatRepo := repository.NewInMemoryChatRepo()
	svc := grpcinfra.NewScrapperService(linkRepo, chatRepo)
	ctx := context.Background()

	_, err := svc.RegisterChat(ctx, &pb.RegisterChatRequest{ChatId: 1})
	require.NoError(t, err)

	_, err = svc.AddLink(ctx, &pb.AddLinkRequest{
		ChatId: 1,
		Link:   "https://github.com/owner/repo",
		Tags:   []string{"work"},
	})
	require.NoError(t, err)

	listResp, err := svc.ListLinks(ctx, &pb.ListLinksRequest{ChatId: 1})
	require.NoError(t, err)
	require.Len(t, listResp.GetLinks(), 1)
	assert.Equal(t, "https://github.com/owner/repo", listResp.GetLinks()[0].GetUrl())

	_, err = svc.RemoveLink(ctx, &pb.RemoveLinkRequest{ChatId: 1, Link: "https://github.com/owner/repo"})
	require.NoError(t, err)

	listResp, err = svc.ListLinks(ctx, &pb.ListLinksRequest{ChatId: 1})
	require.NoError(t, err)
	assert.Empty(t, listResp.GetLinks())
}

func TestScrapperService_AddLink_InvalidURL(t *testing.T) {
	t.Parallel()

	linkRepo := repository.NewInMemoryLinkRepo()
	chatRepo := repository.NewInMemoryChatRepo()
	svc := grpcinfra.NewScrapperService(linkRepo, chatRepo)
	ctx := context.Background()

	_, err := svc.RegisterChat(ctx, &pb.RegisterChatRequest{ChatId: 1})
	require.NoError(t, err)

	_, err = svc.AddLink(ctx, &pb.AddLinkRequest{ChatId: 1, Link: "not-a-url"})
	require.Error(t, err)
	assert.Equal(t, codes.InvalidArgument, status.Code(err))
}

func TestScrapperService_RemoveLink_UnknownChat(t *testing.T) {
	t.Parallel()

	linkRepo := repository.NewInMemoryLinkRepo()
	chatRepo := repository.NewInMemoryChatRepo()
	svc := grpcinfra.NewScrapperService(linkRepo, chatRepo)
	ctx := context.Background()

	_, err := svc.RemoveLink(ctx, &pb.RemoveLinkRequest{ChatId: 999, Link: "https://github.com/owner/repo"})
	require.Error(t, err)
	assert.Equal(t, codes.NotFound, status.Code(err))
}

func TestScrapperService_AddLink_Duplicate(t *testing.T) {
	t.Parallel()

	linkRepo := repository.NewInMemoryLinkRepo()
	chatRepo := repository.NewInMemoryChatRepo()
	svc := grpcinfra.NewScrapperService(linkRepo, chatRepo)
	ctx := context.Background()

	_, err := svc.RegisterChat(ctx, &pb.RegisterChatRequest{ChatId: 1})
	require.NoError(t, err)

	_, err = svc.AddLink(ctx, &pb.AddLinkRequest{
		ChatId: 1,
		Link:   "https://github.com/owner/repo",
	})
	require.NoError(t, err)

	_, err = svc.AddLink(ctx, &pb.AddLinkRequest{
		ChatId: 1,
		Link:   "https://github.com/owner/repo",
	})
	require.Error(t, err)
	assert.Equal(t, codes.AlreadyExists, status.Code(err))
}
