package client

import (
	"context"
	"fmt"
	"time"

	pb "link-tracker/api/grpc"
	"link-tracker/internal/domain"

	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
)

const defaultRPCClientTimeout = 5 * time.Second

type BotGRPCClient struct {
	conn    *grpc.ClientConn
	client  pb.BotServiceClient
	timeout time.Duration
}

func NewBotGRPCClient(addr string) (*BotGRPCClient, error) {
	conn, err := grpc.NewClient(addr, grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		return nil, fmt.Errorf("dial bot grpc: %w", err)
	}

	return &BotGRPCClient{
		conn:    conn,
		client:  pb.NewBotServiceClient(conn),
		timeout: defaultRPCClientTimeout,
	}, nil
}

func (c *BotGRPCClient) Close() error {
	if c.conn == nil {
		return nil
	}
	if err := c.conn.Close(); err != nil {
		return fmt.Errorf("close bot grpc: %w", err)
	}
	return nil
}

func (c *BotGRPCClient) Notify(ctx context.Context, update domain.LinkUpdate) error {
	if ctx == nil {
		ctx = context.Background()
	}

	rpcCtx, cancel := context.WithTimeout(ctx, c.timeout)
	defer cancel()

	_, err := c.client.SendUpdate(rpcCtx, &pb.LinkUpdate{
		Id:          update.ID,
		Url:         update.URL,
		Description: update.Description,
		TgChatIds:   update.TgChatIDs,
	})
	if err != nil {
		return fmt.Errorf("send update: %w", err)
	}
	return nil
}
