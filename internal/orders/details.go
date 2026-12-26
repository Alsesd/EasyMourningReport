package orders

import (
	"context"
	"database/sql"

	"legkyi/internal/core"
	"strconv"
	"strings"
	"unicode/utf8"
)

// Details are the general fields of the owner's paper form «Договір-замовлення на організацію та проведення
// поховання» (phase 8). They are kept as one JSON column, so the form can grow without a migration. Times left empty
// are filled on the printout from the booking (the delivery's pickup, the ritual). The printed contract is rendered by
// the browser from the order.
type Details struct {
	// The private ritual provider the order comes from (order_providers), chosen by id; its name is kept as it was then.
	ProviderID int64  `json:"provider_id"`
	Provider   string `json:"provider"`
	// For the desk only, never printed: whom to call (Contact alone is enough to book a slot ahead), a second person to
	// call, the customer's address and the cause of death.
	Contact        string `json:"contact"`
	ContactReserve string `json:"contact_reserve"`
	Address        string `json:"address"`
	DeathCause     string `json:"death_cause"`
	// CertificateIssuer is who issued the death certificate; printed after its number (certificateText).
	CertificateIssuer string `json:"certificate_issuer"`
	ContractNo        string `json:"contract_no"` // the number written on the paper contract («ДОГОВІР-ЗАМОВЛЕННЯ № …»)
	Customer          string `json:"customer"`    // Замовник: ПІБ
	Certificate       string `json:"certificate"` // свідоцтво про смерть: номер, дата видачі
	// The cemetery: one of the registered places (transport), chosen by id. Its name and address are kept as they were
	// when chosen (set by the server), so renaming or retiring the place does not change the order.
	CemeteryID      int64    `json:"cemetery_id"`
	Cemetery        string   `json:"cemetery"`
	CemeteryAddress string   `json:"cemetery_address"`
	Street          string   `json:"street"` // empty: the cemetery's address on print
	Row             string   `json:"row"`
	Sector          string   `json:"sector"`
	Plot            string   `json:"plot"`
	BurialTime      string   `json:"burial_time"`     // HH:MM; empty: a blank on print
	GraveSize       string   `json:"grave_size"`      // «Розмір могили»; empty: DefaultGraveSize on print
	BurialKind      string   `json:"burial_kind"`     // «Вид поховання»; empty: DefaultBurialKind on print
	GoodsAddress    string   `json:"goods_address"`   // п. 3: where the funeral goods are brought
	GoodsTime       string   `json:"goods_time"`      // HH:MM
	BodyAddress     string   `json:"body_address"`    // п. 4: where the coffin is picked up; empty: the delivery's pickup
	BodyTime        string   `json:"body_time"`       // empty: the delivery's time
	ServiceAddress  string   `json:"service_address"` // п. 5: where the service car and the organiser come; empty: the ritual place
	ServiceTime     string   `json:"service_time"`    // empty: the ritual's start
	Marker          string   `json:"marker"`          // п. 6: text on the temporary grave marker
	Ribbons         []string `json:"ribbons"`         // п. 7: one text per wreath ribbon
	Other           string   `json:"other"`           // п. 8: other obligations
	Payment         string   `json:"payment"`         // "", "cash", "cashless"
	ReceiptNo       string   `json:"receipt_no"`
	ReceiptDate     string   `json:"receipt_date"` // YYYY-MM-DD
	Signer          string   `json:"signer"`       // who signs for the executor: set by the server at «Готово» (the placing employee's name), never by the desk
}

// The grave size and the kind of burial printed when the order leaves them empty (the wording of the owner's form).
const (
	DefaultGraveSize  = "стандартний"
	DefaultBurialKind = "закопування в могилі труни з тілом померлого"
)

const maxRibbons = 10

// clean trims every field and checks lengths and formats; errors go to errs under body.details.<field>.
func (d Details) clean(errs *fieldErrs) Details {
	text := func(name string, s *string, max int) {
		*s = strings.TrimSpace(*s)
		if utf8.RuneCountInString(*s) > max {
			errs.add("Не довше "+strconv.Itoa(max)+" символів", "details", name)
		}
	}
	text("contract_no", &d.ContractNo, 20)
	if d.ProviderID < 0 {
		errs.add("Оберіть службу зі списку", "details", "provider_id")
	}
	text("customer", &d.Customer, 200)
	text("certificate", &d.Certificate, 300)
	text("certificate_issuer", &d.CertificateIssuer, 200)
	text("death_cause", &d.DeathCause, 300)
	text("contact", &d.Contact, 100)
	text("contact_reserve", &d.ContactReserve, 100)
	text("address", &d.Address, 300)
	if d.CemeteryID < 0 {
		errs.add("Оберіть кладовище зі списку", "details", "cemetery_id")
	}
	text("street", &d.Street, 200)
	text("row", &d.Row, 20)
	text("sector", &d.Sector, 20)
	text("plot", &d.Plot, 20)
	text("grave_size", &d.GraveSize, 100)
	text("burial_kind", &d.BurialKind, 200)
	text("goods_address", &d.GoodsAddress, 300)
	text("body_address", &d.BodyAddress, 300)
	text("service_address", &d.ServiceAddress, 300)
	text("marker", &d.Marker, 1000)
	text("other", &d.Other, 1000)
	text("receipt_no", &d.ReceiptNo, 50)
	// In the form's order, never over a map: the first error is the one the desk is shown.
	clock := func(name string, t *string) {
		*t = strings.TrimSpace(*t)
		if !optTime(*t) {
			errs.add("Час має мати вигляд 09:30", "details", name)
		}
	}
	clock("burial_time", &d.BurialTime)
	clock("goods_time", &d.GoodsTime)
	clock("body_time", &d.BodyTime)
	clock("service_time", &d.ServiceTime)
	d.ReceiptDate = strings.TrimSpace(d.ReceiptDate)
	if d.ReceiptDate != "" && !core.ValidDate(d.ReceiptDate) {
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
	{"№ договору", func(d Details) string { return d.ContractNo }},
	{"Приватна служба", func(d Details) string { return d.Provider }},
	{"Замовник", func(d Details) string { return d.Customer }},
	{"Свідоцтво про смерть", func(d Details) string { return d.Certificate }},
	{"Ким видано", func(d Details) string { return d.CertificateIssuer }},
	{"Причина смерті", func(d Details) string { return d.DeathCause }},
	{"Телефон", func(d Details) string { return d.Contact }},
	{"Запасний контакт", func(d Details) string { return d.ContactReserve }},
	{"Адреса", func(d Details) string { return d.Address }},
	{"Кладовище", func(d Details) string { return d.Cemetery }},
	{"Вулиця", func(d Details) string { return d.Street }},
	{"Ряд", func(d Details) string { return d.Row }},
	{"Сектор", func(d Details) string { return d.Sector }},
	{"Місце", func(d Details) string { return d.Plot }},
	{"Час поховання", func(d Details) string { return d.BurialTime }},
	{"Розмір могили", func(d Details) string { return d.GraveSize }},
	{"Вид поховання", func(d Details) string { return d.BurialKind }},
	{"Підписує від виконавця", func(d Details) string { return d.Signer }},
	{"Доставка похоронних речей", func(d Details) string { return joinNonEmpty(d.GoodsAddress, d.GoodsTime) }},
	{"Подача транспорту для труни", func(d Details) string { return joinNonEmpty(d.BodyAddress, d.BodyTime) }},
	{"Транспорт для обслуговування", func(d Details) string { return joinNonEmpty(d.ServiceAddress, d.ServiceTime) }},
	{"Напис на тимчасовій споруді", func(d Details) string { return d.Marker }},
	{"Написи на стрічках", func(d Details) string { return strings.Join(d.Ribbons, " | ") }},
	{"Інші зобов’язання", func(d Details) string { return d.Other }},
	{"Оплата", func(d Details) string { return joinNonEmpty(payLabel(d.Payment), d.ReceiptNo, d.ReceiptDate) }},
}

// certificateText is the certificate as the paper form has it: «номер та дата видачі, ким видано» on one line.
func certificateText(d Details) string {
	if d.Certificate == "" || d.CertificateIssuer == "" {
		return d.Certificate + d.CertificateIssuer
	}
	return d.Certificate + ", " + d.CertificateIssuer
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

// checkChoices checks what is chosen from the lists of other tables: the cemetery and the private provider.
func (a *api) checkChoices(ctx context.Context, tx *sql.Tx, n *Order, old Order) error {
	if err := checkProvider(ctx, tx, &n.Details, old.Details); err != nil {
		return err
	}
	return a.checkCemetery(ctx, tx, n, old)
}

// checkCemetery checks the chosen cemetery against the registered places (through the transport contract) and keeps
// its name and address on the order. An unchanged choice keeps its snapshot, so an order stays valid when the place is
// later renamed or retired.
func (a *api) checkCemetery(ctx context.Context, tx *sql.Tx, n *Order, old Order) error {
	d := &n.Details
	if d.CemeteryID == 0 {
		d.Cemetery, d.CemeteryAddress = "", ""
		return nil
	}
	if d.CemeteryID == old.Details.CemeteryID && old.Details.Cemetery != "" {
		d.Cemetery, d.CemeteryAddress = old.Details.Cemetery, old.Details.CemeteryAddress
		return nil
	}
	bad := core.ValidationError{Errs: []core.FieldError{{Loc: []any{"body", "details", "cemetery_id"}, Msg: "Оберіть кладовище зі списку", Type: "value_error"}}}
	if a.Bookings == nil {
		return bad
	}
	av, err := a.Bookings.Availability(ctx, tx, n.ServiceDate, n.Ref(), n.OrgID, a.Now())
	if err != nil {
		return err
	}
	for _, p := range av.Places {
		if p.ID == d.CemeteryID && p.Kind == "cemetery" {
			d.Cemetery, d.CemeteryAddress = p.Name, p.Address
			return nil
		}
	}
	return bad
}

// payLabel names how an order was paid in the history and the audit log.
func payLabel(p string) string {
	switch p {
	case "cash":
		return "готівкою (чек)"
	case "cashless":
		return "безготівково"
	}
	return ""
}

// signerInitials writes an employee's account name the way the contract signs: «Т.П.Люлько». Three words are read in
// the official order (surname, name, patronymic: «Люлько Тетяна Петрівна»), two as name and surname («Ірина Коваль»
// → «І.Коваль»); a single word, a name with a dot already in it, or more than three words stay as they are.
func signerInitials(name string) string {
	w := strings.Fields(name)
	initial := func(s string) string {
		r, _ := utf8.DecodeRuneInString(s)
		return strings.ToUpper(string(r)) + "."
	}
	if strings.Contains(name, ".") {
		return strings.Join(w, " ")
	}
	surname := func(s string) string {
		r, n := utf8.DecodeRuneInString(s)
		return strings.ToUpper(string(r)) + s[n:]
	}
	switch len(w) {
	case 2:
		return initial(w[0]) + surname(w[1])
	case 3:
		return initial(w[1]) + initial(w[2]) + surname(w[0])
	}
	return strings.Join(w, " ")
}
