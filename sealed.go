package pkmnprices

import (
	"context"
	"fmt"
	"iter"
)

// SealedService reads sealed products such as booster boxes and Elite Trainer
// Boxes. Pro plan and up.
type SealedService struct {
	client *Client

	// Listings serves sold eBay comps and live Cardmarket and TCGplayer
	// offers for a sealed product.
	Listings *SealedListingsService
}

// SealedSummary is a sealed product as the list returns it, without prices.
type SealedSummary struct {
	ID          int64  `json:"id"`
	TCGplayerID *int64 `json:"tcg_player_id"`
	Name        string `json:"name"`
	ImageURL    string `json:"image_url"`
	Set         SetRef `json:"set"`
}

// Sealed is a sealed product with its current prices.
type Sealed struct {
	SealedSummary

	// CardmarketURL and CardmarketProductID are empty until the product has
	// been mapped to its Cardmarket product.
	CardmarketURL       string `json:"cardmarket_url"`
	CardmarketProductID *int64 `json:"cardmarket_product_id"`
	// CardmarketAvailableItems is Cardmarket's "Available items" count for
	// the product, all languages together. It can be higher than what
	// Sealed.Listings.Cardmarket returns, which holds only the offers in the
	// set's own language. Nil until the product is mapped and the count has
	// been read.
	CardmarketAvailableItems *int    `json:"cardmarket_available_items"`
	Prices                   []Price `json:"prices"`
	// Barcodes are the product's UPC/EAN codes as 13-digit GTINs. Empty when
	// none are recorded.
	Barcodes []string `json:"barcodes"`
}

// SealedListParams filters, sorts and pages the sealed product list.
type SealedListParams struct {
	SetID       int64
	TCGplayerID int64
	// Name is a substring match.
	Name     string
	Language string
	// Barcode is a UPC-A, EAN-13 or GTIN-14 code as scanned; spaces and
	// dashes are ignored. Several products can share one code. A code with a
	// bad check digit is a 400, and Barcode can't be combined with MinPrice,
	// MaxPrice, a price Sort or Cursor.
	Barcode string
	// Currency is "usd" or "eur".
	Currency string
	MinPrice float64
	MaxPrice float64
	// Sort is SortPriceAsc or SortPriceDesc. The default order is by ID.
	Sort Sort

	Page    int
	PerPage int
	// Cursor is the previous page's Pagination.NextCursor. It replaces Page:
	// send one or the other. A list filtered or sorted by price has no
	// cursor and refuses one with a 400.
	Cursor string
}

func (p *SealedListParams) query() query {
	q := query{}
	if p == nil {
		return q
	}

	q.id("set_id", p.SetID)
	q.id("tcg_player_id", p.TCGplayerID)
	q.text("name", p.Name)
	q.text("language", p.Language)
	q.text("barcode", p.Barcode)
	q.text("currency", p.Currency)
	q.decimal("min_price", p.MinPrice)
	q.decimal("max_price", p.MaxPrice)
	q.text("sort", string(p.Sort))
	q.integer("page", p.Page)
	q.integer("per_page", p.PerPage)
	q.text("cursor", p.Cursor)

	return q
}

// List returns one page of sealed products, 50 by default and 100 at most.
// List results carry no prices; use Get for a product's prices.
func (s *SealedService) List(ctx context.Context, params *SealedListParams) (*Page[SealedSummary], error) {
	return getJSON[Page[SealedSummary]](ctx, s.client, request{path: "/v1/sealed", query: params.query()})
}

// Get returns one sealed product with its prices.
func (s *SealedService) Get(ctx context.Context, id int64, params *GetParams) (*Sealed, error) {
	return getJSON[Sealed](ctx, s.client, request{
		path:  fmt.Sprintf("/v1/sealed/%d", id),
		query: params.query(),
	})
}

// All walks every sealed product that matches params, fetching pages as the
// loop needs them. A failed request is yielded as the last pair.
func (s *SealedService) All(ctx context.Context, params *SealedListParams) iter.Seq2[SealedSummary, error] {
	filters := valueOrZero(params)

	return iterateList(filters.Page, filters.Cursor, func(page int, cursor string) (*Page[SealedSummary], error) {
		filters.Page, filters.Cursor = page, cursor

		return s.List(ctx, &filters)
	})
}

// PriceHistory returns one page of a sealed product's daily prices.
func (s *SealedService) PriceHistory(
	ctx context.Context,
	id int64,
	params *PriceHistoryParams,
) (*Page[PriceHistoryPoint], error) {
	return getJSON[Page[PriceHistoryPoint]](ctx, s.client, request{
		path:  fmt.Sprintf("/v1/sealed/%d/prices/history", id),
		query: params.query(),
	})
}

// PriceHistoryAll walks every row of a sealed product's price history in the
// window.
func (s *SealedService) PriceHistoryAll(
	ctx context.Context,
	id int64,
	params *PriceHistoryParams,
) iter.Seq2[PriceHistoryPoint, error] {
	filters := valueOrZero(params)

	return iteratePages(filters.Page, func(page int) (*Page[PriceHistoryPoint], error) {
		filters.Page = page

		return s.PriceHistory(ctx, id, &filters)
	})
}
