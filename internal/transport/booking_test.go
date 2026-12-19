package transport

import (
	"context"
	"strings"
	"testing"
	"time"
)

func spans(bs []Booking) string {
	var out []string
	for _, b := range bs {
		who := b.Car
		if !b.IsCar() {
			who = b.Place
		}
		out = append(out, b.Part+":"+who+":"+b.Start.Format("02 15:04")+"-"+b.End.Format("02 15:04"))
	}
	return strings.Join(out, ",")
}

func TestOrderBookings(t *testing.T) {
	date := "2026-11-06"
	hall := &Ritual{PlaceID: 7, Place: "Зал", Time: "10:00", Minutes: 60}
	cases := []struct {
		name string
		o    Order
		want string
	}{
		{"one car: one block from pickup to the end of the trip from the ritual",
			Order{ServiceDate: date, Delivery: &Delivery{CarNumber: "АА 1234 ВВ", Time: "09:00"}, Ritual: hall,
				Carriers: &Carriers{CarNumber: "aa-1234-bb", Time: "11:00"}},
			"route:АА1234ВВ:06 09:00-06 13:00,ritual:Зал:06 10:00-06 11:00"},
		{"two cars: two blocks",
			Order{ServiceDate: date, Delivery: &Delivery{CarNumber: "АА 1234 ВВ", Time: "09:00"},
				Carriers: &Carriers{CarNumber: "ВС 5678 АА", Time: "11:00"}},
			"delivery:АА1234ВВ:06 09:00-06 11:00,carry:ВС5678АА:06 11:00-06 13:00"},
		{"the trip length of the order",
			Order{ServiceDate: date, TripMinutes: 150, Delivery: &Delivery{CarNumber: "АА 1234 ВВ", Time: "09:00"}},
			"delivery:АА1234ВВ:06 09:00-06 11:30"},
		{"a part without a car holds nothing; a block crosses midnight",
			Order{ServiceDate: date, Delivery: &Delivery{Time: "09:00"}, Carriers: &Carriers{CarNumber: "ВС 5678 АА", Time: "23:00"}},
			"carry:ВС5678АА:06 23:00-07 01:00"},
		{"a ritual alone holds its place",
			Order{ServiceDate: date, Ritual: &Ritual{PlaceID: 7, Place: "Зал", Time: "22:30", Minutes: 90}},
			"ritual:Зал:06 22:30-07 00:00"},
	}
	for _, c := range cases {
		if got := spans(orderBookings(c.o)); got != c.want {
			t.Errorf("%s:\n got %s\nwant %s", c.name, got, c.want)
		}
	}
	a := Booking{Car: "X", Start: time.Date(2026, 1, 1, 9, 0, 0, 0, time.UTC), End: time.Date(2026, 1, 1, 11, 0, 0, 0, time.UTC)}
	b := a
	b.Start, b.End = a.End, a.End.Add(TripLength)
	if a.Overlaps(b) || b.Overlaps(a) {
		t.Fatal("touching blocks are free")
	}
	b.Start = b.Start.Add(-time.Minute)
	if !a.Overlaps(b) {
		t.Fatal("a minute of overlap is a conflict")
	}
}

func TestFindConflictsCoversCarsPlacesAndNeighbouringDays(t *testing.T) {
	s := openStore(t)
	ctx := context.Background()
	if _, err := s.W.Exec("INSERT INTO organisations (name, archived) VALUES ('Філія', 0)"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.W.Exec("INSERT INTO transport_places (kind, name, name_key, created_at, updated_at) VALUES ('mourning_house', 'Зал', 'зал', 1, 1)"); err != nil {
		t.Fatal(err)
	}
	tx, err := s.W.Begin()
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	now := time.Unix(100, 0)
	add := func(in Input, status string) int64 {
		id, err := CreateOrder(ctx, tx, 1, 0, "x", in, now)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := tx.Exec("UPDATE transport_orders SET status = ? WHERE id = ?", status, id); err != nil {
			t.Fatal(err)
		}
		return id
	}
	// Same car for both parts: one block 09:00–13:00 (delivery 09:00, carry 11:00), and the hall 10:00–11:00.
	route := add(Input{ServiceDate: "2026-11-06", Deceased: "A",
		Delivery: &Delivery{CarNumber: "АА 1234 ВВ", Time: "09:00"},
		Ritual:   &Ritual{PlaceID: 1, Place: "Зал", PlaceKind: MourningHouse, Time: "10:00", Minutes: 60},
		Carriers: &Carriers{CarNumber: "АА 1234 ВВ", Time: "11:00", Count: 6}}, Submitted)
	// A bumped order holds no car but keeps the hall at 15:00; a done one holds nothing.
	bumped := add(Input{ServiceDate: "2026-11-06", Deceased: "B", Delivery: &Delivery{CarNumber: "ВС 5678 АА", Time: "14:00"},
		Ritual: &Ritual{PlaceID: 1, Place: "Зал", PlaceKind: MourningHouse, Time: "15:00", Minutes: 60}}, Bumped)
	add(Input{ServiceDate: "2026-11-06", Deceased: "C", Delivery: &Delivery{CarNumber: "КА 0101 КК", Time: "09:00"}}, Done)
	// Late the day before: the car is held past midnight.
	late := add(Input{ServiceDate: "2026-11-05", Deceased: "D", Delivery: &Delivery{CarNumber: "КК 7777 КК", Time: "23:30"}}, Accepted)
	// Just after midnight the day after, and late on the day itself (running past midnight).
	early := add(Input{ServiceDate: "2026-11-07", Deceased: "E", Delivery: &Delivery{CarNumber: "КА 0202 КК", Time: "00:30"}}, Submitted)
	night := add(Input{ServiceDate: "2026-11-06", Deceased: "F", Delivery: &Delivery{CarNumber: "КА 0303 КК", Time: "23:00"}}, Submitted)

	check := func(in Input, exclude int64, want string) {
		t.Helper()
		in.ServiceDate = "2026-11-06"
		cs, err := FindConflicts(ctx, tx, in, exclude, time.Now())
		if err != nil {
			t.Fatal(err)
		}
		var got []string
		for _, c := range cs {
			kind := "car"
			if c.Place {
				kind = "place"
			}
			got = append(got, kind+":"+itoa(c.OrderID)+":"+c.Span())
		}
		if strings.Join(got, ",") != want {
			t.Errorf("got %v, want %s", got, want)
		}
	}
	car := func(plate, at string) *Delivery { return &Delivery{CarNumber: plate, Time: at} }
	hall := func(at string) *Ritual { return &Ritual{PlaceID: 1, Place: "Зал", Time: at, Minutes: 60} }
	check(Input{Delivery: car("аа1234вв", "12:00")}, 0, "car:"+itoa(route)+":09:00–13:00") // inside the one block
	check(Input{Delivery: car("АА 1234 ВВ", "13:00")}, 0, "")                              // right after it
	check(Input{Delivery: car("АА 1234 ВВ", "07:00")}, 0, "")                              // ends as it starts
	check(Input{Delivery: car("АА 1234 ВВ", "12:00")}, route, "")                          // the order itself
	check(Input{Delivery: car("ВС 5678 АА", "14:00")}, 0, "")                              // bumped: no car
	check(Input{Delivery: car("КА 0101 КК", "09:00")}, 0, "")                              // done
	check(Input{Ritual: hall("15:30")}, 0, "place:"+itoa(bumped)+":15:00–16:00")           // bumped keeps the hall
	check(Input{Ritual: hall("10:30"), Delivery: car("АА 1234 ВВ", "10:00")}, 0,
		"place:"+itoa(route)+":10:00–11:00,car:"+itoa(route)+":09:00–13:00")
	check(Input{Ritual: hall("11:00")}, 0, "")
	// A time on another day than the one checked says so (the desk sees nothing at 00:30 on its own day).
	check(Input{Delivery: car("КК 7777 КК", "00:30")}, 0, "car:"+itoa(late)+":23:30 (напередодні)–01:30")
	check(Input{Delivery: car("КА 0202 КК", "23:00")}, 0, "car:"+itoa(early)+":00:30 (наступного дня)–02:30 (наступного дня)")
	check(Input{Delivery: car("КА 0303 КК", "23:30")}, 0, "car:"+itoa(night)+":23:00–01:00 (наступного дня)")
	check(Input{Delivery: car("КК 7777 КК", "01:30")}, 0, "")
}
