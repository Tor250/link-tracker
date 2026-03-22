package grpcinfra_test

import (
	"context"
	"errors"
	"testing"

	pb "link-tracker/api/grpc"
	grpcinfra "link-tracker/internal/infrastructure/grpc"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

type mockSender struct {
	sent map[int64]string
	err  error
}

func (m *mockSender) SendMessage(chatID int64, text string, _ int) error {
	if m.err != nil {
		return m.err
	}
	if m.sent == nil {
		m.sent = make(map[int64]string)
	}
	m.sent[chatID] = text
	return nil
}

func TestBotService_SendUpdate_Success(t *testing.T) {
	t.Parallel()

	sender := &mockSender{}
	svc := grpcinfra.NewBotService(sender)

	_, err := svc.SendUpdate(context.Background(), &pb.LinkUpdate{
		Url:       "https://github.com/owner/repo",
		TgChatIds: []int64{1, 2},
	})
	require.NoError(t, err)
	assert.Equal(t, "Обновление: https://github.com/owner/repo", sender.sent[1])
	assert.Equal(t, "Обновление: https://github.com/owner/repo", sender.sent[2])
}

func TestBotService_SendUpdate_InvalidInput(t *testing.T) {
	t.Parallel()

	svc := grpcinfra.NewBotService(&mockSender{})

	_, err := svc.SendUpdate(context.Background(), &pb.LinkUpdate{})
	require.Error(t, err)
	assert.Equal(t, codes.InvalidArgument, status.Code(err))
}

func TestBotService_SendUpdate_SendFailure(t *testing.T) {
	t.Parallel()

	svc := grpcinfra.NewBotService(&mockSender{err: errors.New("send failed")})

	_, err := svc.SendUpdate(context.Background(), &pb.LinkUpdate{
		Url:       "https://github.com/owner/repo",
		TgChatIds: []int64{1},
	})
	require.Error(t, err)
	assert.Equal(t, codes.Internal, status.Code(err))
}
