package pkmnprices

import (
	"context"
	"fmt"
	"iter"
)

// Attribution says whether a sold comp describes one card alone. A variant and
// its base card can map to one source product page, and when they do both
// serve the same sales, with titles describing whichever printing the seller
// actually sold.
type Attribution string

const (
	// AttributionExact means the source page is mapped to this card and no
	// other.
	AttributionExact Attribution = "exact"
	// AttributionShared means the sale appears under another card too, and
	// its title may describe that printing. It prices the group, not this
	// card.
	AttributionShared Attribution = "shared"
	// AttributionUnknown means no printing is recorded for the comp, so
	// sharing cannot be determined.
	AttributionUnknown Attribution = "unknown"
)

// SaleType is how an eBay comp sold.
type SaleType string

const (
	SaleTypeAuction SaleType = "auction"
	// SaleTypeFixedPrice includes listings that allowed offers but sold at
	// the listed price.
	SaleTypeFixedPrice SaleType = "fixed_price"
	// SaleTypeBestOfferAccepted comps carry the amount the buyer paid in
	// Price.
	SaleTypeBestOfferAccepted SaleType = "best_offer_accepted"
)

// GradeQualifier filters eBay comps to one tier of their grade.
type GradeQualifier string

const (
	// GradeQualifierPristine is a CGC Pristine 10.
	GradeQualifierPristine GradeQualifier = "pristine"
	// GradeQualifierBlackLabel is a BGS Black Label 10.
	GradeQualifierBlackLabel GradeQualifier = "black_label"
	// GradeQualifierNone is the tier with no name of its own: a plain CGC or
	// BGS 10, and every other grade. It also returns comps whose tier was
	// never recorded.
	GradeQualifierNone GradeQualifier = "none"
)

// EbayListing is one sold eBay comp.
type EbayListing struct {
	ID    int64   `json:"id"`
	Title string  `json:"title"`
	Price float64 `json:"price"`
	// Currency is the currency of Price, per comp: "USD" for ebay.com, "EUR"
	// for German and Spanish card comps from ebay.de and ebay.es. Sealed
	// comps are always USD.
	Currency string `json:"currency"`
	// SellerCountry is the seller's location as an uppercase ISO 3166-1
	// alpha-2 code, such as "US" or "JP". Puerto Rico is "PR". It is empty
	// when the location is unknown, and on every sealed comp.
	SellerCountry string `json:"seller_country"`
	// SaleType is empty for comps collected before the field existed, comps
	// mirrored from PriceCharting, and sealed comps. Older accepted offers
	// can still carry the list price in Price with nothing marking them, so
	// filter on every sale type to leave the unknown rows out.
	SaleType SaleType `json:"sale_type"`
	Grader   string   `json:"grader"`
	// Grade is a string and includes halves ("9.5", "1.5"), so a filter of
	// "9" matches PSA 9 and not BGS 9.5.
	Grade string `json:"grade"`
	// GradeQualifier is the tier of Grade when the grader issues more than
	// one at that number: "Pristine" for a CGC 10 that is not a Gem Mint,
	// "Black Label" for a BGS 10 that is not a plain 10. It is empty for the
	// tier with no name of its own, which is nearly every comp.
	GradeQualifier string `json:"grade_qualifier"`
	// Variant is the printing this comp was collected under, such as
	// "Holofoil".
	Variant     string      `json:"variant"`
	Attribution Attribution `json:"attribution"`
	SoldAt      string      `json:"sold_at"`
	// IngestedAt is when the sale was collected, which is not when it sold:
	// collection runs regularly bring in sales that are weeks old. Checkpoint
	// on this when polling Since, and pass the string back unchanged.
	IngestedAt string `json:"ingested_at"`
	// UpdatedAt is when a field of this comp last changed after it went in:
	// a corrected grade, price, sale type, printing or title, or a move to
	// the card it was for. It is empty when nothing has changed since
	// corrections began being recorded on 2026-10-20, and on every sealed
	// comp.
	UpdatedAt  string `json:"updated_at"`
	ListingURL string `json:"listing_url"`
}

// CardmarketListing is one live Cardmarket offer, priced in EUR.
type CardmarketListing struct {
	ID        int64   `json:"id"`
	ArticleID *int64  `json:"article_id"`
	Price     float64 `json:"price"`
	Variant   string  `json:"variant"`
	Condition string  `json:"condition"`
	Seller    string  `json:"seller"`
	Quantity  *int    `json:"quantity"`
	Language  string  `json:"language"`
	Comment   string  `json:"comment"`
	UpdatedAt string  `json:"updated_at"`

	// Signed, Altered and Graded are Cardmarket's special attributes. An
	// offer with any of them set is real but does not contribute to the
	// market price: a signed and altered Near Mint copy at EUR 200 must not
	// set the Near Mint price of a card whose clean copies sell for EUR
	// 3,800, and a slab is priced for the slab. So the cheapest offer
	// returned is not necessarily the card's market price.
	Signed  bool `json:"signed"`
	Altered bool `json:"altered"`
	Graded  bool `json:"graded"`
	// Grader and Grade match the graded eBay comp shape. They are empty
	// unless Graded is true, and can be empty even then: Cardmarket flags a
	// slab without always naming the grader.
	Grader string `json:"grader"`
	Grade  string `json:"grade"`
	// Opened means the offer's own seller says the item is not sealed. It
	// applies to sealed products only and is always false on a card. Like
	// the attributes above, an opened offer does not set a market price.
	Opened bool `json:"opened"`
	// SellCount is the seller's completed sales. An offer from a seller with
	// none does not set a price, which is why a market price can sit above
	// the cheapest listing. Nil means no count was recorded, which is not
	// zero sales.
	SellCount *int `json:"sell_count"`
	// SellerCountry is the seller's location as an uppercase ISO 3166-1
	// alpha-2 code, such as "IT" or "DE". Empty when unknown.
	SellerCountry string `json:"seller_country"`
	// ImageURL is the photo the seller uploaded with this offer, at full size,
	// which can be several megabytes. Empty when there is none. It can return
	// 404 once the offer is gone from Cardmarket. The photo belongs to the
	// seller: show it with the offer, and don't store or reuse it.
	ImageURL string `json:"image_url"`
	// ImageThumbnailURL is a small version of ImageURL for lists.
	ImageThumbnailURL string `json:"image_thumbnail_url"`
}

// TCGplayerListing is one live TCGplayer offer, priced in USD.
type TCGplayerListing struct {
	ID             int64    `json:"id"`
	ListingID      *int64   `json:"listing_id"`
	Printing       string   `json:"printing"`
	Condition      string   `json:"condition"`
	Language       string   `json:"language"`
	Price          float64  `json:"price"`
	ShippingPrice  *float64 `json:"shipping_price"`
	SellerName     string   `json:"seller_name"`
	SellerID       string   `json:"seller_id"`
	SellerRating   *float64 `json:"seller_rating"`
	SellerSales    string   `json:"seller_sales"`
	Quantity       *int     `json:"quantity"`
	ListingType    string   `json:"listing_type"`
	DirectSeller   *bool    `json:"direct_seller"`
	GoldSeller     *bool    `json:"gold_seller"`
	VerifiedSeller *bool    `json:"verified_seller"`
	CustomTitle    string   `json:"custom_title"`
	// UpdatedAt is when this listing's own fields last changed. It is not a
	// freshness signal: an offer live and unchanged for a month keeps a
	// month-old value. Read SnapshotAt for freshness.
	UpdatedAt string `json:"updated_at"`
	// SnapshotAt is when this product's listings were last confirmed against
	// TCGplayer. It is the same for every row in a response. Listings refresh
	// daily, so a value well over a day old means the last fetch failed.
	SnapshotAt string `json:"snapshot_at"`
}

// EbayListingsParams filters a card's sold eBay comps.
type EbayListingsParams struct {
	// Graded is true for comps with grading information and false for comps
	// without it.
	Graded *bool
	Grader string
	Grade  string
	// GradeQualifier keeps one tier of a grade. Grade "10" alone returns
	// every tier.
	GradeQualifier GradeQualifier
	MinPrice       float64
	MaxPrice       float64
	// Variant keeps one printing, such as "Holofoil".
	Variant string
	// SaleType keeps comps that sold one of these ways. Comps with no known
	// sale type are left out.
	SaleType []SaleType

	// SellerCountry and ExcludeSellerCountry take ISO 3166-1 alpha-2 codes,
	// 30 at most. SellerCountry leaves out comps whose seller country is
	// unknown; ExcludeSellerCountry keeps them.
	SellerCountry        []string
	ExcludeSellerCountry []string

	// Since keeps comps ingested after this instant: an RFC 3339 timestamp,
	// or YYYY-MM-DD for midnight UTC. The bound is exclusive, so the
	// IngestedAt of the newest comp you hold can go straight back in.
	Since string
	// UpdatedSince keeps comps corrected after this instant, in the same
	// format. A correction never moves IngestedAt, so if you keep a copy of
	// comps, poll this too and replace rows by ID.
	UpdatedSince string
	// Period keeps comps sold in the last N days, as "90d" or "90" (1 to
	// 365). It bounds SoldAt, so use it for pricing and not for syncing:
	// comps often arrive days after the sale.
	Period string

	// Sort takes the date and price sorts. The default is SortDateDesc.
	Sort Sort
	// Limit is 20 by default and at most.
	Limit  int
	Cursor string
}

func (p *EbayListingsParams) query() query {
	q := query{}
	if p == nil {
		return q
	}

	q.flag("graded", p.Graded)
	q.text("grader", p.Grader)
	q.text("grade", p.Grade)
	q.text("grade_qualifier", string(p.GradeQualifier))
	q.decimal("min_price", p.MinPrice)
	q.decimal("max_price", p.MaxPrice)
	q.text("variant", p.Variant)
	q.list("sale_type", saleTypeStrings(p.SaleType))
	q.list("seller_country", p.SellerCountry)
	q.list("exclude_seller_country", p.ExcludeSellerCountry)
	q.text("since", p.Since)
	q.text("updated_since", p.UpdatedSince)
	q.text("period", p.Period)
	q.text("sort", string(p.Sort))
	q.integer("limit", p.Limit)
	q.text("cursor", p.Cursor)

	return q
}

func saleTypeStrings(saleTypes []SaleType) []string {
	values := make([]string, 0, len(saleTypes))
	for _, saleType := range saleTypes {
		values = append(values, string(saleType))
	}

	return values
}

// SealedEbayListingsParams filters a sealed product's sold eBay comps. Sealed
// sales are never graded and have no printing, so the grading and variant
// filters do not apply.
type SealedEbayListingsParams struct {
	MinPrice float64
	MaxPrice float64

	// Since keeps comps ingested after this instant: an RFC 3339 timestamp,
	// or YYYY-MM-DD for midnight UTC.
	Since string
	// Period keeps comps sold in the last N days, as "90d" or "90".
	Period string

	// Sort takes the date and price sorts. The default is SortDateDesc.
	Sort Sort
	// Limit is 20 by default and at most.
	Limit  int
	Cursor string
}

func (p *SealedEbayListingsParams) query() query {
	q := query{}
	if p == nil {
		return q
	}

	q.decimal("min_price", p.MinPrice)
	q.decimal("max_price", p.MaxPrice)
	q.text("since", p.Since)
	q.text("period", p.Period)
	q.text("sort", string(p.Sort))
	q.integer("limit", p.Limit)
	q.text("cursor", p.Cursor)

	return q
}

// CardmarketListingsParams filters a card's live Cardmarket offers.
type CardmarketListingsParams struct {
	// Condition is a native Cardmarket condition, such as "Near Mint" or
	// "Excellent".
	Condition string
	// Variant is the printing. "Reverse Holo" and "Reverse Holofoil" are
	// equivalent.
	Variant  string
	MinPrice float64
	MaxPrice float64

	// Graded, Signed and Altered each take true for only those offers and
	// false to leave them out. All three false leaves clean raw copies.
	Graded  *bool
	Signed  *bool
	Altered *bool
	// Grader and Grade narrow graded offers, such as "PSA" and "10".
	Grader string
	Grade  string
	// MinSellCount keeps offers from sellers with at least this many
	// completed sales. Offers with no recorded count are left out, even at
	// zero.
	MinSellCount *int
	// HasImage is true for offers with a seller photo only, and false for
	// offers without one.
	HasImage *bool

	// SellerCountry and ExcludeSellerCountry take ISO 3166-1 alpha-2 codes,
	// 30 at most. SellerCountry leaves out offers whose seller country is
	// unknown; ExcludeSellerCountry keeps them.
	SellerCountry        []string
	ExcludeSellerCountry []string

	// Sort is SortPriceAsc (the default) or SortPriceDesc.
	Sort Sort
	// Limit is 20 by default and at most.
	Limit  int
	Cursor string
}

func (p *CardmarketListingsParams) query() query {
	q := query{}
	if p == nil {
		return q
	}

	q.text("condition", p.Condition)
	q.text("variant", p.Variant)
	q.decimal("min_price", p.MinPrice)
	q.decimal("max_price", p.MaxPrice)
	q.flag("graded", p.Graded)
	q.flag("signed", p.Signed)
	q.flag("altered", p.Altered)
	q.text("grader", p.Grader)
	q.text("grade", p.Grade)
	q.optionalInteger("min_sell_count", p.MinSellCount)
	q.flag("has_image", p.HasImage)
	q.list("seller_country", p.SellerCountry)
	q.list("exclude_seller_country", p.ExcludeSellerCountry)
	q.text("sort", string(p.Sort))
	q.integer("limit", p.Limit)
	q.text("cursor", p.Cursor)

	return q
}

// SealedCardmarketListingsParams filters a sealed product's live Cardmarket
// offers. There is no variant filter: every sealed row is stored with an empty
// variant, so it could only ever exclude everything.
type SealedCardmarketListingsParams struct {
	// Condition is rarely set on sealed offers.
	Condition string
	MinPrice  float64
	MaxPrice  float64

	// Opened is true for offers whose seller says the product is not sealed,
	// and false to leave those out.
	Opened *bool
	// Graded, Signed and Altered behave as on a card, and are almost always
	// false on a sealed product.
	Graded  *bool
	Signed  *bool
	Altered *bool
	Grader  string
	Grade   string
	// MinSellCount keeps offers from sellers with at least this many
	// completed sales. Offers with no recorded count are left out.
	MinSellCount *int
	// HasImage is true for offers with a seller photo only, and false for
	// offers without one.
	HasImage *bool

	SellerCountry        []string
	ExcludeSellerCountry []string

	// Sort is SortPriceAsc (the default) or SortPriceDesc.
	Sort Sort
	// Limit is 20 by default and at most.
	Limit  int
	Cursor string
}

func (p *SealedCardmarketListingsParams) query() query {
	q := query{}
	if p == nil {
		return q
	}

	q.text("condition", p.Condition)
	q.decimal("min_price", p.MinPrice)
	q.decimal("max_price", p.MaxPrice)
	q.flag("opened", p.Opened)
	q.flag("graded", p.Graded)
	q.flag("signed", p.Signed)
	q.flag("altered", p.Altered)
	q.text("grader", p.Grader)
	q.text("grade", p.Grade)
	q.optionalInteger("min_sell_count", p.MinSellCount)
	q.flag("has_image", p.HasImage)
	q.list("seller_country", p.SellerCountry)
	q.list("exclude_seller_country", p.ExcludeSellerCountry)
	q.text("sort", string(p.Sort))
	q.integer("limit", p.Limit)
	q.text("cursor", p.Cursor)

	return q
}

// TCGplayerListingType picks which kind of TCGplayer listing comes back.
type TCGplayerListingType string

const (
	// ListingTypeStandard is TCGplayer's regular product listing, and what the
	// API returns when ListingType is empty.
	ListingTypeStandard TCGplayerListingType = "standard"
	// ListingTypeCustom is a listing with the seller's own title and photos
	// (CustomTitle). It often sells something other than the product it is
	// filed under: an opened box, a graded copy, another language's printing.
	ListingTypeCustom TCGplayerListingType = "custom"
	// ListingTypeAll returns both.
	ListingTypeAll TCGplayerListingType = "all"
)

// TCGplayerListingsParams filters live TCGplayer offers for a card or a sealed
// product.
type TCGplayerListingsParams struct {
	Condition string
	Language  string
	Printing  string
	// MinPrice and MaxPrice filter item price, without shipping, under every
	// sort.
	MinPrice float64
	MaxPrice float64

	// Sort takes the price and total sorts. The default is SortPriceAsc. A
	// cursor is bound to the sort family it was issued under: a total cursor
	// replayed under a price sort is a 400.
	Sort Sort
	// ListingType is ListingTypeStandard when empty.
	ListingType TCGplayerListingType
	// Limit is 20 by default and at most.
	Limit  int
	Cursor string
}

func (p *TCGplayerListingsParams) query() query {
	q := query{}
	if p == nil {
		return q
	}

	q.text("condition", p.Condition)
	q.text("language", p.Language)
	q.text("printing", p.Printing)
	q.decimal("min_price", p.MinPrice)
	q.decimal("max_price", p.MaxPrice)
	q.text("sort", string(p.Sort))
	q.text("listing_type", string(p.ListingType))
	q.integer("limit", p.Limit)
	q.text("cursor", p.Cursor)

	return q
}

// CardListingsService serves the three listing sources for a card. Pro plan
// and up.
type CardListingsService struct {
	client *Client
}

// Ebay returns one page of a card's sold eBay comps.
func (s *CardListingsService) Ebay(
	ctx context.Context,
	cardID int64,
	params *EbayListingsParams,
) (*CursorPage[EbayListing], error) {
	return getJSON[CursorPage[EbayListing]](ctx, s.client, request{
		path:  fmt.Sprintf("/v1/cards/%d/listings/ebay", cardID),
		query: params.query(),
	})
}

// EbayAll walks every sold eBay comp that matches params.
func (s *CardListingsService) EbayAll(
	ctx context.Context,
	cardID int64,
	params *EbayListingsParams,
) iter.Seq2[EbayListing, error] {
	filters := valueOrZero(params)

	return iterateCursor(filters.Cursor, func(cursor string) (*CursorPage[EbayListing], error) {
		filters.Cursor = cursor

		return s.Ebay(ctx, cardID, &filters)
	})
}

// Cardmarket returns one page of a card's live Cardmarket offers, cheapest
// first by default. Offers are restricted to the card's set language.
func (s *CardListingsService) Cardmarket(
	ctx context.Context,
	cardID int64,
	params *CardmarketListingsParams,
) (*CursorPage[CardmarketListing], error) {
	return getJSON[CursorPage[CardmarketListing]](ctx, s.client, request{
		path:  fmt.Sprintf("/v1/cards/%d/listings/cardmarket", cardID),
		query: params.query(),
	})
}

// CardmarketAll walks every live Cardmarket offer that matches params.
func (s *CardListingsService) CardmarketAll(
	ctx context.Context,
	cardID int64,
	params *CardmarketListingsParams,
) iter.Seq2[CardmarketListing, error] {
	filters := valueOrZero(params)

	return iterateCursor(filters.Cursor, func(cursor string) (*CursorPage[CardmarketListing], error) {
		filters.Cursor = cursor

		return s.Cardmarket(ctx, cardID, &filters)
	})
}

// TCGplayer returns one page of a card's live TCGplayer offers. A snapshot
// holds at most the 500 cheapest listings for the product.
func (s *CardListingsService) TCGplayer(
	ctx context.Context,
	cardID int64,
	params *TCGplayerListingsParams,
) (*CursorPage[TCGplayerListing], error) {
	return getJSON[CursorPage[TCGplayerListing]](ctx, s.client, request{
		path:  fmt.Sprintf("/v1/cards/%d/listings/tcgplayer", cardID),
		query: params.query(),
	})
}

// TCGplayerAll walks every live TCGplayer offer that matches params.
func (s *CardListingsService) TCGplayerAll(
	ctx context.Context,
	cardID int64,
	params *TCGplayerListingsParams,
) iter.Seq2[TCGplayerListing, error] {
	filters := valueOrZero(params)

	return iterateCursor(filters.Cursor, func(cursor string) (*CursorPage[TCGplayerListing], error) {
		filters.Cursor = cursor

		return s.TCGplayer(ctx, cardID, &filters)
	})
}

// SealedListingsService serves the three listing sources for a sealed product.
// Pro plan and up.
type SealedListingsService struct {
	client *Client
}

// Ebay returns one page of a sealed product's sold eBay comps, always in USD.
func (s *SealedListingsService) Ebay(
	ctx context.Context,
	sealedID int64,
	params *SealedEbayListingsParams,
) (*CursorPage[EbayListing], error) {
	return getJSON[CursorPage[EbayListing]](ctx, s.client, request{
		path:  fmt.Sprintf("/v1/sealed/%d/listings/ebay", sealedID),
		query: params.query(),
	})
}

// EbayAll walks every sold eBay comp that matches params.
func (s *SealedListingsService) EbayAll(
	ctx context.Context,
	sealedID int64,
	params *SealedEbayListingsParams,
) iter.Seq2[EbayListing, error] {
	filters := valueOrZero(params)

	return iterateCursor(filters.Cursor, func(cursor string) (*CursorPage[EbayListing], error) {
		filters.Cursor = cursor

		return s.Ebay(ctx, sealedID, &filters)
	})
}

// Cardmarket returns one page of a sealed product's live Cardmarket offers,
// cheapest first by default.
func (s *SealedListingsService) Cardmarket(
	ctx context.Context,
	sealedID int64,
	params *SealedCardmarketListingsParams,
) (*CursorPage[CardmarketListing], error) {
	return getJSON[CursorPage[CardmarketListing]](ctx, s.client, request{
		path:  fmt.Sprintf("/v1/sealed/%d/listings/cardmarket", sealedID),
		query: params.query(),
	})
}

// CardmarketAll walks every live Cardmarket offer that matches params.
func (s *SealedListingsService) CardmarketAll(
	ctx context.Context,
	sealedID int64,
	params *SealedCardmarketListingsParams,
) iter.Seq2[CardmarketListing, error] {
	filters := valueOrZero(params)

	return iterateCursor(filters.Cursor, func(cursor string) (*CursorPage[CardmarketListing], error) {
		filters.Cursor = cursor

		return s.Cardmarket(ctx, sealedID, &filters)
	})
}

// TCGplayer returns one page of a sealed product's live TCGplayer offers.
// Sealed offers are normally condition "Unopened" with an empty printing, so
// those two filters rarely narrow anything.
func (s *SealedListingsService) TCGplayer(
	ctx context.Context,
	sealedID int64,
	params *TCGplayerListingsParams,
) (*CursorPage[TCGplayerListing], error) {
	return getJSON[CursorPage[TCGplayerListing]](ctx, s.client, request{
		path:  fmt.Sprintf("/v1/sealed/%d/listings/tcgplayer", sealedID),
		query: params.query(),
	})
}

// TCGplayerAll walks every live TCGplayer offer that matches params.
func (s *SealedListingsService) TCGplayerAll(
	ctx context.Context,
	sealedID int64,
	params *TCGplayerListingsParams,
) iter.Seq2[TCGplayerListing, error] {
	filters := valueOrZero(params)

	return iterateCursor(filters.Cursor, func(cursor string) (*CursorPage[TCGplayerListing], error) {
		filters.Cursor = cursor

		return s.TCGplayer(ctx, sealedID, &filters)
	})
}
