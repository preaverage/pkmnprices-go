package pkmnprices_test

import (
	"context"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/preaverage/pkmnprices-go"
)

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(request *http.Request) (*http.Response, error) {
	return f(request)
}

type cannedResponse struct {
	status int
	header map[string]string
	body   string
}

// stubClient answers requests from a queue of canned responses and records
// what was asked.
func stubClient(t *testing.T, responses ...cannedResponse) (*pkmnprices.Client, *[]*http.Request) {
	t.Helper()

	var requests []*http.Request

	transport := roundTripFunc(func(request *http.Request) (*http.Response, error) {
		if len(requests) >= len(responses) {
			t.Fatalf("unexpected request to %s", request.URL)
		}

		canned := responses[len(requests)]
		requests = append(requests, request)

		response := &http.Response{
			StatusCode: canned.status,
			Header:     http.Header{},
			Body:       io.NopCloser(strings.NewReader(canned.body)),
			Request:    request,
		}
		if response.StatusCode == 0 {
			response.StatusCode = http.StatusOK
		}
		for name, value := range canned.header {
			response.Header.Set(name, value)
		}

		return response, nil
	})

	client := pkmnprices.NewClient(
		"pk_test",
		pkmnprices.WithHTTPClient(&http.Client{Transport: transport}),
	)

	return client, &requests
}

func TestListIterationFollowsTheKeysetCursor(t *testing.T) {
	client, requests := stubClient(t,
		cannedResponse{body: `{"data":[{"id":1},{"id":2}],"pagination":{"page":1,"total_pages":3,"next_cursor":"c1"}}`},
		cannedResponse{body: `{"data":[{"id":3},{"id":4}],"pagination":{"page":1,"total_pages":3,"next_cursor":"c2"}}`},
		cannedResponse{body: `{"data":[{"id":5}],"pagination":{"page":1,"total_pages":3,"next_cursor":null}}`},
	)
	params := &pkmnprices.CardListParams{SetID: 9, PerPage: 2}

	var ids []int64
	for card, err := range client.Cards.All(context.Background(), params) {
		if err != nil {
			t.Fatal(err)
		}
		ids = append(ids, card.ID)
	}

	if got, want := len(ids), 5; got != want {
		t.Fatalf("got %d cards, want %d", got, want)
	}

	// A cursor replaces the page number, and the filters ride along.
	wantQueries := []string{
		"page=1&per_page=2&set_id=9",
		"cursor=c1&per_page=2&set_id=9",
		"cursor=c2&per_page=2&set_id=9",
	}
	for i, want := range wantQueries {
		if got := (*requests)[i].URL.RawQuery; got != want {
			t.Errorf("request %d query = %q, want %q", i, got, want)
		}
	}

	if params.Cursor != "" || params.Page != 0 {
		t.Errorf("iteration wrote to the caller's params: %+v", params)
	}
}

func TestPriceOrderedListPagesByNumber(t *testing.T) {
	client, requests := stubClient(t,
		cannedResponse{body: `{"data":[{"id":1}],"pagination":{"page":1,"total_pages":2,"next_cursor":null}}`},
		cannedResponse{body: `{"data":[{"id":2}],"pagination":{"page":2,"total_pages":2,"next_cursor":null}}`},
	)

	count := 0
	for _, err := range client.Sealed.All(context.Background(), &pkmnprices.SealedListParams{Sort: pkmnprices.SortPriceAsc}) {
		if err != nil {
			t.Fatal(err)
		}
		count++
	}

	if count != 2 {
		t.Fatalf("got %d products, want 2", count)
	}
	if got, want := (*requests)[1].URL.RawQuery, "page=2&sort=price_asc"; got != want {
		t.Errorf("second query = %q, want %q", got, want)
	}
}

func TestBreakingOutOfAnIteratorStopsFetching(t *testing.T) {
	client, requests := stubClient(t,
		cannedResponse{body: `{"data":[{"id":1},{"id":2}],"pagination":{"has_more":true,"next_cursor":"c1","count":2}}`},
	)

	for range client.Cards.Listings.EbayAll(context.Background(), 789, nil) {
		break
	}

	if len(*requests) != 1 {
		t.Fatalf("made %d requests, want 1", len(*requests))
	}
}

func TestOptionalFiltersAreSentOnlyWhenSet(t *testing.T) {
	emptyPage := cannedResponse{body: `{"data":[],"pagination":{"has_more":false,"next_cursor":null,"count":0}}`}
	client, requests := stubClient(t, emptyPage, emptyPage)
	ctx := context.Background()

	_, err := client.Cards.Listings.Cardmarket(ctx, 7, &pkmnprices.CardmarketListingsParams{
		Graded:        pkmnprices.Ptr(false),
		MinSellCount:  pkmnprices.Ptr(0),
		HasImage:      pkmnprices.Ptr(true),
		SellerCountry: []string{"DE", "AT"},
		MaxPrice:      12.5,
	})
	if err != nil {
		t.Fatal(err)
	}

	_, err = client.Cards.Listings.Ebay(ctx, 7, &pkmnprices.EbayListingsParams{
		SaleType: []pkmnprices.SaleType{pkmnprices.SaleTypeAuction, pkmnprices.SaleTypeFixedPrice},
		Period:   "90d",
	})
	if err != nil {
		t.Fatal(err)
	}

	first := (*requests)[0]
	if got, want := first.URL.Path, "/v1/cards/7/listings/cardmarket"; got != want {
		t.Errorf("path = %q, want %q", got, want)
	}
	if got, want := first.URL.RawQuery, "graded=false&has_image=true&max_price=12.5&min_sell_count=0&seller_country=DE%2CAT"; got != want {
		t.Errorf("cardmarket query = %q, want %q", got, want)
	}
	if got := first.Header.Get("x-api-key"); got != "pk_test" {
		t.Errorf("x-api-key = %q", got)
	}

	if got, want := (*requests)[1].URL.RawQuery, "period=90d&sale_type=auction%2Cfixed_price"; got != want {
		t.Errorf("ebay query = %q, want %q", got, want)
	}
}

func TestTCGplayerListingTypeIsSentOnlyWhenSet(t *testing.T) {
	emptyPage := cannedResponse{body: `{"data":[],"pagination":{"has_more":false,"next_cursor":null,"count":0}}`}
	client, requests := stubClient(t, emptyPage, emptyPage)
	ctx := context.Background()

	_, err := client.Sealed.Listings.TCGplayer(ctx, 572, &pkmnprices.TCGplayerListingsParams{
		ListingType: pkmnprices.ListingTypeAll,
	})
	if err != nil {
		t.Fatal(err)
	}

	_, err = client.Cards.Listings.TCGplayer(ctx, 7, nil)
	if err != nil {
		t.Fatal(err)
	}

	if got, want := (*requests)[0].URL.Path, "/v1/sealed/572/listings/tcgplayer"; got != want {
		t.Errorf("path = %q, want %q", got, want)
	}
	if got, want := (*requests)[0].URL.RawQuery, "listing_type=all"; got != want {
		t.Errorf("sealed query = %q, want %q", got, want)
	}
	if got := (*requests)[1].URL.RawQuery; got != "" {
		t.Errorf("card query = %q, want empty", got)
	}
}

func TestNullableFieldsDecode(t *testing.T) {
	client, _ := stubClient(t, cannedResponse{body: `{
		"id": 1, "tcg_player_id": null, "name": "Glurak", "rarity": null,
		"pattern": "Cosmos Holo", "hp": 120, "set": {"id": 4, "name": "Basis-Set"},
		"energy_type": ["Fire"], "attacks": [],
		"prices": [{"source": "cardmarket", "currency": "EUR", "condition": "Near Mint",
			"variant": null, "market_price": null, "created_at": "2026-11-01T00:00:00Z"}]
	}`})

	card, err := client.Cards.Get(context.Background(), 1, &pkmnprices.GetParams{Currency: "eur"})
	if err != nil {
		t.Fatal(err)
	}

	if card.TCGplayerID != nil {
		t.Errorf("TCGplayerID = %d, want nil", *card.TCGplayerID)
	}
	if card.Rarity != "" || card.Pattern != "Cosmos Holo" {
		t.Errorf("Rarity = %q, Pattern = %q", card.Rarity, card.Pattern)
	}
	if card.HP == nil || *card.HP != 120 {
		t.Errorf("HP = %v, want 120", card.HP)
	}
	if card.Set.Name != "Basis-Set" {
		t.Errorf("Set.Name = %q", card.Set.Name)
	}
	if card.Prices[0].MarketPrice != nil {
		t.Errorf("MarketPrice = %v, want nil", *card.Prices[0].MarketPrice)
	}
}

func TestCardmarketAvailableItemsKeepsNullApartFromZero(t *testing.T) {
	for _, test := range []struct {
		name string
		body string
		want *int
	}{
		{"count", `{"id": 1, "cardmarket_available_items": 1906}`, pkmnprices.Ptr(1906)},
		{"zero", `{"id": 1, "cardmarket_available_items": 0}`, pkmnprices.Ptr(0)},
		{"null", `{"id": 1, "cardmarket_available_items": null}`, nil},
		{"absent", `{"id": 1}`, nil},
	} {
		client, _ := stubClient(t, cannedResponse{body: test.body}, cannedResponse{body: test.body})

		card, err := client.Cards.Get(context.Background(), 1, nil)
		if err != nil {
			t.Fatal(err)
		}

		sealed, err := client.Sealed.Get(context.Background(), 1, nil)
		if err != nil {
			t.Fatal(err)
		}

		for kind, got := range map[string]*int{
			"card":   card.CardmarketAvailableItems,
			"sealed": sealed.CardmarketAvailableItems,
		} {
			switch {
			case test.want == nil && got != nil:
				t.Errorf("%s %s: got %d, want nil", test.name, kind, *got)
			case test.want != nil && (got == nil || *got != *test.want):
				t.Errorf("%s %s: got %v, want %d", test.name, kind, got, *test.want)
			}
		}
	}
}

func TestSealedBarcodeLookup(t *testing.T) {
	client, requests := stubClient(t,
		cannedResponse{body: `{"data":[{"id":7},{"id":8}],"pagination":{"page":1,"total_pages":1,"next_cursor":null}}`},
		cannedResponse{body: `{"id":7,"barcodes":["0820650853500","0820650853517"]}`},
		cannedResponse{body: `{"id":8,"barcodes":[]}`},
	)

	page, err := client.Sealed.List(context.Background(), &pkmnprices.SealedListParams{Barcode: "820650-853500", Language: "en"})
	if err != nil {
		t.Fatal(err)
	}
	if len(page.Data) != 2 {
		t.Fatalf("got %d products, want 2", len(page.Data))
	}
	if got, want := (*requests)[0].URL.RawQuery, "barcode=820650-853500&language=en"; got != want {
		t.Errorf("query = %q, want %q", got, want)
	}

	sealed, err := client.Sealed.Get(context.Background(), 7, nil)
	if err != nil {
		t.Fatal(err)
	}
	if got := sealed.Barcodes; len(got) != 2 || got[0] != "0820650853500" || got[1] != "0820650853517" {
		t.Errorf("Barcodes = %v", got)
	}

	none, err := client.Sealed.Get(context.Background(), 8, nil)
	if err != nil {
		t.Fatal(err)
	}
	if none.Barcodes == nil || len(none.Barcodes) != 0 {
		t.Errorf("Barcodes = %#v, want an empty slice", none.Barcodes)
	}
}

func TestPopulationDecodesGraders(t *testing.T) {
	client, requests := stubClient(t, cannedResponse{body: `{"card_id":12927,"variants":[{
		"variant":"Holofoil","total_population":133526,"total_gems":1043,"gem_rate":0.78,
		"grades":{"9":11158,"10":781},"pristine":12,"black_label":1,"authentic":873,
		"percent_higher":{"8.5":9.34},
		"graders":{"PSA":{"total":107747,"gems":490,"gem_rate":0.45,"grades":{"10":490},
			"pristine":null,"black_label":null,"authentic":799,"altered":null,"qualified":206,
			"spec_id":"544027","description":"1999 Pokemon Game Charizard-Holo"}},
		"updated_at":"2026-10-18T19:29:42+00:00"}]}`})

	population, err := client.Cards.Population(context.Background(), 12927, &pkmnprices.PopulationParams{Variant: "Holofoil"})
	if err != nil {
		t.Fatal(err)
	}

	if got, want := (*requests)[0].URL.String(), "https://api.pkmnprices.com/v1/cards/12927/population?variant=Holofoil"; got != want {
		t.Errorf("url = %q, want %q", got, want)
	}

	holo := population.Variants[0]
	if holo.Grades["10"] != 781 || holo.PercentHigher["8.5"] != 9.34 {
		t.Errorf("Grades = %v, PercentHigher = %v", holo.Grades, holo.PercentHigher)
	}

	psa := holo.Graders["PSA"]
	if psa.Total != 107747 || psa.Pristine != nil || psa.SpecID != "544027" {
		t.Errorf("PSA = %+v", psa)
	}
}

func TestPerMinuteLimitIsRetried(t *testing.T) {
	client, requests := stubClient(t,
		cannedResponse{
			status: http.StatusTooManyRequests,
			header: map[string]string{"Retry-After": "0"},
			body:   `{"error":{"code":"rate_limit_exceeded","message":"per-minute rate limit exceeded","limit_type":"per_minute"}}`,
		},
		cannedResponse{body: `{"status":"healthy","database":"connected","version":"1.0.0"}`},
	)

	health, err := client.Health(context.Background())
	if err != nil {
		t.Fatal(err)
	}

	if health.Status != "healthy" || len(*requests) != 2 {
		t.Errorf("status = %q after %d requests", health.Status, len(*requests))
	}
	if key := (*requests)[0].Header.Get("x-api-key"); key != "" {
		t.Errorf("health sent the API key")
	}
}

func TestDailyLimitIsNotRetried(t *testing.T) {
	client, requests := stubClient(t, cannedResponse{
		status: http.StatusTooManyRequests,
		header: map[string]string{"x-credits-remaining": "0", "x-credits-reset": "41230"},
		body: `{"error":{"code":"credit_limit_exceeded","message":"daily credit limit exceeded",
			"docs_url":"https://www.pkmnprices.com/docs/rate-limits","limit_type":"daily",
			"retry_after":41230,"resets_at":"2026-10-26T00:00:00Z",
			"upgrade_url":"https://www.pkmnprices.com/dashboard?view=billing"}}`,
	})

	_, err := client.Sets.Get(context.Background(), 1)

	if !errors.Is(err, pkmnprices.ErrCreditLimit) || errors.Is(err, pkmnprices.ErrRateLimit) {
		t.Fatalf("err = %v, want only ErrCreditLimit", err)
	}
	if len(*requests) != 1 {
		t.Fatalf("made %d requests, want 1", len(*requests))
	}

	var apiError *pkmnprices.Error
	if !errors.As(err, &apiError) {
		t.Fatalf("err is %T, want *pkmnprices.Error", err)
	}

	if apiError.LimitType != pkmnprices.LimitDaily {
		t.Errorf("LimitType = %q", apiError.LimitType)
	}
	// No Retry-After header here, so the body's retry_after is the fallback.
	if apiError.RetryAfter != 41230*time.Second {
		t.Errorf("RetryAfter = %v", apiError.RetryAfter)
	}
	if apiError.UpgradeURL == "" || apiError.ResetsAt != "2026-10-26T00:00:00Z" {
		t.Errorf("UpgradeURL = %q, ResetsAt = %q", apiError.UpgradeURL, apiError.ResetsAt)
	}
	if remaining := apiError.RateLimit.CreditsRemaining; remaining == nil || *remaining != 0 {
		t.Errorf("CreditsRemaining = %v, want 0", remaining)
	}
}

func TestErrorsMatchTheirSentinels(t *testing.T) {
	cases := []struct {
		status int
		want   error
	}{
		{http.StatusBadRequest, pkmnprices.ErrBadRequest},
		{http.StatusUnauthorized, pkmnprices.ErrUnauthorized},
		{http.StatusForbidden, pkmnprices.ErrForbidden},
		{http.StatusNotFound, pkmnprices.ErrNotFound},
		{http.StatusConflict, pkmnprices.ErrConflict},
	}

	for _, tc := range cases {
		client, _ := stubClient(t, cannedResponse{
			status: tc.status,
			body:   `{"error":{"code":"some_code","message":"nope"}}`,
		})

		_, err := client.Cards.Markers(context.Background())
		if !errors.Is(err, tc.want) {
			t.Errorf("status %d: err = %v, want %v", tc.status, err, tc.want)
		}
	}
}

func TestErrorWithoutABodyStillReportsTheStatus(t *testing.T) {
	client, _ := stubClient(t, cannedResponse{status: http.StatusNotFound, body: "<html>not found</html>"})

	_, err := client.Sets.Get(context.Background(), 404)

	var apiError *pkmnprices.Error
	if !errors.As(err, &apiError) {
		t.Fatalf("err is %T, want *pkmnprices.Error", err)
	}
	if apiError.Status != http.StatusNotFound || apiError.Code != "unknown" {
		t.Errorf("Status = %d, Code = %q", apiError.Status, apiError.Code)
	}
}

func TestMissingAPIKeyFailsBeforeAnyRequest(t *testing.T) {
	transport := roundTripFunc(func(request *http.Request) (*http.Response, error) {
		t.Fatalf("unexpected request to %s", request.URL)
		return nil, nil
	})
	client := pkmnprices.NewClient("", pkmnprices.WithHTTPClient(&http.Client{Transport: transport}))

	_, err := client.Cards.List(context.Background(), nil)
	if !errors.Is(err, pkmnprices.ErrMissingAPIKey) {
		t.Fatalf("err = %v, want ErrMissingAPIKey", err)
	}
}

func TestCancelledContextIsNotRetried(t *testing.T) {
	attempts := 0
	transport := roundTripFunc(func(request *http.Request) (*http.Response, error) {
		attempts++
		return nil, request.Context().Err()
	})
	client := pkmnprices.NewClient("pk_test", pkmnprices.WithHTTPClient(&http.Client{Transport: transport}))

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	_, err := client.Sets.List(ctx, nil)
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("err = %v, want context.Canceled", err)
	}
	if attempts != 1 {
		t.Fatalf("made %d attempts, want 1", attempts)
	}
}

func TestExportStreamsTheFile(t *testing.T) {
	client, requests := stubClient(t, cannedResponse{
		header: map[string]string{
			"Content-Type":                 "application/gzip",
			"Content-Disposition":          `attachment; filename="pkmnprices-cards-2026-10-26.csv.gz"`,
			"x-export-downloads-remaining": "1",
		},
		body: "\x1f\x8b\x08",
	})

	export, err := client.Cards.Export(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	defer export.Body.Close()

	body, err := io.ReadAll(export.Body)
	if err != nil {
		t.Fatal(err)
	}

	if string(body) != "\x1f\x8b\x08" {
		t.Errorf("body = %q", body)
	}
	if export.Filename != "pkmnprices-cards-2026-10-26.csv.gz" {
		t.Errorf("Filename = %q", export.Filename)
	}
	if export.DownloadsRemaining == nil || *export.DownloadsRemaining != 1 {
		t.Errorf("DownloadsRemaining = %v, want 1", export.DownloadsRemaining)
	}
	if got := (*requests)[0].Header.Get("Accept"); got != "application/gzip" {
		t.Errorf("Accept = %q", got)
	}
}

func TestFailedExportIsNotRetried(t *testing.T) {
	client, requests := stubClient(t, cannedResponse{
		status: http.StatusInternalServerError,
		body:   `{"error":{"code":"internal_error","message":"an internal error occurred"}}`,
	})

	_, err := client.Cards.Export(context.Background())

	if !errors.Is(err, pkmnprices.ErrServer) {
		t.Fatalf("err = %v, want ErrServer", err)
	}
	if len(*requests) != 1 {
		t.Fatalf("made %d requests, want 1", len(*requests))
	}
}

func TestQuotaReturnsTheBodyAndRateHeaders(t *testing.T) {
	client, requests := stubClient(t, cannedResponse{
		header: map[string]string{"x-credits-charged": "0", "x-rate-limit": "60", "x-rate-remaining": "59"},
		body: `{"plan":"pro","credits_limit":20000,"credits_used":19999,"credits_remaining":1,
			"credits_balance":1000,"credits_reset":3600,"resets_at":"2026-12-06T00:00:00Z"}`,
	})

	quota, err := client.Quota(context.Background())
	if err != nil {
		t.Fatal(err)
	}

	request := (*requests)[0]
	if request.URL.Path != "/v1/quota" || request.Header.Get("x-api-key") != "pk_test" {
		t.Errorf("requested %s with key %q", request.URL.Path, request.Header.Get("x-api-key"))
	}
	if quota.CreditsRemaining != 1 || quota.CreditsBalance != 1000 || quota.ResetsAt != "2026-12-06T00:00:00Z" {
		t.Errorf("quota = %+v", quota)
	}
	if quota.RateLimit.CreditsCharged == nil || *quota.RateLimit.CreditsCharged != 0 {
		t.Errorf("CreditsCharged = %v", quota.RateLimit.CreditsCharged)
	}
	if quota.RateLimit.RateRemaining == nil || *quota.RateLimit.RateRemaining != 59 {
		t.Errorf("RateRemaining = %v", quota.RateLimit.RateRemaining)
	}
}

func TestCreditsSourceIsSentOnlyWhenSet(t *testing.T) {
	var sources []string
	transport := roundTripFunc(func(request *http.Request) (*http.Response, error) {
		sources = append(sources, request.Header.Get("x-credits-source"))
		return &http.Response{
			StatusCode: http.StatusOK,
			Header:     http.Header{},
			Body:       io.NopCloser(strings.NewReader(`{"id":1}`)),
			Request:    request,
		}, nil
	})
	httpClient := pkmnprices.WithHTTPClient(&http.Client{Transport: transport})

	allowanceOnly := pkmnprices.NewClient("pk_test", httpClient, pkmnprices.WithCreditsSource(pkmnprices.CreditsAllowance))
	if _, err := allowanceOnly.Sets.Get(context.Background(), 1); err != nil {
		t.Fatal(err)
	}
	if _, err := pkmnprices.NewClient("pk_test", httpClient).Sets.Get(context.Background(), 1); err != nil {
		t.Fatal(err)
	}

	if len(sources) != 2 || sources[0] != "allowance" || sources[1] != "" {
		t.Errorf("x-credits-source = %q", sources)
	}
}
