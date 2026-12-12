# pkmnprices-go

Go client for the [Pkmn Prices API](https://www.pkmnprices.com/docs). Pokemon TCG card pricing from TCGPlayer, Cardmarket, and eBay.

No dependencies outside the standard library. Typed params and responses, errors that work with `errors.Is`, and iterators that page through results for you. Go 1.23+.

## Install

```bash
go get github.com/preaverage/pkmnprices-go
```

## Usage

```go
package main

import (
	"context"
	"fmt"
	"log"

	"github.com/preaverage/pkmnprices-go"
)

func main() {
	client := pkmnprices.NewClient("pk_your_key_here")
	ctx := context.Background()

	page, err := client.Cards.List(ctx, &pkmnprices.CardListParams{Name: "charizard", PerPage: 10})
	if err != nil {
		log.Fatal(err)
	}

	card, err := client.Cards.Get(ctx, page.Data[0].ID, nil)
	if err != nil {
		log.Fatal(err)
	}

	for _, price := range card.Prices {
		if price.MarketPrice != nil {
			fmt.Println(price.Source, price.Currency, *price.MarketPrice)
		}
	}
}
```

Grab an API key from <https://www.pkmnprices.com/dashboard>.

## Options

```go
client := pkmnprices.NewClient(
	"pk_...",                                // sent as the x-api-key header
	pkmnprices.WithMaxRetries(2),            // retries on 429 rate limits and 5xx/network errors
	pkmnprices.WithTimeout(30*time.Second),  // per attempt, body included
	pkmnprices.WithHTTPClient(httpClient),   // your own *http.Client
	pkmnprices.WithCreditsSource(pkmnprices.CreditsAllowance), // never spend prepaid credits
)
```

Rate-limit `429`s are retried with backoff. Credit-limit `429`s (`credit_limit_exceeded`) are not, since they don't reset until the next day. Every method takes a `context.Context`, and cancelling it stops the request and any retry wait.

A client is safe for concurrent use.

## Credits left

`client.Quota` reads what is left of the account's credits without spending
any. It still answers once the allowance is spent, so a scheduled job can check
before it starts. It counts toward the per-minute rate limit.

```go
quota, err := client.Quota(ctx)
if err != nil {
	return err
}
fmt.Println(quota.CreditsRemaining, quota.CreditsBalance, quota.ResetsAt)
```

The figures are for the whole account, since all keys share one allowance and
one balance. `quota.RateLimit` holds the response's credit and rate headers.

With `WithCreditsSource(pkmnprices.CreditsAllowance)`, every request is paid
from the daily allowance only. A request the allowance can't fully cover fails
with `ErrCreditLimit` and nothing is charged, so a job that stops on that error
never touches prepaid credits.

## Params and nullable fields

Params are plain structs, and a zero value is left off the request. Pass `nil` when you have no filters. The few params where zero or false means something are pointers, set with `pkmnprices.Ptr`:

```go
params := &pkmnprices.CardmarketListingsParams{
	Condition:    "Near Mint",
	Graded:       pkmnprices.Ptr(false),
	MinSellCount: pkmnprices.Ptr(10),
}
```

Responses follow the same rule in reverse. A nullable string decodes to `""`. A nullable number or boolean is a pointer, so `nil` can be told apart from zero: `MarketPrice`, `SellCount` and `TCGplayerID` are the ones you'll meet most.

Timestamps stay strings, exactly as the API sent them. `IngestedAt` in particular is meant to go back into `Since` unchanged.

## Pagination

List methods return a `Page` with `Data` and `Pagination`. Listing methods (eBay, Cardmarket, and TCGplayer) return a `CursorPage`. Each has an `All` variant that returns an iterator and fetches pages as the loop needs them:

```go
for card, err := range client.Cards.All(ctx, &pkmnprices.CardListParams{Name: "charizard"}) {
	if err != nil {
		return err
	}
	fmt.Println(card.Name)
}

sales := client.Cards.Listings.EbayAll(ctx, 789, &pkmnprices.EbayListingsParams{
	Graded: pkmnprices.Ptr(true),
	Grader: "PSA",
	Grade:  "10",
})
for sale, err := range sales {
	if err != nil {
		return err
	}
	fmt.Println(sale.Title, sale.Price, sale.Currency)
}
```

A failed request is yielded as the last pair, and breaking out of the loop stops the fetching.

The set, card and sealed lists also page by keyset. Each page carries `Pagination.NextCursor`, and passing it back as `Cursor` reads the next page without an offset, so page 500 costs what page 1 does and a card added mid-walk is neither repeated nor skipped. `All` follows the cursor for you. To do it by hand:

```go
params := &pkmnprices.CardListParams{SetID: 123, PerPage: 100}
for {
	page, err := client.Cards.List(ctx, params)
	if err != nil {
		return err
	}
	// use page.Data

	if page.Pagination.NextCursor == "" {
		break
	}
	params.Cursor = page.Pagination.NextCursor
}
```

Send `Cursor` or `Page`, not both. Lists filtered or sorted by price (`MinPrice`, `MaxPrice`, `Condition`, `Variant`, `Sort`) have no cursor: `NextCursor` is empty there and `All` pages by number.

Sealed products carry the same three listing sources, under `client.Sealed.Listings`. Sealed Cardmarket offers take no variant filter, sealed TCGplayer offers are normally condition `"Unopened"` with an empty printing, and sealed eBay sales are never graded.

## Sealed barcodes

`Barcode` finds sealed products by the code printed on the box:

```go
page, err := client.Sealed.List(ctx, &pkmnprices.SealedListParams{Barcode: "0820650853500"})
```

Pass the code as scanned: UPC-A, EAN-13 or GTIN-14, with spaces and dashes ignored. One code can match more than one product, so check every row. A code with a bad check digit fails with `ErrBadRequest`. `Barcode` combines with the set, TCGplayer ID, name and language filters, but not with price filters, price sorts or `Cursor`.

`Sealed` carries `Barcodes`, the product's codes as 13-digit GTINs. It is empty when none are recorded.

## Card markers

Some printings differ from the base card only by a foil pattern, a stamp, or how the copy was handed out. Cards carry those as `Pattern`, `Stamp`, `StampNumber`, `Distribution` and `Placement`, each empty on a card without one, and the card list filters on four of them:

```go
staff, err := client.Cards.List(ctx, &pkmnprices.CardListParams{Distribution: "Staff"})
```

The filters match exactly as the values are spelled in responses. `client.Cards.Markers(ctx)` returns every value each filter accepts, with how many cards carry it. The card list also filters on `Artist` (a case-insensitive substring) and `HP`.

## eBay comps

Each comp carries its own `Currency`. Card comps from ebay.com are USD, and German and Spanish card comps from ebay.de and ebay.es are EUR, so read it per row. Sealed comps are always USD.

`Attribution` says whether a comp describes this card alone. A variant and its base card can map to one source product page, and when they do both serve the same sales:

```go
for sale, err := range client.Cards.Listings.EbayAll(ctx, 17679, nil) {
	if err != nil {
		return err
	}
	if sale.Attribution == pkmnprices.AttributionShared {
		continue // another card's evidence
	}
	fmt.Println(sale.Variant, sale.Title, sale.Price)
}
```

`AttributionExact` means the source page belongs to this card alone. `AttributionShared` means the sale appears under at least one other card too, so it prices the group. `AttributionUnknown` means no printing is recorded for the comp.

A CGC Pristine 10 and a CGC Gem Mint 10 both carry `Grade: "10"`, and so do a BGS Black Label 10 and a plain BGS 10. `GradeQualifier` on the comp tells them apart (`"Pristine"`, `"Black Label"`, or empty), and the filter of the same name keeps one tier:

```go
params := &pkmnprices.EbayListingsParams{
	Grader:         "BGS",
	Grade:          "10",
	GradeQualifier: pkmnprices.GradeQualifierBlackLabel,
}
```

`SellerCountry` is the seller's location as an ISO 3166-1 alpha-2 code, or empty when it isn't known. Both listing feeds filter on it: `SellerCountry: []string{"US", "PR"}` leaves out rows with no known country, and `ExcludeSellerCountry` keeps them.

`SaleType` says how a comp sold: auction, fixed price, or accepted best offer. For an accepted offer, `Price` is what the buyer paid. It is empty on older comps, and some older accepted offers still carry the list price with nothing marking them. Any `SaleType` filter drops the unknown rows.

### Polling for new comps

Credits are charged per row returned, so `Since` returns only what arrived after a point you name:

```go
checkpoint := "2026-09-01T02:40:15.126147Z"

page, err := client.Cards.Listings.Ebay(ctx, 789, &pkmnprices.EbayListingsParams{Since: checkpoint})
if err != nil {
	return err
}
if len(page.Data) > 0 {
	checkpoint = page.Data[0].IngestedAt
}
```

Checkpoint on `IngestedAt`, not `SoldAt`. A collection run regularly brings in sales that are weeks old, and a sale-date bound would step over those permanently. The bound is exclusive, so passing back the `IngestedAt` you were given never repeats that row.

Comps are sometimes fixed after they go in: a slab regraded, an accepted offer's list price replaced with what the buyer paid, a sale moved to the card it was really for. A fix does not move `IngestedAt`, so `Since` never returns it. If you store comps, poll `UpdatedSince` as well and replace your copy by `ID`. `UpdatedAt` on each row says when it changed.

`Period: "90d"` returns comps that sold in the last 90 days. Use it to price and `Since` to sync. Comps often arrive days after the sale, so a poll on `Period` would miss the late ones.

## eBay sales volume

`SalesVolume` counts the same eBay comps by day, which is cheaper than listing them when you only need to know how often a card trades:

```go
page, err := client.Cards.SalesVolume(ctx, 789, &pkmnprices.SalesVolumeParams{
	Period: "90d",
	Graded: pkmnprices.Ptr(false),
})
if err != nil {
	return err
}
for _, day := range page.Data {
	fmt.Println(day.Date, day.Sales, day.PricedSales)
}
```

A row is one day, currency, variant and graded group, newest day first. `Sales` counts every comp. `PricedSales` and `Median` leave out accepted Best Offers. This is eBay only: TCGplayer and Cardmarket sales are not recorded. Pro plan and up.

## Graded population

`Population` returns how many copies of a card PSA, BGS, SGC and CGC have graded, per variant:

```go
population, err := client.Cards.Population(ctx, 12927, nil)
if err != nil {
	return err
}
for _, variant := range population.Variants {
	fmt.Println(variant.Variant, variant.TotalPopulation, variant.Grades["10"])
	fmt.Println(variant.Graders["PSA"].Total, variant.PercentHigher["8.5"])
}
```

`Grades` is keyed `"1"` to `"10"` with halves as `"8.5"`. Pristine and Black Label tens are separate fields above `"10"`. `PercentHigher["8.5"]` is the share of graded copies that came back a 9 or better, the usual input to a grading ROI estimate.

A variant that could not be tied to its population records is left out, so `Variants` can be shorter than the card's variant list, or empty. An empty list is not a population of zero. One credit per request, Pro plan and up.

## Catalog export

On Scale and Business, `Export` downloads the whole price catalog as one gzipped CSV, so a job that needs every card doesn't have to page the card list:

```go
export, err := client.Cards.Export(ctx)
if err != nil {
	return err
}
defer export.Body.Close()

file, err := os.Create(export.Filename)
if err != nil {
	return err
}
defer file.Close()

_, err = io.Copy(file, export.Body)
```

One row per card, currency, condition and variant, with the current raw market price. Columns: `card_id, tcgplayer_id, name, number, set_number, rarity, set_id, set, language, currency, condition, variant, market_price`.

The export is not charged in credits. Each account can download it twice per UTC day, so the client never retries it for you, and `DownloadsRemaining` says how many downloads are left. The client timeout does not apply to the download; cancel the context to give up on one.

## Cardmarket offers

Every Cardmarket offer carries four booleans: `Signed`, `Altered`, `Graded` and `Opened`. An offer with any of them set is real, and it is returned, but it does not contribute to the market price. A signed and altered Near Mint copy at EUR 200 must not set the Near Mint price of a card whose clean copies sell for EUR 3,800, and a slab is priced for the slab.

So the cheapest row you get back is not necessarily the `MarketPrice`. Filter these out before deriving a price yourself, or let the API do it:

```go
clean := &pkmnprices.CardmarketListingsParams{
	Graded:  pkmnprices.Ptr(false),
	Signed:  pkmnprices.Ptr(false),
	Altered: pkmnprices.Ptr(false),
}
```

Each takes `true` for only those offers and `false` to leave them out. Sealed products add `Opened`, for offers whose seller says the item is not sealed.

`SellCount` is the other reason the cheapest row may not be the price. It is the seller's completed sales, and an offer from a seller with none does not set a price. `nil` is not zero: `nil` means no count was recorded for that row, and `0` means Cardmarket reports the seller as having sold nothing. `MinSellCount` filters on it and leaves the `nil` rows out.

Offers are restricted to the card's set language, so an English card never returns German or Spanish offers. cardmarket.com shows every language on one product page, so the cheapest offer here is usually higher than the "From" price a browser shows you.

`Card` and `Sealed` also carry `CardmarketAvailableItems`, the "Available items" count from the product's Cardmarket page. It counts the whole product, every language together, so it is the same on an English card and its German or Spanish print, and it is not limited to the set language the way the offers above are. `nil` means the product is not mapped or the count has not been read yet, and it is not zero.

## TCGplayer offers

The default `SortPriceAsc` orders by item price alone, so the first row can be a low-price, high-shipping offer that is not the cheapest to buy. `SortTotalAsc` and `SortTotalDesc` order by price plus shipping, which is how TCGplayer's own site orders offers. A cursor is bound to the sort family it was issued under.

`UpdatedAt` on an offer is not a freshness signal. It moves only when that listing's own price, quantity or seller details change. `SnapshotAt` is the freshness field: when that product's listings were last confirmed against TCGplayer. Listings refresh daily, so a `SnapshotAt` well over a day old means that product's last fetch did not succeed.

Only standard listings come back unless you set `ListingType`. A custom listing carries the seller's own title and photos (`CustomTitle`) and often sells something other than the product it is filed under: an opened box, a graded copy, another language's printing. `ListingTypeCustom` returns those alone and `ListingTypeAll` returns both.

## Languages and currency

A card's language comes from its set, and it decides what pricing that card can ever have.

| Language | Cards | Pricing | Plan |
|----------|-------|---------|------|
| English | 28,383 | USD (TCGplayer) + EUR (Cardmarket) | Free |
| Japanese | 30,001 | USD + EUR | Pro+ |
| German | 17,462 | EUR (Cardmarket) only | Pro+ |
| Spanish | 15,543 | EUR (Cardmarket) only | Pro+ |

Counted on 2026-11-01.

```go
german, err := client.Cards.List(ctx, &pkmnprices.CardListParams{Language: "German", Currency: "eur"})
```

Spelling is normalised: `"German"`, `"german"`, `"de"` and `"DE"` all resolve to the same thing. German and Spanish cards have no USD price, because TCGplayer sells neither, and their `TCGplayerID` is `nil`. Asking for either with `Currency: "usd"` returns an empty list.

Every price has a `Currency`. Pass `Currency` (`"usd"` or `"eur"`) to filter, or leave it off to get everything your plan allows. EUR prices need a Pro plan. A free key is limited to English cards and USD prices, and gets `ErrForbidden` when it asks for more.

## Methods

```
client.Health  Quota

client.Sets             List  Get  All
client.Cards            List  Get  All  PriceHistory  PriceHistoryAll
                        SalesVolume  SalesVolumeAll  Population  Markers  Export
client.Cards.Listings   Ebay  EbayAll  Cardmarket  CardmarketAll  TCGplayer  TCGplayerAll
client.Sealed           List  Get  All  PriceHistory  PriceHistoryAll
client.Sealed.Listings  Ebay  EbayAll  Cardmarket  CardmarketAll  TCGplayer  TCGplayerAll
```

## Errors

A non-2xx response comes back as a `*pkmnprices.Error`, which carries `Status`, `Code`, `Message`, `DocsURL` and `RateLimit`. Match the class with `errors.Is` and read the details with `errors.As`:

```go
_, err := client.Cards.Get(ctx, 789, &pkmnprices.GetParams{Currency: "eur"})

var apiError *pkmnprices.Error
switch {
case errors.Is(err, pkmnprices.ErrForbidden):
	// needs a higher plan
case errors.Is(err, pkmnprices.ErrNotFound):
	// no such card
case errors.Is(err, pkmnprices.ErrCreditLimit) && errors.As(err, &apiError):
	fmt.Println("out of credits until", apiError.ResetsAt, apiError.UpgradeURL)
}
```

Sentinels: `ErrBadRequest` (400), `ErrUnauthorized` (401), `ErrForbidden` (403), `ErrNotFound` (404), `ErrConflict` (409), `ErrRateLimit` and `ErrCreditLimit` (429), `ErrServer` (5xx). A 401 has `Code` set to `missing_api_key` or `invalid_api_key`.

A 429 also says which limit it hit. `LimitType` is `LimitPerMinute` or `LimitDaily`, `RetryAfter` is how long until a retry can succeed, and `ResetsAt` is that instant as an RFC 3339 timestamp. A per-minute limit clears within 60 seconds and is retried for you. A daily one does not clear until 00:00 UTC, so it is returned straight away as `ErrCreditLimit`, with `UpgradeURL` pointing at the dashboard page for changing plan or adding prepaid credits.

Network failures and timeouts are returned as ordinary wrapped errors, so `errors.Is(err, context.DeadlineExceeded)` works. `ErrMissingAPIKey` is returned before any request is sent when the client has no key.

## License

MIT
