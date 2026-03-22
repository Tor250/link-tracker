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

type BotGRPCClient struct {
	conn    *grpc.ClientConn
	client  pb.BotServiceClient
	timeout time.Duration
}

func NewBotGRPCClient(addr string) (*BotGRPCClient, error) {
	conn, err := grpc.Dial(addr, grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		return nil, fmt.Errorf("dial bot grpc: %w", err)
	}

	return &BotGRPCClient{
		conn:    conn,
		client:  pb.NewBotServiceClient(conn),
		timeout: 5 * time.Second,
	}, nil
}

func (c *BotGRPCClient) Close() error {
	if c.conn == nil {
		return nil
	}
	return c.conn.Close()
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
	return err
}
