package postgres

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/quoctann/content-hub/internal/domain"
)

type contentRepo struct {
	db *pgxpool.Pool
}

func NewContentRepo(db *pgxpool.Pool) domain.ContentRepository {
	return &contentRepo{
		db: db,
	}
}

// Create inserts c and overwrites it with the stored row, so database defaults
// such as id and timestamps are filled in.
func (r *contentRepo) Create(ctx context.Context, c *domain.Content) error {
	query := `
		INSERT INTO content (title, text_data, ocr_text, caption, link, file_name, type, created_at, updated_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, NOW(), NOW())
		RETURNING ` + contentColumns
	created, err := scanContent(r.db.QueryRow(ctx, query, c.Title, c.TextData, c.OCRText, c.Caption, c.Link, c.FileName, c.Type))
	if err != nil {
		return fmt.Errorf("failed to insert content: %w", err)
	}
	created.FileName = c.FileName
	*c = *created
	return nil
}

// contentColumns is the column list shared by every read.
const contentColumns = "id, title, text_data, ocr_text, caption, link, type, is_hidden, created_at, updated_at"

// contentFields lists the scan targets for contentColumns, in the same order.
func contentFields(c *domain.Content) []any {
	return []any{&c.ID, &c.Title, &c.TextData, &c.OCRText, &c.Caption, &c.Link, &c.Type, &c.IsHidden, &c.CreatedAt, &c.UpdatedAt}
}

func scanContent(row pgx.Row) (*domain.Content, error) {
	var c domain.Content
	if err := row.Scan(contentFields(&c)...); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, domain.ErrNotFound
		}
		return nil, err
	}
	return &c, nil
}

// Update writes only the columns set in patch, in a single statement, so it
// neither clobbers columns the caller did not send (file_name, concurrent
// edits to other fields) nor needs a read-modify-write round trip.
func (r *contentRepo) Update(ctx context.Context, id int64, patch domain.ContentPatch) (*domain.Content, error) {
	var sets []string
	var args []any
	set := func(column string, value any) {
		args = append(args, value)
		sets = append(sets, fmt.Sprintf("%s = $%d", column, len(args)))
	}
	if patch.Title.Set {
		set("title", patch.Title.Value)
	}
	if patch.TextData.Set {
		set("text_data", patch.TextData.Value)
	}
	if patch.OCRText.Set {
		set("ocr_text", patch.OCRText.Value)
	}
	if patch.Caption.Set {
		set("caption", patch.Caption.Value)
	}
	if patch.Link.Set {
		set("link", patch.Link.Value)
	}
	if patch.Type.Set {
		set("type", patch.Type.Value)
	}
	if patch.IsHidden.Set {
		set("is_hidden", patch.IsHidden.Value)
	}
	if len(sets) == 0 {
		return r.GetByID(ctx, id)
	}

	args = append(args, id)
	query := fmt.Sprintf(
		"UPDATE content SET %s, updated_at = NOW() WHERE id = $%d AND deleted_at IS NULL RETURNING %s",
		strings.Join(sets, ", "), len(args), contentColumns,
	)
	c, err := scanContent(r.db.QueryRow(ctx, query, args...))
	if err != nil {
		return nil, fmt.Errorf("failed to update content: %w", err)
	}
	return c, nil
}

func (r *contentRepo) Delete(ctx context.Context, id int64) error {
	query := `UPDATE content SET deleted_at = NOW(), updated_at = NOW() WHERE id = $1 AND deleted_at IS NULL`
	tag, err := r.db.Exec(ctx, query, id)
	if err != nil {
		return fmt.Errorf("failed to soft-delete content: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return fmt.Errorf("failed to soft-delete content %d: %w", id, domain.ErrNotFound)
	}
	return nil
}

func (r *contentRepo) DeleteMany(ctx context.Context, ids []int64) error {
	if len(ids) == 0 {
		return nil
	}
	query := `UPDATE content SET deleted_at = NOW(), updated_at = NOW() WHERE id = ANY($1) AND deleted_at IS NULL`
	_, err := r.db.Exec(ctx, query, ids)
	if err != nil {
		return fmt.Errorf("failed to bulk soft-delete content: %w", err)
	}
	return nil
}

func (r *contentRepo) GetByID(ctx context.Context, id int64) (*domain.Content, error) {
	query := "SELECT " + contentColumns + " FROM content WHERE id = $1 AND deleted_at IS NULL"
	c, err := scanContent(r.db.QueryRow(ctx, query, id))
	if err != nil {
		return nil, fmt.Errorf("failed to get content: %w", err)
	}
	return c, nil
}

func (r *contentRepo) SetHidden(ctx context.Context, id int64, hidden bool) error {
	query := `UPDATE content SET is_hidden = $1, updated_at = NOW() WHERE id = $2 AND deleted_at IS NULL`
	tag, err := r.db.Exec(ctx, query, hidden, id)
	if err != nil {
		return fmt.Errorf("failed to set hidden: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return fmt.Errorf("failed to set hidden on content %d: %w", id, domain.ErrNotFound)
	}
	return nil
}

// visibilityCondition returns the SQL fragment (if any) that enforces the
// requested visibility policy.
//
// Public API (IncludeHidden=false): always exclude hidden rows
//
// Admin API (IncludeHidden=true): respect VisibilityFilter:
//
//	"true": visible only
//	"false": hidden only
//	"": no restriction
func visibilityCondition(filter domain.SearchFilter) string {
	if !filter.IncludeHidden {
		return "c.is_hidden = false"
	}
	switch filter.VisibilityFilter {
	case "true":
		return "c.is_hidden = false"
	case "false":
		return "c.is_hidden = true"
	default:
		return ""
	}
}

func (r *contentRepo) Search(ctx context.Context, filter domain.SearchFilter, offset, limit int64) (*domain.ContentPage, error) {
	conditions := []string{"c.deleted_at IS NULL"}
	if visibility := visibilityCondition(filter); visibility != "" {
		conditions = append(conditions, visibility)
	}

	// The full-text arguments come first because fts numbers its placeholders
	// from $1.
	fts, hasFTS := buildSearchQuery(filter.Keywords, filter.MatchType)
	args := fts.args
	rank := "0.0"
	if hasFTS {
		rank = fts.rank
		conditions = append(conditions, fts.condition)
	}
	if filter.ContentType != "" {
		args = append(args, string(filter.ContentType))
		conditions = append(conditions, fmt.Sprintf("c.type = $%d", len(args)))
	}
	from := " FROM content c WHERE " + strings.Join(conditions, " AND ")

	var page domain.ContentPage
	if err := r.db.QueryRow(ctx, "SELECT COUNT(*)"+from, args...).Scan(&page.TotalCount); err != nil {
		return nil, fmt.Errorf("failed to count results: %w", err)
	}

	args = append(args, limit, offset)
	query := fmt.Sprintf("SELECT %s, %s AS rank%s%s LIMIT $%d OFFSET $%d",
		contentColumns, rank, from, contentOrderSQL(hasFTS), len(args)-1, len(args))
	rows, err := r.db.Query(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("search query failed: %w", err)
	}
	defer rows.Close()

	for rows.Next() {
		var c domain.Content
		if err := rows.Scan(append(contentFields(&c), &c.Rank)...); err != nil {
			return nil, fmt.Errorf("scan failed: %w", err)
		}
		page.Items = append(page.Items, c)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("failed to read search results: %w", err)
	}
	return &page, nil
}

func contentOrderSQL(hasFTS bool) string {
	if hasFTS {
		return " ORDER BY rank DESC, c.created_at DESC, c.id DESC"
	}
	return " ORDER BY c.created_at DESC, c.id DESC"
}
