package orders

import (
	"strconv"
	"strings"
	"unicode/utf8"
)

// Details are the general fields of the owner's paper form «Договір-замовлення на організацію та проведення
// поховання» (phase 8). They are kept as one JSON column, so the form can grow without a migration. Times left empty
// are filled on the printout from the booking (the delivery's pickup, the ritual). The printed contract is rendered by
// the browser from the order.
type Details struct {
	Customer       string   `json:"customer"`       // Замовник: ПІБ
	CustomerPhone  string   `json:"customer_phone"` // not printed: for the desk
	Certificate    string   `json:"certificate"`    // свідоцтво про смерть: номер, дата видачі, ким видано
	Settlement     string   `json:"settlement"`     // the cemetery's town or village
	Street         string   `json:"street"`
	Row            string   `json:"row"`
	Sector         string   `json:"sector"`
	Plot           string   `json:"plot"`
	BurialTime     string   `json:"burial_time"`     // HH:MM; empty: from the booking
	GoodsAddress   string   `json:"goods_address"`   // п. 3: where the funeral goods are brought
	GoodsTime      string   `json:"goods_time"`      // HH:MM
	BodyAddress    string   `json:"body_address"`    // п. 4: where the coffin is picked up; empty: the delivery's pickup
	BodyTime       string   `json:"body_time"`       // empty: the delivery's time
	ServiceAddress string   `json:"service_address"` // п. 5: where the service car and the organiser come; empty: the ritual place
	ServiceTime    string   `json:"service_time"`    // empty: the ritual's start
	Marker         string   `json:"marker"`          // п. 6: text on the temporary grave marker
	Ribbons        []string `json:"ribbons"`         // п. 7: one text per wreath ribbon
	Other          string   `json:"other"`           // п. 8: other obligations
	Payment        string   `json:"payment"`         // "", "cash", "cashless"
	ReceiptNo      string   `json:"receipt_no"`
	ReceiptDate    string   `json:"receipt_date"` // YYYY-MM-DD
}

const maxRibbons = 10

// clean trims every field and checks lengths and formats; errors go to errs under body.details.<field>.
func (d Details) clean(errs *fieldErrs) Details {
	text := func(name string, s *string, max int) {
		*s = strings.TrimSpace(*s)
		if utf8.RuneCountInString(*s) > max {
			errs.add("Не довше "+strconv.Itoa(max)+" символів", "details", name)
		}
	}
	text("customer", &d.Customer, 200)
	text("customer_phone", &d.CustomerPhone, 50)
	text("certificate", &d.Certificate, 300)
	text("settlement", &d.Settlement, 200)
	text("street", &d.Street, 200)
	text("row", &d.Row, 20)
	text("sector", &d.Sector, 20)
	text("plot", &d.Plot, 20)
	text("goods_address", &d.GoodsAddress, 300)
	text("body_address", &d.BodyAddress, 300)
	text("service_address", &d.ServiceAddress, 300)
	text("marker", &d.Marker, 1000)
	text("other", &d.Other, 1000)
	text("receipt_no", &d.ReceiptNo, 50)
	for name, t := range map[string]*string{"burial_time": &d.BurialTime, "goods_time": &d.GoodsTime, "body_time": &d.BodyTime, "service_time": &d.ServiceTime} {
		*t = strings.TrimSpace(*t)
		if !optTime(*t) {
			errs.add("Час має мати вигляд 09:30", "details", name)
		}
	}
	d.ReceiptDate = strings.TrimSpace(d.ReceiptDate)
	if d.ReceiptDate != "" && !validDate(d.ReceiptDate) {
		errs.add("Дата має мати вигляд 2026-10-31", "details", "receipt_date")
	}
	if d.Payment != "" && d.Payment != "cash" && d.Payment != "cashless" {
		errs.add("Готівкою або безготівково", "details", "payment")
	}
	ribbons := []string{}
	for i, r := range d.Ribbons {
		r = strings.TrimSpace(r)
		if r == "" {
			continue
		}
		if utf8.RuneCountInString(r) > 500 {
			errs.add("Не довше 500 символів", "details", "ribbons", i)
		}
		ribbons = append(ribbons, r)
	}
	if len(ribbons) > maxRibbons {
		errs.add("Не більше "+strconv.Itoa(maxRibbons)+" стрічок", "details", "ribbons")
	}
	d.Ribbons = ribbons
	return d
}

// detailLabels name the fields in a correction's history lines.
var detailLabels = []struct {
	label string
	get   func(Details) string
}{
	{"Замовник", func(d Details) string { return d.Customer }},
	{"Телефон замовника", func(d Details) string { return d.CustomerPhone }},
	{"Свідоцтво про смерть", func(d Details) string { return d.Certificate }},
	{"Населений пункт кладовища", func(d Details) string { return d.Settlement }},
	{"Вулиця", func(d Details) string { return d.Street }},
	{"Ряд", func(d Details) string { return d.Row }},
	{"Сектор", func(d Details) string { return d.Sector }},
	{"Місце", func(d Details) string { return d.Plot }},
	{"Час поховання", func(d Details) string { return d.BurialTime }},
	{"Доставка похоронних речей", func(d Details) string { return joinNonEmpty(d.GoodsAddress, d.GoodsTime) }},
	{"Подача транспорту для труни", func(d Details) string { return joinNonEmpty(d.BodyAddress, d.BodyTime) }},
	{"Транспорт для обслуговування", func(d Details) string { return joinNonEmpty(d.ServiceAddress, d.ServiceTime) }},
	{"Напис на тимчасовій споруді", func(d Details) string { return d.Marker }},
	{"Написи на стрічках", func(d Details) string { return strings.Join(d.Ribbons, " | ") }},
	{"Інші зобов’язання", func(d Details) string { return d.Other }},
	{"Оплата", func(d Details) string { return joinNonEmpty(d.Payment, d.ReceiptNo, d.ReceiptDate) }},
}

func joinNonEmpty(parts ...string) string {
	var out []string
	for _, p := range parts {
		if p != "" {
			out = append(out, p)
		}
	}
	return strings.Join(out, " · ")
}

// detailDiff lists the changed general fields for a correction's history (short values in full, long ones as
// «змінено»).
func detailDiff(a, b Details) []string {
	var out []string
	for _, f := range detailLabels {
		x, y := f.get(a), f.get(b)
		if x == y {
			continue
		}
		switch {
		case utf8.RuneCountInString(x) <= 40 && utf8.RuneCountInString(y) <= 40:
			from, to := x, y
			if from == "" {
				from = "—"
			}
			if to == "" {
				to = "—"
			}
			out = append(out, f.label+": "+from+" → "+to)
		default:
			out = append(out, f.label+": змінено")
		}
	}
	return out
}
