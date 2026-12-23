package devtest

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync/atomic"
	"time"
)

// SeedOrders adds the test orders once (marked in dev_test_data), through the program's own API as the test users,
// so they pass every check of a real order: placed orders hold real transport bookings, ticks and corrections are
// in the history. It shows every state: drafts (empty and half-filled), placed today and the next days, partly
// prepared, corrected, cancelled, military, without transport, and another division's ritual («Зайнято»).
func SeedOrders(h http.Handler, db *sql.DB, now time.Time) error {
	ctx := context.Background()
	var done int
	if err := db.QueryRowContext(ctx, "SELECT COUNT(*) FROM dev_test_data WHERE key = 'orders'").Scan(&done); err != nil || done > 0 {
		return err
	}
	s := &seeder{h: h, now: now}
	desk1, desk2, sklad := s.as("test1"), s.as("test2"), s.as("test-sklad")
	if s.err != nil {
		return s.err
	}
	day := func(n int) string { return now.AddDate(0, 0, n).Format("2006-01-02") }
	cat := s.catalog(desk1)
	if s.err != nil {
		return s.err
	}
	goods := func(lines ...any) []map[string]any {
		var out []map[string]any
		for i := 0; i < len(lines); i += 2 {
			if id, ok := cat[lines[i].(string)]; ok {
				out = append(out, map[string]any{"product_id": id, "quantity": lines[i+1]})
			}
		}
		return out
	}
	ok := 0
	try := func(name string, f func() error) {
		if err := f(); err != nil {
			log.Printf("test order «%s» not added: %v", name, err)
			return
		}
		ok++
	}

	// 1. Today, division 1: full order with hall, delivery and carrying out; the store has prepared part of the goods.
	try("сьогодні, повне, частково підготовлене", func() error {
		o, err := s.placeWithTransport(desk1, day(0), "Коваленко Марія Іванівна", "Зал прощання на Лук’янівці", "10:00", "Байкове кладовище", 4, false,
			details("Коваленко Андрій Петрович", "Байкове кладовище", "12", "3", "41", "cash", []string{"Дорогій мамі від сина", "Від колег Тест Підрозділу 1"}),
			goods("Труна соснова", 1, "Хрест дерев’яний", 1, "Вінок великий", 1, "Стрічка траурна з написом", 2, "Покривало ритуальне", 1,
				"Копання могили", 1, "Організація та проведення обряду", 1), cat)
		if err != nil {
			return err
		}
		for i, it := range o.Items {
			if it.Kind == "goods" && i < 3 {
				if _, err := s.call(sklad, "PUT", fmt.Sprintf("/api/v1/orders/%d/items/%d/prepared", o.ID, it.ID), map[string]any{"prepared": true}); err != nil {
					return err
				}
			}
		}
		return nil
	})
	// 2. Tomorrow: placed, then corrected (one more wreath), paid by transfer.
	try("завтра, з коригуванням", func() error {
		d := details("Шевченко Олег Миколайович", "Берковецьке кладовище", "7", "11", "5", "cashless", []string{"Любому татові від доньки"})
		items := goods("Труна дубова лакована", 1, "Хрест дерев’яний", 1, "Вінок великий", 1, "Стрічка траурна з написом", 1,
			"Копання могили", 1, "Організація та проведення обряду", 1, "Супровід оркестру", 1)
		o, err := s.placeWithTransport(desk1, day(1), "Шевченко Іван Олегович", "Зал прощання «Світлиця»", "11:00", "Берковецьке кладовище", 6, false, d, items, cat)
		if err != nil {
			return err
		}
		body := o.body
		lines := []map[string]any{}
		for _, it := range o.Items {
			q := it.Quantity
			if it.Name == "Вінок великий" {
				q = 2
			}
			lines = append(lines, map[string]any{"id": it.ID, "product_id": it.ProductID, "quantity": q})
		}
		body["items"] = lines
		body["revision"] = o.Revision
		body["reason"] = "Родина попросила ще один вінок"
		_, err = s.call(desk1, "POST", fmt.Sprintf("/api/v1/orders/%d/correction", o.ID), body)
		return err
	})
	// 3. Tomorrow: military, six carriers, the same car brings the deceased and carries out.
	try("завтра, військове", func() error {
		d := details("Мельник Світлана Василівна", "Лісове кладовище", "1", "Алея Героїв", "17", "", nil)
		d["marker"] = "Мельник Василь Іванович\n1985–2026\nГерой не вмирає"
		_, err := s.placeWithTransport(desk1, day(1), "Мельник Василь Іванович", "Морг №1 (вул. Оранжерейна)", "14:00", "Лісове кладовище", 6, true,
			withMilitary(d), goods("Труна соснова", 1, "Вінок великий", 2, "Стрічка траурна з написом", 2, "Копання могили", 1), cat)
		return err
	})
	// 4. In two days: goods only, no transport (the family takes them).
	try("за два дні, без транспорту", func() error {
		d := details("Бондар Ніна Петрівна", "Байкове кладовище", "", "", "", "cash", []string{"Від онуків"})
		in := map[string]any{"service_date": day(2), "deceased": "Бондар Петро Степанович", "notes": "Родина забирає товари сама о 10:00",
			"details": d, "items": goods("Вінок малий", 2, "Стрічка траурна з написом", 2, "Табличка на хрест", 1)}
		_, err := s.place(desk1, in)
		return err
	})
	// 5. Placed and cancelled.
	try("скасоване", func() error {
		in := map[string]any{"service_date": day(2), "deceased": "Ткаченко Олена Ігорівна", "notes": "",
			"details": details("Ткаченко Ігор", "Лісове кладовище", "", "", "", "", nil), "items": goods("Вінок малий", 1)}
		o, err := s.place(desk1, in)
		if err != nil {
			return err
		}
		_, err = s.call(desk1, "POST", fmt.Sprintf("/api/v1/orders/%d/cancel", o.ID), map[string]any{"revision": o.Revision, "reason": "Родина звернулася до іншого бюро"})
		return err
	})
	// 6. Draft, half-filled: ritual chosen, no customer yet («Готово» lists what is missing).
	try("чернетка, наполовину", func() error {
		av := s.availability(desk1, day(2))
		hall := av.place("Зал прощання «Світлиця»")
		if hall == nil {
			return fmt.Errorf("no hall")
		}
		in := map[string]any{"service_date": day(2), "deceased": "Олійник Григорій Петрович", "notes": "Чекаємо дзвінка від родини",
			"booking": map[string]any{"ritual": map[string]any{"place_id": hall.ID, "start": hall.firstFrom("12:00")}},
			"items":   goods("Труна соснова", 1, "Організація та проведення обряду", 1)}
		_, err := s.call(desk1, "POST", "/api/v1/orders/drafts", in)
		return err
	})
	// 7. Draft with the name only.
	try("чернетка, тільки ПІБ", func() error {
		_, err := s.call(desk1, "POST", "/api/v1/orders/drafts", map[string]any{"service_date": day(0), "deceased": "Іваненко Іван"})
		return err
	})
	// 8. Division 2 today in the hall: division 1 sees it as «Зайнято», without a name.
	try("інший підрозділ, сьогодні", func() error {
		_, err := s.placeWithTransport(desk2, day(0), "Кравчук Анатолій Сергійович", "Зал прощання «Світлиця»", "13:00", "Лісове кладовище", 4, false,
			details("Кравчук Тетяна", "Лісове кладовище", "4", "2", "9", "cash", nil),
			goods("Труна соснова", 1, "Хрест дерев’яний", 1, "Копання могили", 1), cat)
		return err
	})
	// 9. Division 2: a draft for tomorrow.
	try("інший підрозділ, чернетка", func() error {
		_, err := s.call(desk2, "POST", "/api/v1/orders/drafts", map[string]any{"service_date": day(1), "deceased": "Савченко Лідія Іванівна",
			"details": map[string]any{"customer": "Савченко Роман"}})
		return err
	})
	if _, err := db.ExecContext(ctx, "INSERT INTO dev_test_data (key, value) VALUES ('orders', ?)", strconv.Itoa(ok)); err != nil {
		return err
	}
	log.Printf("TEST MODE: %d test orders added", ok)
	return nil
}

// contractNo numbers the test contracts: numbers are typed by hand until an administrator turns them on.
var contractNo atomic.Int64

func details(customer, cemetery, row, sector, plot, payment string, ribbons []string) map[string]any {
	if ribbons == nil {
		ribbons = []string{}
	}
	d := map[string]any{"customer": customer, "certificate": "І-ТТ № 000123, видане Тестовим ВДРАЦС", "row": row, "sector": sector,
		"burial_time": "15:00", "service_address": "Морг №1", "signer": "Т.П.Тестовий", "contract_no": fmt.Sprintf("Т-%d", contractNo.Add(1)),
		"plot": plot, "ribbons": ribbons, "payment": payment, "cemetery_name": cemetery}
	if payment == "cash" {
		d["receipt_no"] = "000777"
	}
	return d
}

func withMilitary(d map[string]any) map[string]any { d["military"] = true; return d }

type seeder struct {
	h   http.Handler
	now time.Time
	err error
}

type user struct{ cookies []*http.Cookie }

func (s *seeder) as(login string) *user {
	u := &user{}
	if s.err != nil {
		return u
	}
	_, err := s.call(u, "POST", "/api/v1/auth/test-login", map[string]any{"login": login})
	if err != nil {
		s.err = fmt.Errorf("sign in as %s: %w", login, err)
	}
	return u
}

func (s *seeder) call(u *user, method, path string, body any) (map[string]any, error) {
	var rd *bytes.Reader
	if body != nil {
		b, _ := json.Marshal(body)
		rd = bytes.NewReader(b)
	} else {
		rd = bytes.NewReader(nil)
	}
	r := httptest.NewRequest(method, "http://dev.test"+path, rd)
	r.RemoteAddr = "127.0.0.1:40000"
	r.Header.Set("Origin", "http://dev.test")
	r.Header.Set("X-Requested-With", "fetch")
	r.Header.Set("Content-Type", "application/json")
	for _, c := range u.cookies {
		r.AddCookie(c)
	}
	w := httptest.NewRecorder()
	s.h.ServeHTTP(w, r)
	for _, c := range w.Result().Cookies() {
		replaced := false
		for i, old := range u.cookies {
			if old.Name == c.Name {
				u.cookies[i], replaced = c, true
			}
		}
		if !replaced {
			u.cookies = append(u.cookies, c)
		}
	}
	if w.Code >= 300 {
		return nil, fmt.Errorf("%s %s: %d %s", method, path, w.Code, strings.TrimSpace(w.Body.String()))
	}
	var out map[string]any
	_ = json.Unmarshal(w.Body.Bytes(), &out)
	return out, nil
}

func (s *seeder) catalog(u *user) map[string]int64 {
	out := map[string]int64{}
	d, err := s.call(u, "GET", "/api/v1/orders/catalog", nil)
	if err != nil {
		s.err = err
		return out
	}
	for _, k := range []string{"goods", "services"} {
		list, _ := d[k].([]any)
		for _, x := range list {
			m := x.(map[string]any)
			out[m["name"].(string)] = int64(m["id"].(float64))
		}
	}
	return out
}

type place struct {
	ID    int64
	Kind  string
	Free  []string
	Busy  int
	Names string
}

func (p *place) firstFrom(from string) string {
	for _, f := range p.Free {
		if f >= from {
			return f
		}
	}
	if len(p.Free) > 0 {
		return p.Free[len(p.Free)-1]
	}
	return from
}

type avail struct {
	places map[string]*place
	cars   []int64
}

func (a avail) place(name string) *place { return a.places[name] }

func (s *seeder) availability(u *user, date string) avail {
	av := avail{places: map[string]*place{}}
	d, err := s.call(u, "GET", "/api/v1/orders/availability?date="+date, nil)
	if err != nil {
		return av
	}
	for _, x := range d["places"].([]any) {
		m := x.(map[string]any)
		p := &place{ID: int64(m["id"].(float64)), Kind: m["kind"].(string)}
		for _, f := range m["free_starts"].([]any) {
			p.Free = append(p.Free, f.(string))
		}
		av.places[m["name"].(string)] = p
	}
	for _, x := range d["cars"].([]any) {
		av.cars = append(av.cars, int64(x.(map[string]any)["id"].(float64)))
	}
	return av
}

type item struct {
	ID, ProductID int64
	Kind, Name    string
	Quantity      int64
}

type order struct {
	ID, Revision int64
	Items        []item
	body         map[string]any
}

func parseOrder(d map[string]any, body map[string]any) order {
	o := order{ID: int64(d["id"].(float64)), Revision: int64(d["revision"].(float64)), body: body}
	list, _ := d["items"].([]any)
	for _, x := range list {
		m := x.(map[string]any)
		o.Items = append(o.Items, item{ID: int64(m["id"].(float64)), ProductID: int64(m["product_id"].(float64)), Kind: m["kind"].(string),
			Name: m["name"].(string), Quantity: int64(m["quantity"].(float64))})
	}
	return o
}

// place creates a draft from in and places it («Готово»).
func (s *seeder) place(u *user, in map[string]any) (order, error) {
	resolveCemetery(in, s.availability(u, in["service_date"].(string)).places)
	d, err := s.call(u, "POST", "/api/v1/orders/drafts", in)
	if err != nil {
		return order{}, err
	}
	o := parseOrder(d, in)
	d, err = s.call(u, "POST", fmt.Sprintf("/api/v1/orders/%d/complete", o.ID), map[string]any{"revision": o.Revision})
	if err != nil {
		return order{}, err
	}
	return parseOrder(d, in), nil
}

// placeWithTransport places an order with a farewell at hall from the first free start at or after from, a delivery
// from the morgue an hour before and the carrying out to the cemetery, trying the cars until both are free.
func (s *seeder) placeWithTransport(u *user, date, deceased, hall, from, cemetery string, count int, sameCar bool, details map[string]any,
	items []map[string]any, _ map[string]int64) (order, error) {
	av := s.availability(u, date)
	h, cem, morgue := av.place(hall), av.place(cemetery), av.place("Морг №2 (вул. Пирогова)")
	if h == nil || cem == nil || morgue == nil {
		return order{}, fmt.Errorf("places missing (%s, %s)", hall, cemetery)
	}
	military, _ := details["military"].(bool)
	delete(details, "military")
	resolveCemetery(map[string]any{"details": details}, av.places)
	in := map[string]any{"service_date": date, "deceased": deceased, "notes": "", "military": military, "details": details, "items": items}
	d, err := s.call(u, "POST", "/api/v1/orders/drafts", in)
	if err != nil {
		return order{}, err
	}
	o := parseOrder(d, in)
	var last error
	starts := []string{}
	for _, f := range h.Free {
		if f >= from {
			starts = append(starts, f)
		}
	}
	for si, start := range starts {
		if si >= 6 {
			break
		}
		for i := 0; i < len(av.cars); i++ {
			for j := 0; j < len(av.cars); j++ {
				if (sameCar && i != j) || (!sameCar && i == j) {
					continue
				}
				delivery := minus(start, 60)
				in["booking"] = map[string]any{
					"ritual":   map[string]any{"place_id": h.ID, "start": start},
					"delivery": map[string]any{"place_id": morgue.ID, "time": delivery, "car_id": av.cars[i]},
					"carriers": map[string]any{"final_kind": "cemetery", "place_id": cem.ID, "count": count, "car_id": av.cars[j]},
					"same_car": sameCar,
				}
				in["revision"] = o.Revision
				d, err := s.call(u, "PUT", fmt.Sprintf("/api/v1/orders/%d/draft", o.ID), in)
				if err != nil {
					return order{}, err
				}
				o = parseOrder(d, in)
				d, err = s.call(u, "POST", fmt.Sprintf("/api/v1/orders/%d/complete", o.ID), map[string]any{"revision": o.Revision})
				if err == nil {
					return parseOrder(d, in), nil
				}
				last = err
			}
		}
	}
	return order{}, fmt.Errorf("no free hall time or cars: %v", last)
}

// resolveCemetery turns details.cemetery_name into the registered place's id.
func resolveCemetery(in map[string]any, places map[string]*place) {
	d, _ := in["details"].(map[string]any)
	if d == nil {
		return
	}
	name, _ := d["cemetery_name"].(string)
	delete(d, "cemetery_name")
	if p := places[name]; p != nil && p.Kind == "cemetery" {
		d["cemetery_id"] = p.ID
	}
}

func minus(hhmm string, min int) string {
	t, err := time.Parse("15:04", hhmm)
	if err != nil {
		return hhmm
	}
	return t.Add(-time.Duration(min) * time.Minute).Format("15:04")
}
