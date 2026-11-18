package pkmnprices

import (
	"context"
	"fmt"
	"iter"
)

// SetsService reads Pokemon TCG sets.
type SetsService struct {
	client *Client
}

// SetRef names the set a card or sealed product belongs to.
type SetRef struct {
	ID   int64  `json:"id"`
	Name string `json:"name"`
}

// Set is one Pokemon TCG set in one language.
type Set struct {
	ID int64 `json:"id"`
	// TCGplayerID is nil for sets with no TCGplayer group, such as German and
	// Spanish sets.
	TCGplayerID *int64 `json:"tcg_player_id"`
	Name        string `json:"name"`
	Language    string `json:"language"`
	CardCount   *int   `json:"card_count"`
}

// SetListParams filters and pages the set list.
type SetListParams struct {
	// Name is a substring match.
	Name string
	// Language is spelled however you like: "German", "german" and "de" all
	// resolve to the same thing.
	Language string

	Page    int
	PerPage int
	// Cursor is the previous page's Pagination.NextCursor. It replaces Page:
	// send one or the other.
	Cursor string
}

func (p *SetListParams) query() query {
	q := query{}
	if p == nil {
		return q
	}

	q.text("name", p.Name)
	q.text("language", p.Language)
	q.integer("page", p.Page)
	q.integer("per_page", p.PerPage)
	q.text("cursor", p.Cursor)

	return q
}

// List returns one page of sets, 50 by default and 100 at most.
func (s *SetsService) List(ctx context.Context, params *SetListParams) (*Page[Set], error) {
	return getJSON[Page[Set]](ctx, s.client, request{path: "/v1/sets", query: params.query()})
}

// Get returns one set.
func (s *SetsService) Get(ctx context.Context, id int64) (*Set, error) {
	return getJSON[Set](ctx, s.client, request{path: fmt.Sprintf("/v1/sets/%d", id)})
}

// All walks every set that matches params, fetching pages as the loop needs
// them. A failed request is yielded as the last pair.
func (s *SetsService) All(ctx context.Context, params *SetListParams) iter.Seq2[Set, error] {
	filters := valueOrZero(params)

	return iterateList(filters.Page, filters.Cursor, func(page int, cursor string) (*Page[Set], error) {
		filters.Page, filters.Cursor = page, cursor

		return s.List(ctx, &filters)
	})
}

// valueOrZero copies optional params so an iterator can move through pages
// without writing to the caller's struct.
func valueOrZero[T any](params *T) T {
	if params == nil {
		var zero T
		return zero
	}

	return *params
}
