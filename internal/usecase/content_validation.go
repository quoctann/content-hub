package usecase

import (
	"context"
	"net/url"
	"strings"

	"github.com/quoctann/content-hub/internal/domain"
)

var (
	errInvalidLink = &domain.ValidationError{Message: "link must be an http or https URL"}
	errEmptyText   = &domain.ValidationError{Message: "text content requires text_data"}
)

func validateNewContent(c *domain.Content) error {
	if !validLink(c.Link) {
		return errInvalidLink
	}
	if c.Type == domain.Text && isBlank(c.TextData) {
		return errEmptyText
	}
	return nil
}

// validatePatch checks only what the patch changes, so an old row that breaks a
// rule can still have its other fields edited.
func (u *contentUsecase) validatePatch(ctx context.Context, id int64, patch domain.ContentPatch) error {
	if patch.Link.Set && !validLink(patch.Link.Value) {
		return errInvalidLink
	}

	clearsText := patch.TextData.Set && isBlank(patch.TextData.Value)
	becomesText := patch.Type.Set && patch.Type.Value == domain.Text
	switch {
	case clearsText && becomesText:
		return errEmptyText
	case clearsText && !patch.Type.Set:
		current, err := u.contentRepo.GetByID(ctx, id)
		if err != nil {
			return err
		}
		if current.Type == domain.Text {
			return errEmptyText
		}
	case becomesText && !patch.TextData.Set:
		current, err := u.contentRepo.GetByID(ctx, id)
		if err != nil {
			return err
		}
		if isBlank(current.TextData) {
			return errEmptyText
		}
	}
	return nil
}

// validLink accepts a missing link: not every content type has one.
func validLink(link *string) bool {
	if link == nil || *link == "" {
		return true
	}
	u, err := url.Parse(*link)
	return err == nil && (u.Scheme == "http" || u.Scheme == "https") && u.Host != ""
}

func isBlank(s *string) bool { return s == nil || strings.TrimSpace(*s) == "" }
