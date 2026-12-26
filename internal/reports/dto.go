package reports

import (
	"legkyi/internal/core"
)

// The JSON shapes of the API (field order is the JSON order).

type pricePointDTO struct {
	Period     string `json:"period"`
	PriceCents int64  `json:"price_cents"`
}

type productDTO struct {
	ID               int64           `json:"id"`
	Name             string          `json:"name"`
	PriceCents       int64           `json:"price_cents"`
	Active           bool            `json:"active"`
	Archived         bool            `json:"archived"`
	Kind             string          `json:"kind"`
	FreePrice        bool            `json:"free_price,omitempty"`
	UsedCount        int             `json:"used_count"`
	MonthPricesCents []int64         `json:"month_prices_cents"`
	PriceHistory     []pricePointDTO `json:"price_history"`
}

type reportInputDTO struct {
	PriceCents   int64  `json:"price_cents"`
	Quantity     int64  `json:"quantity"`
	QuantityCalc int64  `json:"quantity_calc"`
	Label        string `json:"label"`
	SumCents     int64  `json:"sum_cents"`
	FreePrice    bool   `json:"free_price,omitempty"` // the quantity is an amount in hryvnias
}

type reportLineDTO struct {
	ID       int64            `json:"id"`
	Name     string           `json:"name"`
	Repriced bool             `json:"repriced"`
	SumCents int64            `json:"sum_cents"`
	Inputs   []reportInputDTO `json:"inputs"`
}

type inactiveLineDTO struct {
	Name     string `json:"name"`
	Archived bool   `json:"archived"`
	Lines    string `json:"lines"`
	SumCents int64  `json:"sum_cents"`
}

// signatureDTO is one person's mark on a report.
type signatureDTO struct {
	By string `json:"by"`
	At string `json:"signed_at"`
}

// signedDTO (a day's): the employee who submitted it ("submission", kept after an unlock) and, only while the
// report is submitted and the lock is newer than that submission, the administrator who locked it again
// ("locked"). Both are absent until someone submits or locks the day.
type signedDTO struct {
	Submission *signatureDTO `json:"submission,omitempty"`
	Locked     *signatureDTO `json:"locked,omitempty"`
}

func signedOf(status string, s Signatures) signedDTO {
	var d signedDTO
	conv := func(x *Signature) *signatureDTO {
		if x == nil {
			return nil
		}
		return &signatureDTO{By: x.ByName, At: core.ServedTime(x.At)}
	}
	d.Submission = conv(s.Submitted)
	if status == "submitted" && s.Locked != nil && (s.Submitted == nil || s.Locked.At.After(s.Submitted.At)) {
		d.Locked = conv(s.Locked)
	}
	return d
}

type adminReportListItemDTO struct {
	StoreID       int64  `json:"store_id"`
	StoreName     string `json:"store_name"`
	StoreArchived bool   `json:"store_archived"`
	ReportID      *int64 `json:"report_id"`
	Period        string `json:"period"`
	Status        string `json:"status"`
	TotalCents    int64  `json:"total_cents"`
	ItemCount     int    `json:"item_count"`
	// How many days have entries and how many of them are submitted.
	DaysCount     int `json:"days_count"`
	DaysSubmitted int `json:"days_submitted"`
}

type adminReportDTO struct {
	ReportID           int64  `json:"report_id"`
	StoreID            int64  `json:"store_id"`
	StoreName          string `json:"store_name"`
	StoreArchived      bool   `json:"store_archived"`
	CalculationEnabled bool   `json:"calculation_enabled"`
	Period             string `json:"period"`
	Status             string `json:"status"`
	TotalCents         int64  `json:"total_cents"`
	ItemCount          int    `json:"item_count"`
}

type adminReportDetailDTO struct {
	adminReportDTO
	Rows               []reportLineDTO   `json:"rows"`
	InactiveRows       []inactiveLineDTO `json:"inactive_rows"`
	InactiveTotalCents int64             `json:"inactive_total_cents"`
}

type summaryStoreDTO struct {
	ID                 int64  `json:"id"`
	Name               string `json:"name"`
	Archived           bool   `json:"archived"`
	CalculationEnabled bool   `json:"calculation_enabled"`
}

type summaryRowDTO struct {
	Name                string  `json:"name"`
	Note                string  `json:"note"`
	PriceCents          int64   `json:"price_cents"`
	Label               string  `json:"label"`
	Cells               []int64 `json:"cells"`
	CalculationCells    []int64 `json:"calculation_cells"`
	Quantity            int64   `json:"quantity"`
	CalculationQuantity int64   `json:"calculation_quantity"`
	SumCents            int64   `json:"sum_cents"`
	Unknown             bool    `json:"unknown_unit,omitempty"`
	FreePrice           bool    `json:"free_price,omitempty"` // the quantities are amounts in hryvnias
}

type summaryDTO struct {
	Period           string            `json:"period"`
	Day              string            `json:"day,omitempty"` // only for one day's summary
	SubmittedOnly    bool              `json:"submitted_only"`
	Stores           []summaryStoreDTO `json:"stores"`
	Rows             []summaryRowDTO   `json:"rows"`
	StoreTotalsCents []int64           `json:"store_totals_cents"`
	GrandTotalCents  int64             `json:"grand_total_cents"`
}

type reportSettingsDTO struct {
	OrganisationID     int64  `json:"organisation_id"`
	OrganisationName   string `json:"organisation_name"`
	Archived           bool   `json:"archived"`
	CalculationEnabled bool   `json:"calculation_enabled"`
	ReportsCount       int    `json:"reports_count"`
}

type mutationDTO struct {
	ID       int64  `json:"id"`
	Archived bool   `json:"archived"`
	Deleted  bool   `json:"deleted"`
	Message  string `json:"message"`
}

func lineDTOs(rows []LineRow) []reportLineDTO {
	out := make([]reportLineDTO, 0, len(rows))
	for _, row := range rows {
		d := reportLineDTO{ID: row.ID, Name: row.Name, Repriced: row.Repriced, SumCents: row.Sum, Inputs: []reportInputDTO{}}
		for _, in := range row.Inputs {
			d.Inputs = append(d.Inputs, reportInputDTO{in.Price, in.Qty, in.QtyCalc, in.Label, in.Qty * in.Price, in.Free})
		}
		out = append(out, d)
	}
	return out
}

func inactiveDTOs(rows []InactiveRow) []inactiveLineDTO {
	out := make([]inactiveLineDTO, 0, len(rows))
	for _, r := range rows {
		out = append(out, inactiveLineDTO{r.Name, r.Archived, r.Lines, r.Sum})
	}
	return out
}
