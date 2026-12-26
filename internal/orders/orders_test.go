package orders

import (
	"errors"
	"fmt"
	"reflect"
	"strings"
	"testing"

	"legkyi/internal/core"
)

func cents(n int64) *int64 { return &n }

var testCatalog = map[int64]core.CatalogProduct{
	1: {ID: 1, Name: "Труна", Kind: core.ProductGoods, PriceCents: cents(150000)},
	2: {ID: 2, Name: "Бригада", Kind: core.ProductService, PriceCents: cents(30000)},
	3: {ID: 3, Name: "Без ціни"},
}

func input(items ...ItemIn) Input { return Input{ServiceDate: "2026-11-06", Items: items} }

// locs are the fields a validation error names, in order ("booking.delivery.time").
func locs(t *testing.T, err error) []string {
	t.Helper()
	var ve core.ValidationError
	if !errors.As(err, &ve) {
		t.Fatalf("not a validation error: %v", err)
	}
	out := []string{}
	for _, e := range ve.Errs {
		parts := []string{}
		for _, l := range e.Loc[1:] { // after "body"
			parts = append(parts, fmt.Sprint(l))
		}
		out = append(out, strings.Join(parts, "."))
	}
	return out
}

func TestApplyLines(t *testing.T) {
	ticked := Item{ID: 7, Kind: core.ProductGoods, ProductID: 1, Name: "Труна (стара назва)", UnitPriceCents: 140000, Quantity: 2, PreparedAt: 5, PreparedBy: "Склад"}
	old := Order{Items: []Item{ticked}}
	changed := func(f func(*Item)) Item { it := ticked; f(&it); return it }
	for _, c := range []struct {
		name string
		in   ItemIn
		want Item
	}{
		{"an untouched line keeps its name, price and tick", ItemIn{ID: 7, ProductID: 1, Quantity: 2}, ticked},
		{"a ready-by time keeps the tick", ItemIn{ID: 7, ProductID: 1, Quantity: 2, ReadyBy: "09:00"}, changed(func(i *Item) { i.ReadyBy = "09:00" })},
		{"another quantity keeps the price and drops the tick", ItemIn{ID: 7, ProductID: 1, Quantity: 3},
			changed(func(i *Item) { i.Quantity, i.PreparedAt, i.PreparedBy = 3, 0, "" })},
		{"refresh_price takes the catalogue's price and name", ItemIn{ID: 7, ProductID: 1, Quantity: 2, RefreshPrice: true},
			changed(func(i *Item) { i.Name, i.UnitPriceCents = "Труна", 150000 })},
		{"another product takes its own price and drops the tick", ItemIn{ID: 7, ProductID: 2, Quantity: 2},
			Item{ID: 7, Kind: core.ProductService, ProductID: 2, Name: "Бригада", UnitPriceCents: 30000, Quantity: 2}},
		{"a new line", ItemIn{ProductID: 1, Quantity: 1}, Item{Kind: core.ProductGoods, ProductID: 1, Name: "Труна", UnitPriceCents: 150000, Quantity: 1}},
		{"a product without a kind or price is goods at 0", ItemIn{ProductID: 3, Quantity: 1}, Item{Kind: core.ProductGoods, ProductID: 3, Name: "Без ціни", Quantity: 1}},
	} {
		n, err := apply(old, input(c.in), testCatalog)
		if err != nil || len(n.Items) != 1 || n.Items[0] != c.want {
			t.Errorf("%s: %+v, %v", c.name, n.Items, err)
		}
	}
	// A line keeps its snapshot after its product left the catalogue.
	n, err := apply(old, input(ItemIn{ID: 7, ProductID: 1, Quantity: 2}), nil)
	if err != nil || n.Items[0] != ticked {
		t.Errorf("product gone from the catalogue: %+v, %v", n.Items, err)
	}
}

func TestApplyRefusesMalformedContent(t *testing.T) {
	old := Order{Deceased: "Було", Items: []Item{{ID: 7, ProductID: 1, Quantity: 1}}}
	with := func(f func(*Input)) Input { in := input(); f(&in); return in }
	for _, c := range []struct {
		name string
		in   Input
		want []string
	}{
		{"date", Input{ServiceDate: "2026-02-30"}, []string{"service_date"}},
		{"long texts", with(func(i *Input) { i.Deceased, i.Notes = strings.Repeat("я", 201), strings.Repeat("я", 1001) }), []string{"deceased", "notes"}},
		{"ritual time", with(func(i *Input) { i.Booking.Ritual = &RitualPick{Start: "9:30"} }), []string{"booking.ritual.start"}},
		{"crew and final point", with(func(i *Input) { i.Booking.Carriers = &TripPick{Count: 5, FinalKind: "sea"} }), []string{"booking.carriers.count", "booking.carriers.final_kind"}},
		{"line", input(ItemIn{ProductID: 1, ReadyBy: "25:00"}), []string{"items.0.quantity", "items.0.ready_by"}},
		{"line of another order", input(ItemIn{ID: 8, ProductID: 1, Quantity: 1}), []string{"items.0.id"}},
		{"one line twice", input(ItemIn{ID: 7, ProductID: 1, Quantity: 1}, ItemIn{ID: 7, ProductID: 1, Quantity: 2}), []string{"items.1.id"}},
		{"unknown product", input(ItemIn{ProductID: 99, Quantity: 1}), []string{"items.0.product_id"}},
		{"refreshing a product that left the catalogue", input(ItemIn{ID: 7, ProductID: 99, Quantity: 1, RefreshPrice: true}), []string{"items.0.product_id"}},
	} {
		n, err := apply(old, c.in, testCatalog)
		if got := locs(t, err); !reflect.DeepEqual(got, c.want) {
			t.Errorf("%s: %v, want %v", c.name, got, c.want)
		}
		if n.Deceased != "Було" {
			t.Errorf("%s: a refused save changed the order", c.name)
		}
	}
	if _, err := apply(old, input(make([]ItemIn, 201)...), testCatalog); err == nil || locs(t, err)[0] != "items" {
		t.Errorf("201 lines: %v", err)
	}
}

// The client shows the first error, so the order must not change from one request to the next.
func TestValidationErrorsComeInTheFormsOrder(t *testing.T) {
	in := input()
	in.Details = Details{BurialTime: "x", GoodsTime: "x", BodyTime: "x", ServiceTime: "x"}
	in.Booking = Booking{Delivery: &TripPick{Time: "x"}, Carriers: &TripPick{Time: "x"}}
	want := []string{"details.burial_time", "details.goods_time", "details.body_time", "details.service_time", "booking.delivery.time", "booking.carriers.time"}
	for i := 0; i < 50; i++ {
		_, err := apply(Order{}, in, testCatalog)
		if got := locs(t, err); !reflect.DeepEqual(got, want) {
			t.Fatalf("run %d: %v, want %v", i, got, want)
		}
	}
}

func TestDetailsClean(t *testing.T) {
	var errs fieldErrs
	if d := (Details{ContractNo: " 1335 ", GraveSize: " дитячий "}).clean(&errs); len(errs) != 0 ||
		d.ContractNo != "1335" || d.GraveSize != "дитячий" {
		t.Fatalf("new fields: %+v, %v", d, errs)
	}
	d := Details{Customer: "  Олена  ", BurialTime: " 09:30 ", Ribbons: []string{" Від дітей ", " ", ""}, ReceiptDate: " 2026-11-06 ", Payment: "cash"}.clean(&errs)
	if len(errs) != 0 || d.Customer != "Олена" || d.BurialTime != "09:30" || d.ReceiptDate != "2026-11-06" || !reflect.DeepEqual(d.Ribbons, []string{"Від дітей"}) {
		t.Fatalf("%+v, %v", d, errs)
	}
	if d := (Details{}).clean(&errs); d.Ribbons == nil || len(errs) != 0 {
		t.Fatalf("empty details: %+v, %v", d, errs)
	}
	many := make([]string, maxRibbons+1)
	for i := range many {
		many[i] = "стрічка"
	}
	for _, c := range []struct {
		name string
		d    Details
		want string
	}{
		{"long contract number", Details{ContractNo: strings.Repeat("1", 21)}, "details.contract_no"},
		{"long customer", Details{Customer: strings.Repeat("я", 201)}, "details.customer"},
		{"long grave size", Details{GraveSize: strings.Repeat("я", 101)}, "details.grave_size"},
		{"long burial kind", Details{BurialKind: strings.Repeat("я", 201)}, "details.burial_kind"},
		{"negative cemetery", Details{CemeteryID: -1}, "details.cemetery_id"},
		{"receipt date", Details{ReceiptDate: "06.11.2026"}, "details.receipt_date"},
		{"payment", Details{Payment: "later"}, "details.payment"},
		{"long ribbon, by its place in the form", Details{Ribbons: []string{"", strings.Repeat("я", 501)}}, "details.ribbons.1"},
		{"too many ribbons", Details{Ribbons: many}, "details.ribbons"},
	} {
		var errs fieldErrs
		c.d.clean(&errs)
		if got := locs(t, core.ValidationError{Errs: errs}); !reflect.DeepEqual(got, []string{c.want}) {
			t.Errorf("%s: %v", c.name, got)
		}
	}
}

// The desk never sets who signs for the executor: a typed value is dropped and the saved one kept.
func TestApplyKeepsTheSigner(t *testing.T) {
	in := input()
	in.Details.Signer = "Хтось інший"
	n, err := apply(Order{Details: Details{Signer: "Ірина Коваль"}}, in, testCatalog)
	if err != nil || n.Details.Signer != "Ірина Коваль" {
		t.Fatalf("%q, %v", n.Details.Signer, err)
	}
	if n, _ := apply(Order{}, in, testCatalog); n.Details.Signer != "" {
		t.Fatalf("a new draft got a signer: %q", n.Details.Signer)
	}
}

func TestProblems(t *testing.T) {
	complete := func() Order {
		return Order{Deceased: "Петренко", Details: Details{Customer: "Олена", Certificate: "1-СР", CemeteryID: 2, BurialTime: "12:00", ServiceAddress: "МОРГ", Signer: "Т.П."}, Items: []Item{{Name: "Труна", UnitPriceCents: 1, Quantity: 1}},
			Booking: Booking{Ritual: &RitualPick{PlaceID: 1, Start: "10:00"}, Delivery: &TripPick{Departure: "Лікарня", Time: "08:00", CarID: 1},
				Carriers: &TripPick{Count: 4, FinalKind: "cemetery", PlaceID: 2, CarID: 1}}}
	}
	for _, c := range []struct {
		name   string
		change func(*Order)
		want   []string
	}{
		{"complete", func(*Order) {}, nil},
		{"goods only", func(o *Order) { o.Booking = Booking{} }, nil},
		{"names", func(o *Order) { o.Deceased, o.Details.Customer = "", "" }, []string{"details.customer", "deceased"}},
		{"an empty contract", func(o *Order) { *o = Order{} }, []string{"details.customer", "deceased", "details.certificate", "details.cemetery_id",
			"details.burial_time", "details.service_address", "items"}},
		{"the chosen hall is the address", func(o *Order) { o.Details.ServiceAddress = "" }, nil},
		{"cremation", func(o *Order) {
			o.Booking.Carriers.FinalKind, o.Details.CemeteryID, o.Details.BurialTime = "cremation", 0, ""
		}, nil},
		{"a line without a price", func(o *Order) { o.Items[0].UnitPriceCents = 0 }, []string{"items.0"}},
		{"ritual", func(o *Order) { o.Booking.Ritual = &RitualPick{} }, []string{"booking.ritual.place_id", "booking.ritual.start"}},
		{"ritual alone", func(o *Order) { o.Booking.Delivery, o.Booking.Carriers = nil, nil }, []string{"booking"}},
		{"delivery", func(o *Order) { o.Booking.Delivery = &TripPick{} },
			[]string{"booking.delivery.departure", "booking.delivery.time", "booking.delivery.car_id"}},
		{"no ritual: where to and when to carry", func(o *Order) { o.Booking.Ritual = nil }, []string{"booking.delivery.destination", "booking.carriers.time"}},
		{"carriers", func(o *Order) { o.Booking.Carriers = &TripPick{} },
			[]string{"booking.carriers.count", "booking.carriers.final", "booking.carriers.car_id"}},
		{"carriers on the delivery's car", func(o *Order) { o.Booking.SameCar, o.Booking.Carriers.CarID = true, 0 }, nil},
		{"same car without a delivery", func(o *Order) { o.Booking.SameCar, o.Booking.Carriers.CarID, o.Booking.Delivery = true, 0, nil },
			[]string{"booking.carriers.car_id"}},
	} {
		o := complete()
		c.change(&o)
		var got []string
		for _, p := range problems(o) {
			got = append(got, p.Field)
		}
		if !reflect.DeepEqual(got, c.want) {
			t.Errorf("%s: %v, want %v", c.name, got, c.want)
		}
	}
}

func TestDiffLines(t *testing.T) {
	line := Item{ID: 1, ProductID: 1, Name: "Труна", UnitPriceCents: 150000, Quantity: 1, PreparedAt: 5}
	base := Order{ServiceDate: "2026-11-06", Deceased: "Петренко", Items: []Item{line}}
	for _, c := range []struct {
		name   string
		change func(*Order)
		want   []string
	}{
		{"nothing", func(*Order) {}, nil},
		{"fields", func(o *Order) {
			o.Deceased, o.ServiceDate, o.Notes, o.Military = "Коваль", "2026-11-07", "дзвонити", true
		},
			[]string{"ПІБ: Петренко → Коваль", "Дата: 2026-11-06 → 2026-11-07", "Примітки: — → дзвонити", "Позначено як військове"}},
		{"details, long ones without the text", func(o *Order) { o.Details = Details{Row: "3", Marker: strings.Repeat("я", 41)} },
			[]string{"Ряд: — → 3", "Напис на тимчасовій споруді: змінено"}},
		{"contract number, grave and signer", func(o *Order) {
			o.Details = Details{ContractNo: "1335", GraveSize: "дитячий", Signer: "Т.П.Люлько"}
		}, []string{"№ договору: — → 1335", "Розмір могили: — → дитячий", "Підписує від виконавця: — → Т.П.Люлько"}},
		{"quantity with the lost tick", func(o *Order) { o.Items = []Item{line}; o.Items[0].Quantity, o.Items[0].PreparedAt = 2, 0 },
			[]string{"Труна: ×1 → ×2", "Труна: позначку «підготовлено» знято (змінено позицію)"}},
		{"price and time", func(o *Order) {
			o.Items = []Item{line}
			o.Items[0].UnitPriceCents, o.Items[0].ReadyBy = 160000, "09:00"
		}, []string{"Труна: ціна 1 500,00 грн → 1 600,00 грн", "Труна: підготувати до — → 09:00"}},
		{"another product", func(o *Order) { o.Items = []Item{{ID: 1, ProductID: 2, Name: "Хрест", Quantity: 1}} }, []string{"Замінено: Труна → Хрест ×1"}},
		{"added and removed", func(o *Order) { o.Items = []Item{{ProductID: 2, Name: "Хрест", UnitPriceCents: 100, Quantity: 2}} },
			[]string{"Додано: Хрест ×2 (2,00 грн)", "Вилучено: Труна ×1"}},
	} {
		n := base
		c.change(&n)
		if got := diffLines(base, n); !reflect.DeepEqual(got, c.want) {
			t.Errorf("%s: %q, want %q", c.name, got, c.want)
		}
	}
}

func TestMoney(t *testing.T) {
	for in, want := range map[int64]string{0: "0,00 грн", 5: "0,05 грн", 99999: "999,99 грн", 100000: "1 000,00 грн", 123456789: "1 234 567,89 грн", -125000: "−1 250,00 грн"} {
		if got := strings.ReplaceAll(Money(in), "\u00a0", " "); got != want {
			t.Errorf("%d: %q, want %q", in, got, want)
		}
	}
}

func TestOnlyFills(t *testing.T) {
	base := func() Order {
		return Order{ServiceDate: "2026-11-06", Deceased: "Петренко", Details: Details{Customer: "Олена", Ribbons: []string{}},
			Items: []Item{{ProductID: 1, Quantity: 1, UnitPriceCents: 5}}}
	}
	for name, c := range map[string]struct {
		change func(*Order)
		want   bool
	}{
		"nothing":         {func(*Order) {}, true},
		"hall and notes":  {func(o *Order) { o.Booking.Ritual, o.Notes = &RitualPick{PlaceID: 1}, "x" }, true},
		"an empty field":  {func(o *Order) { o.Details.Row, o.Details.Ribbons = "3", []string{"Від дітей"} }, true},
		"a written field": {func(o *Order) { o.Details.Customer = "Ірина" }, false},
		"the date":        {func(o *Order) { o.ServiceDate = "2026-11-07" }, false},
		"the deceased":    {func(o *Order) { o.Deceased = "" }, false},
		"a quantity":      {func(o *Order) { o.Items[0].Quantity = 2 }, false},
		"one more line":   {func(o *Order) { o.Items = append(o.Items, Item{ProductID: 2, Quantity: 1}) }, false},
	} {
		n := base()
		c.change(&n)
		if got := onlyFills(base(), n); got != c.want {
			t.Errorf("%s: %v", name, got)
		}
	}
}

func TestSignerInitials(t *testing.T) {
	for in, want := range map[string]string{
		"Люлько Тетяна Петрівна":   "Т.П.Люлько",
		"Ірина Коваль":             "І.Коваль",
		"  ірина   коваль ":        "І.Коваль",
		"Т.П.Люлько":               "Т.П.Люлько",
		"Люлько Т.П.":              "Люлько Т.П.",
		"desk":                     "desk",
		"Олена-Марія Коваль-Бойко": "О.Коваль-Бойко",
		"":        "",
		"А Б В Г": "А Б В Г",
	} {
		if got := signerInitials(in); got != want {
			t.Errorf("%q: %q, want %q", in, got, want)
		}
	}
}
