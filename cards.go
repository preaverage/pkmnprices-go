package pkmnprices

import (
	"context"
	"fmt"
	"iter"
)

// CardsService reads cards, their prices and everything derived from them.
type CardsService struct {
	client *Client

	// Listings serves sold eBay comps and live Cardmarket and TCGplayer
	// offers for a card.
	Listings *CardListingsService
}

// Sort orders a list or a listings feed. Each endpoint accepts a subset:
// the card and sealed lists take the price sorts, eBay comps the date and
// price sorts, Cardmarket offers the price sorts, and TCGplayer offers the
// price and total sorts.
type Sort string

const (
	SortPriceAsc  Sort = "price_asc"
	SortPriceDesc Sort = "price_desc"
	SortDateAsc   Sort = "date_asc"
	SortDateDesc  Sort = "date_desc"
	// The total sorts order TCGplayer offers by price plus shipping, which is
	// how TCGplayer's own site orders them, so SortTotalAsc puts the true
	// cheapest offer first.
	SortTotalAsc  Sort = "total_asc"
	SortTotalDesc Sort = "total_desc"
)

// Price is the current market price for one source, condition and variant.
type Price struct {
	// Source is "tcgplayer" or "cardmarket". eBay is not a price source: its
	// sold comps are individual sales, served by the eBay listings methods.
	Source string `json:"source"`
	// Currency is "USD" or "EUR". Read it per price and never convert.
	Currency    string   `json:"currency"`
	Condition   string   `json:"condition"`
	Variant     string   `json:"variant"`
	MarketPrice *float64 `json:"market_price"`
	CreatedAt   string   `json:"created_at"`
}

// CardSummary is a card as the list returns it, without prices.
type CardSummary struct {
	ID int64 `json:"id"`
	// TCGplayerID is nil for cards with no TCGplayer product, such as German
	// and Spanish cards.
	TCGplayerID    *int64 `json:"tcg_player_id"`
	Name           string `json:"name"`
	ImageURL       string `json:"image_url"`
	Number         string `json:"number"`
	TotalSetNumber string `json:"total_set_number"`
	Rarity         string `json:"rarity"`
	// Pattern is the foil pattern of this printing, such as "Poke Ball
	// Pattern" or "Cosmos Holo".
	Pattern string `json:"pattern"`
	// Stamp is a stamp or promotional release, such as "GYM" or "Costco
	// Exclusive".
	Stamp string `json:"stamp"`
	// StampNumber is the number printed inside the stamp on Battle Academy
	// deck cards, such as "15".
	StampNumber string `json:"stamp_number"`
	// Distribution is how this copy was handed out, such as "Staff".
	Distribution string `json:"distribution"`
	// Placement is the result a prize copy was awarded for, such as "1st
	// Place" or "Top 16".
	Placement string `json:"placement"`
	Artist    string `json:"artist"`
	HP        *int   `json:"hp"`
	Set       SetRef `json:"set"`
}

// Card is a card with its attributes and current prices.
type Card struct {
	CardSummary

	// CardmarketURL and CardmarketProductID are empty until the card has
	// been mapped to its Cardmarket product.
	CardmarketURL       string `json:"cardmarket_url"`
	CardmarketProductID *int64 `json:"cardmarket_product_id"`
	// CardmarketAvailableItems is Cardmarket's "Available items" count for
	// the product: every language, condition and printing together, so an
	// English card and its German or Spanish print share one number. It is
	// nil when the card is not mapped or the count has not been read yet,
	// which is not the same as zero.
	CardmarketAvailableItems *int     `json:"cardmarket_available_items"`
	Stage                    string   `json:"stage"`
	CardType                 string   `json:"card_type"`
	Weakness                 string   `json:"weakness"`
	Resistance               string   `json:"resistance"`
	RetreatCost              *int     `json:"retreat_cost"`
	EnergyType               []string `json:"energy_type"`
	Ability                  string   `json:"ability"`
	FlavorText               string   `json:"flavor_text"`
	Attacks                  []string `json:"attacks"`
	Prices                   []Price  `json:"prices"`
}

// MarkerCount is one value of a card marker and how many cards carry it.
type MarkerCount struct {
	// Value is spelled as it appears on cards and as the filter expects it.
	Value string `json:"value"`
	Cards int    `json:"cards"`
}

// CardMarkers lists every value the Pattern, Stamp, Distribution and Placement
// card filters accept, most common first.
type CardMarkers struct {
	Patterns      []MarkerCount `json:"patterns"`
	Stamps        []MarkerCount `json:"stamps"`
	Distributions []MarkerCount `json:"distributions"`
	Placements    []MarkerCount `json:"placements"`
}

// PriceHistoryPoint is one day of prices for one source, condition and
// variant.
type PriceHistoryPoint struct {
	Date      string   `json:"date"`
	Source    string   `json:"source"`
	Currency  string   `json:"currency"`
	Condition string   `json:"condition"`
	Variant   string   `json:"variant"`
	Avg       *float64 `json:"avg"`
	Low       *float64 `json:"low"`
	High      *float64 `json:"high"`
}

// SalesVolumePoint is one day of eBay sold comps for a card, per currency,
// variant and graded.
type SalesVolumePoint struct {
	Date     string `json:"date"`
	Currency string `json:"currency"`
	// Variant is the printing the sales were filed under. It is empty when
	// the listing title did not narrow the sale to one printing; keep that
	// bucket apart from named ones.
	Variant string `json:"variant"`
	// Graded marks slabs, as against raw cards.
	Graded bool `json:"graded"`
	// Sales counts every sold comp that day.
	Sales int `json:"sales"`
	// PricedSales counts the sales that went into Median: all of them except
	// accepted Best Offers, whose listed price can differ from what the buyer
	// paid.
	PricedSales int      `json:"priced_sales"`
	Median      *float64 `json:"median"`
}

// CardListParams filters, sorts and pages the card list.
type CardListParams struct {
	// Name is a substring match.
	Name        string
	SetID       int64
	TCGplayerID int64
	// Number ignores leading zeros, so "54" finds "054".
	Number         string
	TotalSetNumber string
	// Rarity matches exactly as spelled in responses, such as "Double Rare".
	Rarity string

	// The four marker filters match exactly as spelled in responses.
	// [CardsService.Markers] lists every value they accept.
	Pattern      string
	Stamp        string
	Distribution string
	Placement    string

	Stage      string
	CardType   string
	Weakness   string
	EnergyType string
	// Artist is a case-insensitive substring match on the illustrator's name.
	Artist string
	// HP matches exactly.
	HP int

	// Language defaults to every language the plan includes. The free plan is
	// English only.
	Language string
	// Currency is "usd" or "eur".
	Currency  string
	Condition string
	Variant   string
	Grader    string
	Grade     string
	MinPrice  float64
	MaxPrice  float64
	// Sort is SortPriceAsc or SortPriceDesc. The default order is by ID.
	Sort Sort

	Page    int
	PerPage int
	// Cursor is the previous page's Pagination.NextCursor. It replaces Page:
	// send one or the other. A list filtered or sorted by price has no
	// cursor and refuses one with a 400.
	Cursor string
}

func (p *CardListParams) query() query {
	q := query{}
	if p == nil {
		return q
	}

	q.text("name", p.Name)
	q.id("set_id", p.SetID)
	q.id("tcg_player_id", p.TCGplayerID)
	q.text("number", p.Number)
	q.text("total_set_number", p.TotalSetNumber)
	q.text("rarity", p.Rarity)
	q.text("pattern", p.Pattern)
	q.text("stamp", p.Stamp)
	q.text("distribution", p.Distribution)
	q.text("placement", p.Placement)
	q.text("stage", p.Stage)
	q.text("card_type", p.CardType)
	q.text("weakness", p.Weakness)
	q.text("energy_type", p.EnergyType)
	q.text("artist", p.Artist)
	q.integer("hp", p.HP)
	q.text("language", p.Language)
	q.text("currency", p.Currency)
	q.text("condition", p.Condition)
	q.text("variant", p.Variant)
	q.text("grader", p.Grader)
	q.text("grade", p.Grade)
	q.decimal("min_price", p.MinPrice)
	q.decimal("max_price", p.MaxPrice)
	q.text("sort", string(p.Sort))
	q.integer("page", p.Page)
	q.integer("per_page", p.PerPage)
	q.text("cursor", p.Cursor)

	return q
}

// GetParams narrows the prices on a single card or sealed product.
type GetParams struct {
	// Currency is "usd" or "eur". Leave it empty for every currency the plan
	// includes.
	Currency string
}

func (p *GetParams) query() query {
	q := query{}
	if p == nil {
		return q
	}

	q.text("currency", p.Currency)

	return q
}

// PriceHistoryParams selects a window of price history.
type PriceHistoryParams struct {
	// Period is the window in days, 1 to 365, as "90d" or "90". The default
	// is "30d".
	Period   string
	Currency string
	// Condition matches exactly, such as "Near Mint" on TCGplayer or
	// "Excellent" on Cardmarket.
	Condition string
	// Variant matches exactly, such as "Holofoil".
	Variant string

	// Limit is rows per page, not days: one day has a row per source,
	// condition and variant. The default is 30 and the most is 365.
	Limit int
	Page  int
}

func (p *PriceHistoryParams) query() query {
	q := query{}
	if p == nil {
		return q
	}

	q.text("period", p.Period)
	q.text("currency", p.Currency)
	q.text("condition", p.Condition)
	q.text("variant", p.Variant)
	q.integer("limit", p.Limit)
	q.integer("page", p.Page)

	return q
}

// SalesVolumeParams selects a window of daily eBay sales counts.
type SalesVolumeParams struct {
	// Period is the window in days, 1 to 365, as "90d" or "90". The default
	// is "30d".
	Period   string
	Currency string
	// Variant matches exactly, such as "Holofoil".
	Variant string
	// Graded is true for slabs only and false for raw cards only.
	Graded *bool

	// Limit is rows per page, not days. The default is 30 and the most is
	// 365.
	Limit int
	Page  int
}

func (p *SalesVolumeParams) query() query {
	q := query{}
	if p == nil {
		return q
	}

	q.text("period", p.Period)
	q.text("currency", p.Currency)
	q.text("variant", p.Variant)
	q.flag("graded", p.Graded)
	q.integer("limit", p.Limit)
	q.integer("page", p.Page)

	return q
}

// List returns one page of cards, 50 by default and 100 at most. List results
// carry no prices; use Get for a card's prices.
func (s *CardsService) List(ctx context.Context, params *CardListParams) (*Page[CardSummary], error) {
	return getJSON[Page[CardSummary]](ctx, s.client, request{path: "/v1/cards", query: params.query()})
}

// Get returns one card with its prices.
func (s *CardsService) Get(ctx context.Context, id int64, params *GetParams) (*Card, error) {
	return getJSON[Card](ctx, s.client, request{
		path:  fmt.Sprintf("/v1/cards/%d", id),
		query: params.query(),
	})
}

// All walks every card that matches params, fetching pages as the loop needs
// them. A failed request is yielded as the last pair.
func (s *CardsService) All(ctx context.Context, params *CardListParams) iter.Seq2[CardSummary, error] {
	filters := valueOrZero(params)

	return iterateList(filters.Page, filters.Cursor, func(page int, cursor string) (*Page[CardSummary], error) {
		filters.Page, filters.Cursor = page, cursor

		return s.List(ctx, &filters)
	})
}

// PriceHistory returns one page of a card's daily prices. Pro plan and up.
func (s *CardsService) PriceHistory(
	ctx context.Context,
	id int64,
	params *PriceHistoryParams,
) (*Page[PriceHistoryPoint], error) {
	return getJSON[Page[PriceHistoryPoint]](ctx, s.client, request{
		path:  fmt.Sprintf("/v1/cards/%d/prices/history", id),
		query: params.query(),
	})
}

// PriceHistoryAll walks every row of a card's price history in the window.
func (s *CardsService) PriceHistoryAll(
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

// SalesVolume returns one page of daily eBay sold-comp counts, newest day
// first. It counts eBay only: TCGplayer and Cardmarket sales are not recorded,
// so this is not total market volume. Pro plan and up.
func (s *CardsService) SalesVolume(
	ctx context.Context,
	id int64,
	params *SalesVolumeParams,
) (*Page[SalesVolumePoint], error) {
	return getJSON[Page[SalesVolumePoint]](ctx, s.client, request{
		path:  fmt.Sprintf("/v1/cards/%d/sales/volume", id),
		query: params.query(),
	})
}

// SalesVolumeAll walks every row of a card's sales volume in the window.
func (s *CardsService) SalesVolumeAll(
	ctx context.Context,
	id int64,
	params *SalesVolumeParams,
) iter.Seq2[SalesVolumePoint, error] {
	filters := valueOrZero(params)

	return iteratePages(filters.Page, func(page int) (*Page[SalesVolumePoint], error) {
		filters.Page = page

		return s.SalesVolume(ctx, id, &filters)
	})
}

// Markers returns every value the Pattern, Stamp, Distribution and Placement
// filters accept.
func (s *CardsService) Markers(ctx context.Context) (*CardMarkers, error) {
	return getJSON[CardMarkers](ctx, s.client, request{path: "/v1/cards/markers"})
}
