package grpcinfra

import (
	"context"
	"fmt"
	"strings"

	pb "link-tracker/api/grpc"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

type BotSender interface {
	SendMessage(chatID int64, text string, replyTo int) error
}

type BotService struct {
	pb.UnimplementedBotServiceServer

	sender BotSender
}

func NewBotService(sender BotSender) *BotService {
	return &BotService{sender: sender}
}

func (s *BotService) SendUpdate(_ context.Context, req *pb.LinkUpdate) (*pb.Empty, error) {
	if strings.TrimSpace(req.GetUrl()) == "" {
		return nil, invalidArgument("url is required")
	}
	if len(req.GetTgChatIds()) == 0 {
		return nil, invalidArgument("tg_chat_ids are required")
	}

	for _, chatID := range req.GetTgChatIds() {
		if err := s.sender.SendMessage(chatID, fmt.Sprintf("Обновление: %s", req.GetUrl()), 0); err != nil {
			return nil, internalError("send message", err)
		}
	}
	return &pb.Empty{}, nil
}

type grpcError struct {
	code codes.Code
	msg  string
}

func (e grpcError) Error() string {
	return e.msg
}

func (e grpcError) GRPCStatus() *status.Status {
	return status.New(e.code, e.msg)
}

func invalidArgument(msg string) error {
	return grpcError{code: codes.InvalidArgument, msg: msg}
}

func internalError(op string, err error) error {
	return grpcError{code: codes.Internal, msg: fmt.Sprintf("%s: %v", op, err)}
}
