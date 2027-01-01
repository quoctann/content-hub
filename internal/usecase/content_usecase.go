package usecase

import (
	"context"
	"time"

	"github.com/quoctann/content-hub/internal/domain"
)

type contentUsecase struct {
	contentRepo    domain.ContentRepository
	contextTimeout time.Duration
}

func NewContentUsecase(c domain.ContentRepository, timeout time.Duration) domain.ContentUsecase {
	return &contentUsecase{
		contentRepo:    c,
		contextTimeout: timeout,
	}
}

func (u *contentUsecase) Create(ctx context.Context, content *domain.Content) error {
	ctx, cancel := context.WithTimeout(ctx, u.contextTimeout)
	defer cancel()
	if err := validateNewContent(content); err != nil {
		return err
	}
	return u.contentRepo.Create(ctx, content)
}

func (u *contentUsecase) Update(ctx context.Context, id int64, patch domain.ContentPatch) (*domain.Content, error) {
	ctx, cancel := context.WithTimeout(ctx, u.contextTimeout)
	defer cancel()
	if err := u.validatePatch(ctx, id, patch); err != nil {
		return nil, err
	}
	return u.contentRepo.Update(ctx, id, patch)
}

func (u *contentUsecase) Delete(ctx context.Context, id int64) error {
	ctx, cancel := context.WithTimeout(ctx, u.contextTimeout)
	defer cancel()
	return u.contentRepo.Delete(ctx, id)
}

func (u *contentUsecase) DeleteMany(ctx context.Context, ids []int64) error {
	ctx, cancel := context.WithTimeout(ctx, u.contextTimeout)
	defer cancel()
	return u.contentRepo.DeleteMany(ctx, ids)
}

func (u *contentUsecase) GetByID(ctx context.Context, id int64) (*domain.Content, error) {
	ctx, cancel := context.WithTimeout(ctx, u.contextTimeout)
	defer cancel()
	return u.contentRepo.GetByID(ctx, id)
}

func (u *contentUsecase) SetHidden(ctx context.Context, id int64, hidden bool) error {
	ctx, cancel := context.WithTimeout(ctx, u.contextTimeout)
	defer cancel()
	return u.contentRepo.SetHidden(ctx, id, hidden)
}

func (u *contentUsecase) Search(ctx context.Context, filter domain.SearchFilter, offset, limit int64) (*domain.ContentPage, error) {
	ctx, cancel := context.WithTimeout(ctx, u.contextTimeout)
	defer cancel()
	return u.contentRepo.Search(ctx, filter, offset, limit)
}
