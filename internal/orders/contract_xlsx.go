package orders

import (
	"errors"
	"fmt"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/xuri/excelize/v2"

	"legkyi/internal/core"
)

// The contract as an Excel file in the layout of the owner's own form (the same grid, merged cells and wording as
// the «ДОГОВІР-ЗАМОВЛЕННЯ» workbook the desk filled by hand). It holds the same values as the printed contract
// (PrintPage.tsx): addresses and times left empty in the order come from the booking, blanks stay empty.

const xlsxType = "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet"

// contractRows is the number of lines in the services table of the paper form; more lines extend it.
const contractRows = 20

// contractFacts are the contract's values after the fallbacks to the booking.
type contractFacts struct {
	cemetery, street                     string
	goodsAddress, goodsTime, goodsDate   string
	bodyAddress, bodyTime, bodyDate      string
	serviceAddress, serviceTime, svcDate string
	signedDate                           string // YYYY-MM-DD, the day the order was placed
}

// facts mirrors the printed contract's fallbacks: the cemetery from the carrying-out, п. 4 from the delivery's pickup,
// п. 5 from the ritual hall. A date is printed only beside an address or a time.
func (a *api) facts(d orderDTO) contractFacts {
	det := d.Details
	tr, b := d.Transport, d.Booking
	f := contractFacts{cemetery: det.Cemetery, street: det.Street, goodsAddress: det.GoodsAddress, goodsTime: det.GoodsTime,
		bodyAddress: det.BodyAddress, bodyTime: det.BodyTime, serviceAddress: det.ServiceAddress, serviceTime: det.ServiceTime}
	if f.cemetery == "" && tr != nil && tr.Carriers != nil {
		f.cemetery = tr.Carriers.To
	}
	if f.street == "" {
		f.street = det.CemeteryAddress
	}
	if f.bodyAddress == "" {
		switch {
		case tr != nil && tr.Delivery != nil && tr.Delivery.From != "":
			f.bodyAddress = tr.Delivery.From
		case b.Delivery != nil:
			f.bodyAddress = b.Delivery.Departure
		}
	}
	if f.bodyTime == "" && b.Delivery != nil {
		f.bodyTime = b.Delivery.Time
	}
	if f.serviceAddress == "" && tr != nil && tr.Ritual != nil {
		f.serviceAddress = tr.Ritual.Name
	}
	if f.serviceTime == "" {
		switch {
		case tr != nil && tr.Ritual != nil && tr.Ritual.Start != "":
			f.serviceTime = tr.Ritual.Start
		case b.Ritual != nil:
			f.serviceTime = b.Ritual.Start
		case f.serviceAddress != "":
			f.serviceTime = det.BurialTime
		}
	}
	dateIf := func(addr, at string) string {
		if addr != "" || at != "" {
			return d.ServiceDate
		}
		return ""
	}
	f.goodsDate, f.bodyDate, f.svcDate = dateIf(f.goodsAddress, f.goodsTime), dateIf(f.bodyAddress, f.bodyTime), dateIf(f.serviceAddress, f.serviceTime)
	if d.PlacedAt != 0 {
		f.signedDate = time.Unix(d.PlacedAt, 0).In(a.zone()).Format("2006-01-02")
	}
	return f
}

var isoDate = regexp.MustCompile(`^(\d{4})-(\d{2})-(\d{2})$`)

// dayMonthYear splits 2026-10-17 into "17", "10", "2026" (the paper form writes «17 числа 10 місяця 2026 року»).
func dayMonthYear(iso string) (day, month, year string) {
	m := isoDate.FindStringSubmatch(iso)
	if m == nil {
		return "", "", ""
	}
	dd, _ := strconv.Atoi(m[3])
	mm, _ := strconv.Atoi(m[2])
	return strconv.Itoa(dd), strconv.Itoa(mm), m[1]
}

// clockText writes 15:00 the way the form does: 15-00.
func clockText(t string) string { return strings.Replace(t, ":", "-", 1) }

// contractFileName is ASCII on purpose (no encoding of the header needed): dogovir-1335.xlsx, else the order's id.
func contractFileName(d orderDTO) string {
	name := strconv.FormatInt(d.ID, 10)
	if n := regexp.MustCompile(`[^0-9A-Za-z_-]+`).ReplaceAllString(d.Details.ContractNo, ""); n != "" {
		name = n
	}
	return "dogovir-" + name + ".xlsx"
}

// contractXLSX builds the workbook.
func (a *api) contractXLSX(d orderDTO) ([]byte, error) {
	x := excelize.NewFile()
	defer x.Close()
	const sh = "Договір"
	if err := x.SetSheetName("Sheet1", sh); err != nil {
		return nil, err
	}
	b := &sheet{f: x, name: sh}
	b.layout()
	det := d.Details
	f := a.facts(d)

	// Header.
	if d.Status == Draft {
		b.text("A1:D1", "ЧЕРНЕТКА — не оформлено", b.style(styleOpts{size: 9, bold: true, color: "C00000"}))
	} else {
		b.text("A1:D1", "Замовлення в програмі № "+strconv.FormatInt(d.ID, 10), b.style(styleOpts{size: 8, color: "808080"}))
	}
	b.text("M1", "Стіл замовлень", b.style(styleOpts{align: "right"}))
	if det.Provider != "" { // whose order it is, above everything else
		b.text("E1:L1", det.Provider, b.style(styleOpts{size: 12, bold: true, align: "right"}))
	}
	b.text("A2:I2", "ДОГОВІР-ЗАМОВЛЕННЯ №", b.style(styleOpts{size: 12, bold: true, align: "right"}))
	b.text("J2:L2", det.ContractNo, b.style(styleOpts{size: 12, bold: true, line: true}))
	b.text("A3:N3", "на організацію та проведення поховання", b.style(styleOpts{size: 12, bold: true, align: "center"}))

	plain := b.style(styleOpts{wrap: true, align: "justify"})
	field := b.style(styleOpts{bold: true, line: true, wrap: true})
	hint := b.style(styleOpts{size: 7, align: "center"})
	b.text("A5:N5", "        Цей договір-замовлення відповідно до положень Закону України «Про поховання та похоронну справу»", plain)
	b.text("A6:C6", "укладено між Замовником", plain)
	b.text("D6:N6", det.Customer, field)
	b.text("A7:N7", "та Виконавцем Комунальним підприємством «Комбінат комунальних підприємств».", plain)
	b.text("A8:N8", "        Предметом укладання договору-замовлення є: організація та проведення поховання померлого", plain)
	b.text("A9:N9", d.Deceased, field)
	b.text("A10:N10", "(прізвище, ім’я та по батькові)", hint)
	b.text("A11:N11", certificateText(det), field)
	b.text("A12:N12", "(номер та дата видачі свідоцтва про смерть, ким видано)", hint)
	b.text("A13:B13", "на кладовищі №", plain)
	b.text("C13:N13", f.cemetery, field)
	b.text("A14:N14", "(назва населеного пункту)", hint)
	b.text("A15", "на вул.", plain)
	b.text("B15:D15", f.street, field)
	b.text("E15", ", ряд", plain)
	b.text("F15:H15", det.Row, field)
	b.text("I15:K15", ", сектор", plain)
	b.text("L15", det.Sector, field)
	b.text("M15", ", місце", plain)
	b.text("N15", det.Plot, field)
	b.when(16, det.BurialTime, d.ServiceDate, "годині дня")
	size, kind := det.GraveSize, det.BurialKind
	if size == "" {
		size = DefaultGraveSize
	}
	if kind == "" {
		kind = DefaultBurialKind
	}
	b.text("A17:N17", "        Розмір могили: "+size+".", plain)
	b.text("A18:N18", "        Вид поховання: "+kind+".", plain)
	b.text("A19:N19", "        Комбінат зобов’язаний:", plain)
	b.text("A20:N20", "        1. Організовувати у визначені Замовником терміни надання у зазначених ним обсягах таких послуг з поховання:", plain)

	// The services table.
	head := b.style(styleOpts{align: "center", wrap: true, border: true})
	for _, h := range [][2]string{{"A21:A22", "№ з/п"}, {"B21:E22", "Найменування послуги"}, {"F21:H22", "Кількість"},
		{"I21:K22", "Ціна однієї послуги"}, {"L21:L22", "ПДВ"}, {"M21:M22", "Загальна сума"}, {"N21:N22", "Примітка"}} {
		b.text(h[0], h[1], head)
	}
	cellL := b.style(styleOpts{border: true, wrap: true})
	cellC := b.style(styleOpts{border: true, align: "center"})
	money := b.style(styleOpts{border: true, align: "right", money: true})
	rows := max(contractRows, len(d.Items))
	shift := rows - contractRows // the rows below the table move down by this many
	for i := range rows {
		r := 23 + i
		b.height(r, 15)
		b.text(fmt.Sprintf("A%d", r), strconv.Itoa(i+1)+".", cellC)
		b.text(fmt.Sprintf("B%d:E%d", r, r), "", cellL)
		b.text(fmt.Sprintf("F%d:H%d", r, r), "", cellC)
		b.text(fmt.Sprintf("I%d:K%d", r, r), "", money)
		b.text(fmt.Sprintf("L%d", r), "", cellC)
		b.text(fmt.Sprintf("M%d", r), "", money)
		b.text(fmt.Sprintf("N%d", r), "", cellL)
		if i < len(d.Items) {
			it := d.Items[i]
			b.set(fmt.Sprintf("B%d", r), it.Name)
			b.set(fmt.Sprintf("F%d", r), it.Quantity)
			b.set(fmt.Sprintf("I%d", r), float64(it.UnitPriceCents)/100)
			b.set(fmt.Sprintf("M%d", r), float64(it.SumCents)/100)
		}
	}
	total := 23 + rows
	b.text(fmt.Sprintf("A%d", total), "", cellC)
	b.text(fmt.Sprintf("B%d:E%d", total, total), "Всього:", b.style(styleOpts{border: true, bold: true}))
	b.text(fmt.Sprintf("F%d:H%d", total, total), "", cellC)
	b.text(fmt.Sprintf("I%d:K%d", total, total), "", cellC)
	b.text(fmt.Sprintf("L%d", total), "", cellC)
	b.text(fmt.Sprintf("M%d", total), "", b.style(styleOpts{border: true, align: "right", money: true, bold: true}))
	b.set(fmt.Sprintf("M%d", total), float64(d.SumCents)/100)
	b.text(fmt.Sprintf("N%d", total), "", cellL)

	// Below the table: the rows of the paper form, moved down when the table is longer.
	r := func(n int) int { return n + shift }
	row := func(n int, cols string) string {
		parts := strings.Split(cols, ":")
		if len(parts) == 1 {
			return fmt.Sprintf("%s%d", cols, r(n))
		}
		return fmt.Sprintf("%s%d:%s%d", parts[0], r(n), parts[1], r(n))
	}
	b.text(row(44, "A:N"), "        2. Ознайомити Замовника з порядком організації поховання, надання пільг при організації поховання та отримання необхідних послуг, з інформацією про захист прав споживачів.", plain)
	b.text(row(45, "A:N"), "        3. Забезпечити доставку предметів похоронної належності (додому, до моргу, лікарні, залу прощання тощо): "+orLine(f.goodsAddress), plain)
	b.when(r(46), f.goodsTime, f.goodsDate, "годині")
	b.text(row(47, "A:N"), "        4. Подати транспортні засоби для перевезення труни з тілом померлого за такою адресою:", plain)
	b.text(row(48, "A:N"), f.bodyAddress, field)
	b.when(r(49), f.bodyTime, f.bodyDate, "годині")
	b.text(row(50, "A:N"), "        5. Забезпечити прибуття транспорту для обслуговування та організатора обряду за адресою:", plain)
	b.text(row(51, "A:N"), f.serviceAddress, field)
	b.when(r(52), f.serviceTime, f.svcDate, "годині дня")
	b.text(row(53, "A:N"), "        6. Забезпечити напис тексту на намогильній (тимчасовій) споруді такого змісту:", plain)
	b.text(row(54, "A:N"), det.Marker, field)
	b.text(row(55, "A:N"), "        7. Забезпечити напис тексту на траурній стрічці до похоронного вінка такого змісту:", plain)
	var ribbons []string
	for i, t := range det.Ribbons {
		ribbons = append(ribbons, strconv.Itoa(i+1)+". "+t)
	}
	b.text(row(56, "A:N"), strings.Join(ribbons, "\n"), field)
	b.height(r(56), float64(max(1, len(ribbons)))*16+4)
	b.text(row(57, "A:C"), "        8. Інші зобов’язання", plain)
	b.text(row(57, "D:N"), det.Other, field)
	b.text(row(59, "A:N"), "        Відповідно до замовлених послуг Замовник зобов’язаний:", plain)
	b.text(row(60, "A:N"), "        вчасно забезпечити оплату послуг та надати комбінату необхідні документи для організації поховання.", plain)
	b.text(row(61, "A:N"), "        Відповідальність Виконавця:", plain)
	b.text(row(62, "A:N"), "        якщо Виконавець не виконує, прострочує надання послуги згідно з договором-замовленням, відповідно до Закону України «Про захист прав споживачів» за кожний день (годину, якщо тривалість виконання визначена в годинах), він сплачує Замовникові пеню в розмірі ____________.", plain)
	b.text(row(63, "A:N"), "        За порушення термінів та неякісне надання послуг, установлених договором-замовленням, Виконавець несе відповідальність згідно з вимогами Закону України «Про захист прав споживачів».", plain)
	b.text(row(64, "A:N"), "        Порядок вирішення спорів:", plain)
	b.text(row(65, "A:N"), "        спори і розбіжності, які виникають внаслідок виконання цього договору-замовлення, вирішуються шляхом переговорів між учасниками. У разі неурегулювання спорів і розбіжностей шляхом переговорів їх розв’язання здійснюється в судовому порядку.", plain)
	b.text(row(66, "A:N"), "        З інформацією щодо надання пільг при оформленні поховання та отримання допомоги на поховання Замовник ознайомлений ________________________", plain)
	b.text(row(67, "A:N"), "(підпис замовника)", hint)
	b.text(row(68, "A:C"), "        Вартість послуг становить:", plain)
	b.text(row(68, "D:N"), Money(d.SumCents)+" ("+amountInWordsShort(d.SumCents)+")", field)
	b.text(row(69, "A:N"), "(сума словами)", hint)

	// Payment: the chosen way is underlined, as the form asks («необхідне підкреслити»).
	cash := b.style(styleOpts{underline: det.Payment == "cash", bold: det.Payment == "cash"})
	b.text(row(71, "A:D"), "Кошти отримано: готівкою чек №", cash)
	var no, rd string
	if det.Payment == "cash" {
		no, rd = det.ReceiptNo, det.ReceiptDate
		if rd == "" {
			rd = d.ServiceDate
		}
	}
	b.text(row(71, "E:G"), no, field)
	b.dateRow(r(71), rd)
	b.text(row(72, "A:N"), "        безготівковим перерахунком (необхідне підкреслити).",
		b.style(styleOpts{underline: det.Payment == "cashless", bold: det.Payment == "cashless"}))
	b.text(row(74, "A:D"), "        Договір-замовлення укладено", plain)
	b.signedRow(r(74), f.signedDate)
	b.text(row(76, "A:N"), "        Договір-замовлення набирає чинності з моменту його укладання і діє до моменту завершення надання всіх послуг, оплачених Замовником.", plain)
	b.text(row(78, "A:N"), "        Договір підписали:", plain)
	b.text(row(80, "A:B"), "        Замовник", plain)
	b.text(row(80, "C:D"), "", field)
	b.text(row(80, "E:N"), det.Customer, plain)
	b.text(row(82, "A:B"), "Виконавець", plain)
	b.text(row(82, "C:D"), "", field)
	b.text(row(82, "E:N"), det.Signer, plain)
	for n, h := range map[int]float64{44: 30, 45: 30, 47: 17, 50: 19, 53: 17, 55: 17, 62: 44, 63: 28, 65: 42, 66: 29, 67: 9, 69: 9, 76: 31} {
		b.height(r(n), h)
	}
	if b.err != nil {
		return nil, b.err
	}
	if err := x.SetDefinedName(&excelize.DefinedName{Name: "_xlnm.Print_Area", Scope: sh,
		RefersTo: fmt.Sprintf("'%s'!$A$1:$N$%d", sh, r(83))}); err != nil {
		return nil, err
	}
	buf, err := x.WriteToBuffer()
	if err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

func orLine(s string) string {
	if s == "" {
		return "______________________________"
	}
	return s
}

// sheet writes cells and remembers the first error.
type sheet struct {
	f      *excelize.File
	name   string
	err    error
	styles map[styleOpts]int
}

type styleOpts struct {
	size                                       float64
	bold, underline, wrap, line, border, money bool
	align, color                               string
}

func (s *sheet) style(o styleOpts) int {
	if s.styles == nil {
		s.styles = map[styleOpts]int{}
	}
	if id, ok := s.styles[o]; ok {
		return id
	}
	size := o.size
	if size == 0 {
		size = 11
	}
	st := &excelize.Style{Font: &excelize.Font{Family: "Times New Roman", Size: size, Bold: o.bold, Color: o.color},
		Alignment: &excelize.Alignment{Horizontal: o.align, Vertical: "center", WrapText: o.wrap}}
	if o.underline {
		st.Font.Underline = "single"
	}
	switch {
	case o.border:
		st.Border = []excelize.Border{{Type: "left", Style: 1, Color: "000000"}, {Type: "right", Style: 1, Color: "000000"},
			{Type: "top", Style: 1, Color: "000000"}, {Type: "bottom", Style: 1, Color: "000000"}}
	case o.line:
		st.Border = []excelize.Border{{Type: "bottom", Style: 1, Color: "000000"}}
	}
	if o.money {
		st.NumFmt = 4 // #,##0.00
	}
	id, err := s.f.NewStyle(st)
	if err != nil && s.err == nil {
		s.err = err
	}
	s.styles[o] = id
	return id
}

// text writes v into a cell or a range ("A2:I2", merged) with a style.
func (s *sheet) text(ref, v string, style int) {
	if s.err != nil {
		return
	}
	first, last := ref, ref
	if i := strings.IndexByte(ref, ':'); i > 0 {
		first, last = ref[:i], ref[i+1:]
		if err := s.f.MergeCell(s.name, first, last); err != nil {
			s.err = err
			return
		}
	}
	if err := s.f.SetCellStyle(s.name, first, last, style); err != nil {
		s.err = err
		return
	}
	if v != "" {
		s.set(first, v)
	}
}

func (s *sheet) set(cell string, v any) {
	if s.err == nil {
		s.err = s.f.SetCellValue(s.name, cell, v)
	}
}

func (s *sheet) height(row int, h float64) {
	if s.err == nil {
		s.err = s.f.SetRowHeight(s.name, row, h)
	}
}

// layout sets the paper form's columns and page: A4 portrait, fitted to one page wide.
func (s *sheet) layout() {
	for col, w := range map[string]float64{"A": 7.14, "B": 9.14, "C": 13.29, "D": 5.86, "E": 7.29, "F": 4, "G": 3.57, "H": 4.43,
		"I": 5.71, "J": 3.43, "K": 1.29, "L": 11.29, "M": 11.86, "N": 9.71} {
		if s.err == nil {
			s.err = s.f.SetColWidth(s.name, col, col, w)
		}
	}
	if s.err != nil {
		return
	}
	size, portrait, one, zero := 9, "portrait", 1, 0
	if err := s.f.SetPageLayout(s.name, &excelize.PageLayoutOptions{Size: &size, Orientation: &portrait, FitToWidth: &one, FitToHeight: &zero}); err != nil {
		s.err = err
		return
	}
	fit := true
	if err := s.f.SetSheetProps(s.name, &excelize.SheetPropsOptions{FitToPage: &fit}); err != nil {
		s.err = err
		return
	}
	l, rgt, t, btm := 0.5, 0.3, 0.4, 0.4
	s.err = s.f.SetPageMargins(s.name, &excelize.PageLayoutMarginsOptions{Left: &l, Right: &rgt, Top: &t, Bottom: &btm})
}

// when writes «о 15-00 годині дня 17 числа 10 місяця 2026 року» on its row (blanks when empty).
func (s *sheet) when(row int, at, iso, hourWord string) {
	plain := s.style(styleOpts{})
	field := s.style(styleOpts{bold: true, line: true, align: "center"})
	day, month, year := dayMonthYear(iso)
	c := func(col string) string { return fmt.Sprintf("%s%d", col, row) }
	rg := func(a, b string) string { return fmt.Sprintf("%s%d:%s%d", a, row, b, row) }
	s.text(c("A"), "       о", plain)
	s.text(c("B"), clockText(at), field)
	s.text(rg("C", "D"), hourWord, plain)
	s.text(c("E"), day, field)
	s.text(rg("F", "H"), "числа", plain)
	s.text(rg("I", "K"), month, field)
	s.text(c("L"), "місяця", plain)
	s.text(c("M"), "", field)
	if year == "" {
		s.text(c("N"), "20___ року", plain)
	} else {
		s.text(c("N"), year+" року", plain)
	}
}

// dateRow writes «від «17» 11 2026 року» beside the cheque number.
func (s *sheet) dateRow(row int, iso string) {
	plain := s.style(styleOpts{})
	field := s.style(styleOpts{bold: true, line: true, align: "center"})
	day, month, year := dayMonthYear(iso)
	s.text(fmt.Sprintf("H%d", row), "від «", plain)
	s.text(fmt.Sprintf("I%d", row), day, field)
	s.text(fmt.Sprintf("J%d", row), "»", plain)
	s.text(fmt.Sprintf("K%d:L%d", row, row), month, field)
	s.text(fmt.Sprintf("M%d", row), orYear(year), plain)
}

// signedRow writes «укладено «17» 11 2026 року».
func (s *sheet) signedRow(row int, iso string) {
	plain := s.style(styleOpts{})
	field := s.style(styleOpts{bold: true, line: true, align: "center"})
	day, month, year := dayMonthYear(iso)
	s.text(fmt.Sprintf("E%d", row), "«"+day, field)
	s.text(fmt.Sprintf("F%d", row), "»", plain)
	s.text(fmt.Sprintf("G%d:I%d", row, row), month, field)
	s.text(fmt.Sprintf("J%d:L%d", row, row), orYear(year), plain)
}

func orYear(y string) string {
	if y == "" {
		return "20___ року"
	}
	return y + " року"
}

// exportContract answers GET /orders/{oid}/contract.xlsx for anyone who may see the order.
func (a *api) exportContract(w http.ResponseWriter, r *http.Request, c *core.Caller) error {
	pm := core.Query(r)
	id := pm.PathInt("oid")
	if err := pm.Err(); err != nil {
		return err
	}
	o, err := loadOrder(r.Context(), a.Read, id)
	if errors.Is(err, errNotFound) || (err == nil && !canSee(c, o)) {
		return err404
	}
	if err != nil {
		return err
	}
	cat, err := a.catalog(r.Context())
	if err != nil {
		return err
	}
	sts, err := a.states(r.Context(), []Order{o})
	if err != nil {
		return err
	}
	var st *core.BookingState
	if s, ok := sts[o.Ref()]; ok {
		st = &s
	}
	d := a.dto(o, st, cat, c)
	data, err := a.contractXLSX(d)
	if err != nil {
		return err
	}
	w.Header().Set("Content-Type", xlsxType)
	w.Header().Set("Content-Disposition", `attachment; filename="`+contractFileName(d)+`"`)
	w.Header().Set("Content-Length", strconv.Itoa(len(data)))
	_, err = w.Write(data)
	return err
}
