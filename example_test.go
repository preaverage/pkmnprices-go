package pkmnprices_test

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log"
	"os"

	"github.com/preaverage/pkmnprices-go"
)

func Example() {
	client := pkmnprices.NewClient(os.Getenv("PKMNPRICES_API_KEY"))
	ctx := context.Background()

	page, err := client.Cards.List(ctx, &pkmnprices.CardListParams{Name: "charizard", PerPage: 5})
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

func ExampleCardsService_All() {
	client := pkmnprices.NewClient(os.Getenv("PKMNPRICES_API_KEY"))

	params := &pkmnprices.CardListParams{SetID: 123, PerPage: 100}
	for card, err := range client.Cards.All(context.Background(), params) {
		if err != nil {
			log.Fatal(err)
		}

		fmt.Println(card.Number, card.Name)
	}
}

func ExampleCardListingsService_Cardmarket() {
	client := pkmnprices.NewClient(os.Getenv("PKMNPRICES_API_KEY"))

	// Clean raw copies only: graded, signed and altered offers are real but
	// do not set a market price.
	page, err := client.Cards.Listings.Cardmarket(context.Background(), 789, &pkmnprices.CardmarketListingsParams{
		Condition: "Near Mint",
		Graded:    pkmnprices.Ptr(false),
		Signed:    pkmnprices.Ptr(false),
		Altered:   pkmnprices.Ptr(false),
	})
	if err != nil {
		log.Fatal(err)
	}

	for _, offer := range page.Data {
		fmt.Println(offer.Seller, offer.Price, offer.SellerCountry)
	}
}

func ExampleCardsService_Export() {
	client := pkmnprices.NewClient(os.Getenv("PKMNPRICES_API_KEY"))

	export, err := client.Cards.Export(context.Background())
	if err != nil {
		log.Fatal(err)
	}
	defer export.Body.Close()

	file, err := os.Create(export.Filename)
	if err != nil {
		log.Fatal(err)
	}
	defer file.Close()

	if _, err := io.Copy(file, export.Body); err != nil {
		log.Fatal(err)
	}
}

func ExampleError() {
	client := pkmnprices.NewClient(os.Getenv("PKMNPRICES_API_KEY"))

	_, err := client.Cards.Get(context.Background(), 789, &pkmnprices.GetParams{Currency: "eur"})

	var apiError *pkmnprices.Error
	switch {
	case errors.Is(err, pkmnprices.ErrForbidden):
		fmt.Println("this needs a higher plan")
	case errors.Is(err, pkmnprices.ErrCreditLimit) && errors.As(err, &apiError):
		fmt.Println("out of credits until", apiError.ResetsAt, apiError.UpgradeURL)
	case err != nil:
		log.Fatal(err)
	}
}
