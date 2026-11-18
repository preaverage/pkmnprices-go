package pkmnprices

import (
	"context"
	"io"
	"mime"
)

// CardsExport is the whole price catalog as one gzipped CSV: one row per card,
// currency, condition and variant, with the current raw market price.
type CardsExport struct {
	// Body streams the gzip bytes as the server produces them. The caller
	// must close it.
	Body io.ReadCloser
	// Filename is the server's name for the file, such as
	// "pkmnprices-cards-2026-10-26.csv.gz".
	Filename string
	// DownloadsRemaining is how many downloads are left today. Each account
	// gets two per UTC day.
	DownloadsRemaining *int
}

// Export opens the catalog export. Scale plan and up.
//
// The export is not charged in credits, but each account can download it twice
// per UTC day, so it is never retried and the client timeout does not apply:
// cancel ctx to give up on a download.
func (s *CardsService) Export(ctx context.Context) (*CardsExport, error) {
	response, err := s.client.send(ctx, request{path: "/v1/export/cards", accept: acceptGzip})
	if err != nil {
		return nil, err
	}

	// A response without a usable Content-Disposition still has a body worth
	// handing over, so a parse failure leaves the filename empty.
	_, disposition, _ := mime.ParseMediaType(response.Header.Get("Content-Disposition"))

	return &CardsExport{
		Body:               response.Body,
		Filename:           disposition["filename"],
		DownloadsRemaining: intHeader(response.Header, "x-export-downloads-remaining"),
	}, nil
}
