package transport

import (
	"context"
	"strings"
	"testing"
	"time"

	"legkyi/internal/core"
)

func hasLine(lines []string, want string) bool {
	for _, l := range lines {
		if l == want {
			return true
		}
	}
	return false
}

func TestOrderDiffLogsTheFieldsOfAnAddedOrRemovedPart(t *testing.T) {
	old := Order{ServiceDate: "2026-11-06", Deceased: "А", Status: Submitted,
		Delivery: &Delivery{CarNumber: "АА 5555 АА", Departure: "вул. Квітуча, 5", Time: "09:00", Destination: "Морг"}}
	next := old
	next.Ritual = &Ritual{PlaceID: 2, Place: "Зал №1", PlaceKind: MourningHouse, Time: "10:00", Minutes: 90}
	next.Carriers = &Carriers{CarNumber: "АА 5555 АА", Departure: "Зал №1", Count: 6, Time: "11:30",
		Final: &Final{Kind: FinalCemetery, PlaceID: 1, Place: "Байкове кладовище"}, Stops: []string{"Церква"}, Bearers: []string{"А", "Б"}}
	lines := orderDiff(old, next)
	for _, want := range []string{
		"Прощання: — → Зал №1, 10:00",
		"Тривалість прощання: — → 90 хв",
		"Винос: — → 11:30 · АА 5555 АА · 6 носіїв · Кладовище: Байкове кладовище",
		"Звідки винос: — → Зал №1",
		"Зупинки виносу: — → Церква",
		"Носії: — → А, Б",
	} {
		if !hasLine(lines, want) {
			t.Errorf("lacks %q:\n%s", want, strings.Join(lines, "\n"))
		}
	}
	// Empty fields of the new part write no «— → —» line; the delivery did not change.
	for _, l := range lines {
		if strings.HasSuffix(l, ": — → —") || strings.Contains(l, "доставки") {
			t.Errorf("unexpected line %q", l)
		}
	}
	// Removing the carriers names the men who were assigned.
	gone := next
	gone.Carriers = nil
	lines = orderDiff(next, gone)
	for _, want := range []string{"Носії: А, Б → —", "Зупинки виносу: Церква → —", "Звідки винос: Зал №1 → —"} {
		if !hasLine(lines, want) {
			t.Errorf("lacks %q:\n%s", want, strings.Join(lines, "\n"))
		}
	}
	// A delivery added with stops lists them.
	noDelivery := next
	noDelivery.Delivery = nil
	withStops := next
	d := *next.Delivery
	d.Stops = []string{"Аптека"}
	withStops.Delivery = &d
	if lines = orderDiff(noDelivery, withStops); !hasLine(lines, "Зупинки доставки: — → Аптека") {
		t.Errorf("delivery stops:\n%s", strings.Join(lines, "\n"))
	}
}

func TestOrderDiffSeesARitualMovedToASameNamedPlaceOfAnotherKind(t *testing.T) {
	old := Order{ServiceDate: "2026-11-06", Deceased: "А", Status: Submitted,
		Ritual: &Ritual{PlaceID: 4, Place: "Морг №1", PlaceKind: MourningHouse, Time: "10:00", Minutes: 60}}
	next := old
	r := *old.Ritual
	r.PlaceID, r.PlaceKind = 3, Morgue
	next.Ritual = &r
	lines := orderDiff(old, next)
	if len(lines) != 1 || lines[0] != "Місце прощання: Морг №1 (зал прощання) → Морг №1 (морг)" {
		t.Fatalf("%q", lines)
	}
	// Another name already says it: no extra line.
	r.Place = "Морг №2"
	if lines = orderDiff(old, next); len(lines) != 1 || lines[0] != "Прощання: Морг №1, 10:00 → Морг №2, 10:00" {
		t.Fatalf("%q", lines)
	}
}

func TestPlaceBusyTextDoesNotRepeatTheHall(t *testing.T) {
	day := time.Date(2026, 11, 6, 0, 0, 0, 0, time.UTC)
	c := Conflict{Place: true, PlaceKind: MourningHouse, Car: "Зал прощання «Світлиця»", Day: day,
		Start: day.Add(10 * time.Hour), End: day.Add(11 * time.Hour)}
	if got := busyText(c, time.UTC); got != "Зал прощання «Світлиця» уже зайнятий: 10:00–11:00. Оберіть інший час або місце." {
		t.Errorf("%q", got)
	}
	c.Car = "Світлиця"
	if got := busyText(c, time.UTC); got != "Зал «Світлиця» уже зайнятий: 10:00–11:00. Оберіть інший час або місце." {
		t.Errorf("%q", got)
	}
	c.PlaceKind, c.Car = Morgue, "Морг №1"
	if got := busyText(c, time.UTC); got != "Місце «Морг №1» уже зайняте: 10:00–11:00. Оберіть інший час або місце." {
		t.Errorf("%q", got)
	}
}

func TestConflictSpanMarksOtherDays(t *testing.T) {
	day := time.Date(2026, 11, 6, 0, 0, 0, 0, time.UTC)
	at := func(d, h, m int) time.Time {
		return day.AddDate(0, 0, d).Add(time.Duration(h)*time.Hour + time.Duration(m)*time.Minute)
	}
	for _, c := range []struct {
		c    Conflict
		want string
	}{
		{Conflict{Day: day, Start: at(0, 9, 0), End: at(0, 13, 0)}, "09:00–13:00"},
		{Conflict{Day: day, Start: at(1, 0, 30), End: at(1, 2, 30)}, "00:30 (наступного дня)–02:30 (наступного дня)"},
		{Conflict{Day: day, Start: at(-1, 23, 30), End: at(0, 1, 30)}, "23:30 (напередодні)–01:30"},
		{Conflict{Day: day, Start: at(2, 0, 30), End: at(2, 1, 30)}, "08.11 00:30–08.11 01:30"},
		{Conflict{Start: at(1, 0, 30), End: at(1, 2, 30)}, "00:30–02:30"}, // no day known
	} {
		if got := c.c.Span(); got != c.want {
			t.Errorf("got %q, want %q", got, c.want)
		}
	}
}

func TestDemoSeedUsesTheBusinessDay(t *testing.T) {
	kyiv, err := time.LoadLocation("Europe/Kyiv")
	if err != nil {
		t.Skip(err)
	}
	// The machine runs on UTC, the desks on Kyiv time: 22:30 UTC on 6 December is already 7 December in Kyiv.
	saved := time.Local
	time.Local = time.UTC
	t.Cleanup(func() { time.Local = saved })
	s := openStore(t)
	ctx := context.Background()
	for _, q := range []string{
		"INSERT INTO organisations (name, archived) VALUES ('Філія А', 0), ('Філія Б', 0)",
		"INSERT INTO users (login, password_hash, organisation_id) VALUES ('a', 'x', 1), ('b', 'x', 2)",
	} {
		if _, err := s.W.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	tx, err := s.W.Begin()
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	if err := seed(ctx, tx, time.Date(2026, 12, 6, 22, 30, 0, 0, time.UTC).In(kyiv), core.SeedTools{}); err != nil {
		t.Fatal(err)
	}
	rows, err := tx.Query("SELECT service_date FROM transport_orders ORDER BY id")
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var days []string
	for rows.Next() {
		var d string
		rows.Scan(&d)
		days = append(days, d)
	}
	if strings.Join(days, ",") != "2026-12-07,2026-12-07" {
		t.Fatalf("demo orders on %v, want the Kyiv day 2026-12-07", days)
	}
}
