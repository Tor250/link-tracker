package grpcinfra

import (
	"context"
	"net/url"
	"strings"
	"time"

	pb "link-tracker/api/grpc"
	"link-tracker/internal/domain"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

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
		return nil, status.Error(codes.InvalidArgument, "chat_id must be positive")
	}
	if err := s.chats.Add(req.GetChatId()); err != nil {
		return nil, status.Errorf(codes.Internal, "add chat: %v", err)
	}
	return &pb.Empty{}, nil
}

func (s *ScrapperService) UnregisterChat(_ context.Context, req *pb.UnregisterChatRequest) (*pb.Empty, error) {
	if req.GetChatId() <= 0 {
		return nil, status.Error(codes.InvalidArgument, "chat_id must be positive")
	}
	if err := s.chats.Remove(req.GetChatId()); err != nil {
		return nil, status.Errorf(codes.NotFound, "remove chat: %v", err)
	}
	return &pb.Empty{}, nil
}

func (s *ScrapperService) AddLink(_ context.Context, req *pb.AddLinkRequest) (*pb.Empty, error) {
	chatID := req.GetChatId()
	link := strings.TrimSpace(req.GetLink())
	if chatID <= 0 {
		return nil, status.Error(codes.InvalidArgument, "chat_id must be positive")
	}
	if link == "" {
		return nil, status.Error(codes.InvalidArgument, "link is required")
	}
	if _, err := url.ParseRequestURI(link); err != nil {
		return nil, status.Error(codes.InvalidArgument, "invalid link format")
	}

	exists, err := s.chats.Exists(chatID)
	if err != nil {
		return nil, status.Errorf(codes.Internal, "check chat: %v", err)
	}
	if !exists {
		return nil, status.Error(codes.NotFound, "chat not registered")
	}

	if err := s.links.Add(domain.Link{
		URL:       link,
		Tags:      req.GetTags(),
		ChatID:    chatID,
		UpdatedAt: time.Now().UTC(),
	}); err != nil {
		return nil, status.Errorf(codes.Internal, "add link: %v", err)
	}

	return &pb.Empty{}, nil
}

func (s *ScrapperService) RemoveLink(_ context.Context, req *pb.RemoveLinkRequest) (*pb.Empty, error) {
	chatID := req.GetChatId()
	link := strings.TrimSpace(req.GetLink())
	if chatID <= 0 {
		return nil, status.Error(codes.InvalidArgument, "chat_id must be positive")
	}
	if link == "" {
		return nil, status.Error(codes.InvalidArgument, "link is required")
	}

	exists, err := s.chats.Exists(chatID)
	if err != nil {
		return nil, status.Errorf(codes.Internal, "check chat: %v", err)
	}
	if !exists {
		return nil, status.Error(codes.NotFound, "chat not registered")
	}

	if err := s.links.Remove(chatID, link); err != nil {
		return nil, status.Errorf(codes.NotFound, "remove link: %v", err)
	}
	return &pb.Empty{}, nil
}

func (s *ScrapperService) ListLinks(_ context.Context, req *pb.ListLinksRequest) (*pb.ListLinksResponse, error) {
	if req.GetChatId() <= 0 {
		return nil, status.Error(codes.InvalidArgument, "chat_id must be positive")
	}

	var tag *string
	if req.GetHasTag() {
		t := strings.TrimSpace(req.GetTag())
		if t != "" {
			tag = &t
		}
	}

	links, err := s.links.List(req.GetChatId(), tag)
	if err != nil {
		return nil, status.Errorf(codes.Internal, "list links: %v", err)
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
