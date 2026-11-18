package pkmnprices

import "iter"

// PageInfo describes a page-numbered response.
type PageInfo struct {
	Page       int `json:"page"`
	PerPage    int `json:"per_page"`
	Total      int `json:"total"`
	TotalPages int `json:"total_pages"`
	// NextCursor is set on the set, card and sealed lists, which also page by
	// keyset. Pass it as Cursor to read the next page without an offset. It
	// is empty on the last page, and on price-sorted or price-filtered lists,
	// which only page by number.
	NextCursor string `json:"next_cursor"`
}

// Page is one page of a page-numbered endpoint.
type Page[T any] struct {
	Data       []T      `json:"data"`
	Pagination PageInfo `json:"pagination"`
}

// CursorInfo describes a cursor-paginated response.
type CursorInfo struct {
	HasMore    bool   `json:"has_more"`
	NextCursor string `json:"next_cursor"`
	Count      int    `json:"count"`
}

// CursorPage is one page of a listings endpoint.
type CursorPage[T any] struct {
	Data       []T        `json:"data"`
	Pagination CursorInfo `json:"pagination"`
}

// iterateList walks the set, card and sealed lists. It follows the keyset
// cursor whenever the API hands one out, and falls back to page numbers on
// price-ordered lists, which have no cursor.
func iterateList[T any](
	page int,
	cursor string,
	fetch func(page int, cursor string) (*Page[T], error),
) iter.Seq2[T, error] {
	return func(yield func(T, error) bool) {
		page = max(page, 1)

		for {
			// A cursor replaces the page number: the API refuses both.
			requestPage := page
			if cursor != "" {
				requestPage = 0
			}

			result, err := fetch(requestPage, cursor)
			if err != nil {
				yieldError(yield, err)
				return
			}

			if !yieldItems(yield, result.Data) {
				return
			}

			info := result.Pagination
			if info.NextCursor != "" {
				cursor = info.NextCursor
				continue
			}

			// Under a cursor Page stays at 1, so only a page-number walk
			// can continue past an empty cursor.
			walkedByCursor := cursor != ""
			if walkedByCursor || page >= info.TotalPages || len(result.Data) == 0 {
				return
			}

			page++
		}
	}
}

// iteratePages walks a page-numbered endpoint from start.
func iteratePages[T any](
	start int,
	fetch func(page int) (*Page[T], error),
) iter.Seq2[T, error] {
	return func(yield func(T, error) bool) {
		for page := max(start, 1); ; page++ {
			result, err := fetch(page)
			if err != nil {
				yieldError(yield, err)
				return
			}

			if !yieldItems(yield, result.Data) {
				return
			}

			if page >= result.Pagination.TotalPages || len(result.Data) == 0 {
				return
			}
		}
	}
}

// iterateCursor walks a listings endpoint from cursor until it runs out.
func iterateCursor[T any](
	cursor string,
	fetch func(cursor string) (*CursorPage[T], error),
) iter.Seq2[T, error] {
	return func(yield func(T, error) bool) {
		for {
			result, err := fetch(cursor)
			if err != nil {
				yieldError(yield, err)
				return
			}

			if !yieldItems(yield, result.Data) {
				return
			}

			info := result.Pagination
			if !info.HasMore || info.NextCursor == "" {
				return
			}

			cursor = info.NextCursor
		}
	}
}

// yieldItems hands a page to the consumer one item at a time. It reports
// false when the consumer broke out of the loop.
func yieldItems[T any](yield func(T, error) bool, items []T) bool {
	for _, item := range items {
		if !yield(item, nil) {
			return false
		}
	}

	return true
}

// yieldError ends a walk by yielding the error that stopped it.
func yieldError[T any](yield func(T, error) bool, err error) {
	var zero T
	yield(zero, err)
}
