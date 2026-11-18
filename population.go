package pkmnprices

import (
	"context"
	"fmt"
)

// GraderPopulation is one grader's counts for one printing.
type GraderPopulation struct {
	Total int `json:"total"`
	// Gems counts copies at this grader's gem grade or higher.
	Gems int `json:"gems"`
	// GemRate is Gems as a percentage of Total, two decimals.
	GemRate float64 `json:"gem_rate"`
	// Grades counts copies at each numeric grade. Keys are "1" to "10" with
	// halves as "8.5". BGS has no plain "10", only Pristine and BlackLabel.
	Grades map[string]int `json:"grades"`
	// Pristine is 10 Pristine. Nil for a grader that does not issue it (PSA).
	Pristine *int `json:"pristine"`
	// BlackLabel is BGS Black Label or CGC Perfect 10. Nil for a grader with
	// neither.
	BlackLabel *int `json:"black_label"`
	Authentic  int  `json:"authentic"`
	// Altered is CGC's "Authentic Altered". Nil for the other graders.
	Altered *int `json:"altered"`
	// Qualified counts copies graded with a qualifier, such as PSA's OC, MK
	// and ST.
	Qualified int `json:"qualified"`
	// LastPopulationChange is the last day this grader's count changed, as
	// YYYY-MM-DD.
	LastPopulationChange string `json:"last_population_change"`
	// PopReportURL is the grader's own population report page for the set.
	PopReportURL string `json:"pop_report_url"`
	// SpecID is PSA's spec number for the card. Empty for other graders.
	SpecID string `json:"spec_id"`
	// Description is how the grader names the card in its own report.
	Description string `json:"description"`
}

// VariantPopulation is how many copies of one printing PSA, BGS, SGC and CGC
// have graded.
type VariantPopulation struct {
	// Variant is spelled as in price rows, such as "Reverse Holofoil".
	Variant string `json:"variant"`
	// TotalPopulation counts every graded copy across all graders, authentic
	// and qualified included.
	TotalPopulation int `json:"total_population"`
	// TotalGems counts copies at each grader's gem grade or higher: PSA 10,
	// BGS 9.5 and up, SGC 10 and up, CGC 10 and up.
	TotalGems int `json:"total_gems"`
	// GemRate is TotalGems as a percentage of TotalPopulation, two decimals.
	// Nil when nothing has been graded.
	GemRate *float64 `json:"gem_rate"`
	// Grades counts copies at each numeric grade, summed across graders. Keys
	// are "1" to "10" with halves as "8.5". A grade nobody issued is absent.
	Grades map[string]int `json:"grades"`
	// Pristine sums 10 Pristine across BGS, CGC and SGC. It sits above a
	// plain 10 and is not in Grades.
	Pristine int `json:"pristine"`
	// BlackLabel sums BGS Black Label and CGC Perfect 10. It sits above
	// Pristine.
	BlackLabel int `json:"black_label"`
	// Authentic counts copies graded authentic without a numeric grade.
	Authentic int `json:"authentic"`
	// PercentHigher gives, for each key in Grades, the percentage of
	// numerically graded copies that graded higher. PercentHigher["8.5"] is
	// the share that came back a 9 or better, the usual input to a grading
	// ROI estimate.
	PercentHigher map[string]float64 `json:"percent_higher"`
	// Graders holds each grader's own counts, keyed "PSA", "BGS", "SGC" and
	// "CGC". A grader with no copies of this printing on record is absent.
	Graders map[string]GraderPopulation `json:"graders"`
	// LastPopulationChange is the last day any grader's count changed, as
	// YYYY-MM-DD.
	LastPopulationChange string `json:"last_population_change"`
	// UpdatedAt is when these counts were last refreshed.
	UpdatedAt string `json:"updated_at"`
}

// CardPopulation is the graded population of one card. A variant that could
// not be tied to population records is left out, so Variants can be shorter
// than the card's variant list, or empty. An empty list is not a population of
// zero.
type CardPopulation struct {
	CardID   int64               `json:"card_id"`
	Variants []VariantPopulation `json:"variants"`
}

// PopulationParams narrows a population request.
type PopulationParams struct {
	// Variant keeps one variant, spelled as in price rows.
	Variant string
}

func (p *PopulationParams) query() query {
	q := query{}
	if p == nil {
		return q
	}

	q.text("variant", p.Variant)

	return q
}

// Population returns how many copies of a card have been graded, per variant,
// from the PSA, BGS, SGC and CGC population reports. One credit per request.
// Pro plan and up.
func (s *CardsService) Population(
	ctx context.Context,
	id int64,
	params *PopulationParams,
) (*CardPopulation, error) {
	return getJSON[CardPopulation](ctx, s.client, request{
		path:  fmt.Sprintf("/v1/cards/%d/population", id),
		query: params.query(),
	})
}
