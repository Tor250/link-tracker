package client

import (
	"context"
	"fmt"
	"time"

	pb "link-tracker/api/grpc"
	"link-tracker/internal/domain"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/status"
)

type ScrapperGRPCClient struct {
	conn    *grpc.ClientConn
	client  pb.ScrapperServiceClient
	timeout time.Duration
}

func NewScrapperGRPCClient(addr string) (*ScrapperGRPCClient, error) {
	conn, err := grpc.NewClient(addr, grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		return nil, fmt.Errorf("dial scrapper grpc: %w", err)
	}

	return &ScrapperGRPCClient{
		conn:    conn,
		client:  pb.NewScrapperServiceClient(conn),
		timeout: defaultRPCClientTimeout,
	}, nil
}

func (c *ScrapperGRPCClient) Close() error {
	if c.conn == nil {
		return nil
	}
	if err := c.conn.Close(); err != nil {
		return fmt.Errorf("close scrapper grpc: %w", err)
	}
	return nil
}

func (c *ScrapperGRPCClient) RegisterChat(ctx context.Context, chatID int64) error {
	if ctx == nil {
		ctx = context.Background()
	}
	ctx, cancel := context.WithTimeout(ctx, c.timeout)
	defer cancel()

	_, err := c.client.RegisterChat(ctx, &pb.RegisterChatRequest{ChatId: chatID})
	if err != nil {
		if status.Code(err) == codes.AlreadyExists {
			return nil
		}
		return fmt.Errorf("register chat: %w", err)
	}
	return nil
}

func (c *ScrapperGRPCClient) AddLink(linkURL string, tags []string, chatID int64) error {
	ctx, cancel := context.WithTimeout(context.Background(), c.timeout)
	defer cancel()

	_, err := c.client.AddLink(ctx, &pb.AddLinkRequest{
		Link:   linkURL,
		Tags:   tags,
		ChatId: chatID,
	})
	if err != nil {
		if status.Code(err) == codes.AlreadyExists {
			return domain.ErrLinkAlreadyTracked
		}
		return fmt.Errorf("add link: %w", err)
	}
	return nil
}

func (c *ScrapperGRPCClient) RemoveLink(linkURL string, chatID int64) error {
	ctx, cancel := context.WithTimeout(context.Background(), c.timeout)
	defer cancel()

	_, err := c.client.RemoveLink(ctx, &pb.RemoveLinkRequest{
		Link:   linkURL,
		ChatId: chatID,
	})
	if err != nil {
		return fmt.Errorf("remove link: %w", err)
	}
	return nil
}

func (c *ScrapperGRPCClient) ListLinks(chatID int64, tag *string) ([]domain.Link, error) {
	ctx, cancel := context.WithTimeout(context.Background(), c.timeout)
	defer cancel()

	req := &pb.ListLinksRequest{ChatId: chatID}
	if tag != nil {
		req.HasTag = true
		req.Tag = *tag
	}

	resp, err := c.client.ListLinks(ctx, req)
	if err != nil {
		return nil, fmt.Errorf("list links: %w", err)
	}

	links := make([]domain.Link, 0, len(resp.GetLinks()))
	for _, link := range resp.GetLinks() {
		updatedAt := time.Time{}
		if link.GetUpdatedAtUnix() > 0 {
			updatedAt = time.Unix(link.GetUpdatedAtUnix(), 0).UTC()
		}

		links = append(links, domain.Link{
			URL:       link.GetUrl(),
			Tags:      link.GetTags(),
			ChatID:    link.GetChatId(),
			UpdatedAt: updatedAt,
		})
	}

	return links, nil
}
