package user

import (
	"context"
	"fmt"
	"uuid"
)

type Service struct {
	repo *Repo
}

func NewService(repo *Repo) *Service {
	return &Service{
		repo: repo,
	}
}

func (s *Service) get(ctx context.Context, uid uuid.UUID) (User, error) {
	user, err := s.repo.Get(ctx, uid)
	if err != nil {
		return User{}, fmt.Errorf("userService.getUser: %w", err)
	}
	return user, nil
}
