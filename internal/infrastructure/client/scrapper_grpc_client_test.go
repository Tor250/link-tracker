package client_test

import (
	"context"
	"net"
	"testing"

	pb "link-tracker/api/grpc"
	"link-tracker/internal/domain"
	"link-tracker/internal/infrastructure/client"
	grpcinfra "link-tracker/internal/infrastructure/grpc"
	"link-tracker/internal/infrastructure/repository"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc"
)

type botSender struct {
	sent map[int64]string
}

func (s *botSender) SendMessage(chatID int64, text string, _ int) error {
	if s.sent == nil {
		s.sent = make(map[int64]string)
	}
	s.sent[chatID] = text
	return nil
}

func TestScrapperGRPCClient_Flow(t *testing.T) {
	t.Parallel()

	lis, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)

	grpcServer := grpc.NewServer()
	pb.RegisterScrapperServiceServer(
		grpcServer,
		grpcinfra.NewScrapperService(repository.NewInMemoryLinkRepo(), repository.NewInMemoryChatRepo()),
	)
	go func() {
		_ = grpcServer.Serve(lis)
	}()
	defer grpcServer.Stop()
	defer lis.Close()

	c, err := client.NewScrapperGRPCClient(lis.Addr().String())
	require.NoError(t, err)
	defer c.Close()

	err = c.RegisterChat(context.Background(), 1)
	require.NoError(t, err)

	err = c.AddLink("https://github.com/owner/repo", []string{"work"}, 1)
	require.NoError(t, err)

	links, err := c.ListLinks(1, nil)
	require.NoError(t, err)
	require.Len(t, links, 1)
	assert.Equal(t, "https://github.com/owner/repo", links[0].URL)

	err = c.RemoveLink("https://github.com/owner/repo", 1)
	require.NoError(t, err)

	links, err = c.ListLinks(1, nil)
	require.NoError(t, err)
	assert.Empty(t, links)
}

func TestScrapperGRPCClient_AddLink_InvalidURL(t *testing.T) {
	t.Parallel()

	lis, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)

	grpcServer := grpc.NewServer()
	pb.RegisterScrapperServiceServer(
		grpcServer,
		grpcinfra.NewScrapperService(repository.NewInMemoryLinkRepo(), repository.NewInMemoryChatRepo()),
	)
	go func() {
		_ = grpcServer.Serve(lis)
	}()
	defer grpcServer.Stop()
	defer lis.Close()

	c, err := client.NewScrapperGRPCClient(lis.Addr().String())
	require.NoError(t, err)
	defer c.Close()

	err = c.RegisterChat(context.Background(), 1)
	require.NoError(t, err)

	err = c.AddLink("not-a-url", nil, 1)
	require.Error(t, err)
}

func TestScrapperGRPCClient_AddLink_Duplicate(t *testing.T) {
	t.Parallel()

	lis, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)

	grpcServer := grpc.NewServer()
	pb.RegisterScrapperServiceServer(
		grpcServer,
		grpcinfra.NewScrapperService(repository.NewInMemoryLinkRepo(), repository.NewInMemoryChatRepo()),
	)
	go func() {
		_ = grpcServer.Serve(lis)
	}()
	defer grpcServer.Stop()
	defer lis.Close()

	c, err := client.NewScrapperGRPCClient(lis.Addr().String())
	require.NoError(t, err)
	defer c.Close()

	err = c.RegisterChat(context.Background(), 1)
	require.NoError(t, err)

	err = c.AddLink("https://github.com/owner/repo", nil, 1)
	require.NoError(t, err)

	err = c.AddLink("https://github.com/owner/repo", nil, 1)
	require.ErrorIs(t, err, domain.ErrLinkAlreadyTracked)
}

func TestBotGRPCClient_Notify(t *testing.T) {
	t.Parallel()

	s := &botSender{}
	lis, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)

	grpcServer := grpc.NewServer()
	pb.RegisterBotServiceServer(grpcServer, grpcinfra.NewBotService(s))
	go func() {
		_ = grpcServer.Serve(lis)
	}()
	defer grpcServer.Stop()
	defer lis.Close()

	c, err := client.NewBotGRPCClient(lis.Addr().String())
	require.NoError(t, err)
	defer c.Close()

	err = c.Notify(context.Background(), domain.LinkUpdate{
		URL:       "https://github.com/owner/repo",
		TgChatIDs: []int64{1},
	})
	require.NoError(t, err)
	assert.Equal(t, "Обновление: https://github.com/owner/repo", s.sent[1])
}
