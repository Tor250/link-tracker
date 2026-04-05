package grpcinfra

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"strings"
	"time"

	pb "link-tracker/api/grpc"
	"link-tracker/internal/domain"

	"google.golang.org/grpc/codes"
)

var errChatNotRegistered = errors.New("chat not registered")

type ScrapperService struct {
	pb.UnimplementedScrapperServiceServer

	links domain.LinkRepository
	chats domain.ChatRepository
}

func NewScrapperService(links domain.LinkRepository, chats domain.ChatRepository) *ScrapperService {
	return &ScrapperService{links: links, chats: chats}
}

func (s *ScrapperService) RegisterChat(_ context.Context, req *pb.RegisterChatRequest) (*pb.Empty, error) {
	if req.GetChatId() <= 0 {
		return nil, invalidArgument("chat_id must be positive")
	}
	if err := s.chats.Add(req.GetChatId()); err != nil {
		return nil, internalError("add chat", err)
	}
	return &pb.Empty{}, nil
}

func (s *ScrapperService) UnregisterChat(_ context.Context, req *pb.UnregisterChatRequest) (*pb.Empty, error) {
	if req.GetChatId() <= 0 {
		return nil, invalidArgument("chat_id must be positive")
	}
	if err := s.chats.Remove(req.GetChatId()); err != nil {
		return nil, notFound("remove chat", err)
	}
	return &pb.Empty{}, nil
}

func (s *ScrapperService) AddLink(ctx context.Context, req *pb.AddLinkRequest) (*pb.Empty, error) {
	chatID := req.GetChatId()
	link := strings.TrimSpace(req.GetLink())
	if chatID <= 0 {
		return nil, invalidArgument("chat_id must be positive")
	}
	if link == "" {
		return nil, invalidArgument("link is required")
	}
	if _, err := url.ParseRequestURI(link); err != nil {
		return nil, invalidArgument("invalid link format")
	}

	exists, existsErr := s.chats.Exists(chatID)
	if existsErr != nil {
		return nil, internalError("check chat", existsErr)
	}
	if !exists {
		return nil, notFound("chat", errChatNotRegistered)
	}

	existingLinks, listErr := s.links.List(ctx, chatID, nil)
	if listErr != nil {
		return nil, internalError("check duplicates", listErr)
	}
	for _, existing := range existingLinks {
		if existing.URL == link {
			return nil, alreadyExists("link", domain.ErrLinkAlreadyTracked)
		}
	}

	if err := s.links.Add(ctx, domain.Link{
		URL:       link,
		Tags:      req.GetTags(),
		ChatID:    chatID,
		UpdatedAt: time.Now().UTC(),
	}); err != nil {
		return nil, internalError("add link", err)
	}

	return &pb.Empty{}, nil
}

func (s *ScrapperService) RemoveLink(ctx context.Context, req *pb.RemoveLinkRequest) (*pb.Empty, error) {
	chatID := req.GetChatId()
	link := strings.TrimSpace(req.GetLink())
	if chatID <= 0 {
		return nil, invalidArgument("chat_id must be positive")
	}
	if link == "" {
		return nil, invalidArgument("link is required")
	}

	exists, existsErr := s.chats.Exists(chatID)
	if existsErr != nil {
		return nil, internalError("check chat", existsErr)
	}
	if !exists {
		return nil, notFound("chat", errChatNotRegistered)
	}

	if err := s.links.Remove(ctx, chatID, link); err != nil {
		return nil, notFound("remove link", err)
	}
	return &pb.Empty{}, nil
}

func (s *ScrapperService) ListLinks(ctx context.Context, req *pb.ListLinksRequest) (*pb.ListLinksResponse, error) {
	if req.GetChatId() <= 0 {
		return nil, invalidArgument("chat_id must be positive")
	}

	var tag *string
	if req.GetHasTag() {
		t := strings.TrimSpace(req.GetTag())
		if t != "" {
			tag = &t
		}
	}

	links, err := s.links.List(ctx, req.GetChatId(), tag)
	if err != nil {
		return nil, internalError("list links", err)
	}

	resp := &pb.ListLinksResponse{Links: make([]*pb.Link, 0, len(links))}
	for _, link := range links {
		updatedAtUnix := int64(0)
		if !link.UpdatedAt.IsZero() {
			updatedAtUnix = link.UpdatedAt.Unix()
		}
		resp.Links = append(resp.Links, &pb.Link{
			Url:           link.URL,
			Tags:          link.Tags,
			ChatId:        link.ChatID,
			UpdatedAtUnix: updatedAtUnix,
		})
	}

	return resp, nil
}

func notFound(op string, err error) error {
	return grpcError{code: codes.NotFound, msg: fmt.Sprintf("%s: %v", op, err)}
}

func alreadyExists(op string, err error) error {
	return grpcError{code: codes.AlreadyExists, msg: fmt.Sprintf("%s: %v", op, err)}
}
