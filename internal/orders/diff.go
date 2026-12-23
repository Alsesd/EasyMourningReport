package orders

import (
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
)

// The change lines of a correction.

// Money formats cents as «1 250,00 грн».
func Money(c int64) string {
	neg := c < 0
	if neg {
		c = -c
	}
	whole := strconv.FormatInt(c/100, 10)
	var b strings.Builder
	for i, r := range whole {
		if i > 0 && (len(whole)-i)%3 == 0 {
			b.WriteRune(' ')
		}
		b.WriteRune(r)
	}
	s := fmt.Sprintf("%s,%02d грн", b.String(), c%100)
	if neg {
		return "−" + s
	}
	return s
}

func orNone(s string) string {
	if strings.TrimSpace(s) == "" {
		return "—"
	}
	return s
}

// diffLines lists what a correction changes in the order's own content (transport adds its lines from Amend).
func diffLines(old, n Order) []string {
	var out []string
	if old.Deceased != n.Deceased {
		out = append(out, "ПІБ: "+orNone(old.Deceased)+" → "+orNone(n.Deceased))
	}
	if old.ServiceDate != n.ServiceDate {
		out = append(out, "Дата: "+old.ServiceDate+" → "+n.ServiceDate)
	}
	if old.Notes != n.Notes {
		out = append(out, "Примітки: "+orNone(old.Notes)+" → "+orNone(n.Notes))
	}
	out = append(out, detailDiff(old.Details, n.Details)...)
	if old.Military != n.Military {
		out = append(out, map[bool]string{true: "Позначено як військове", false: "Знято позначку «військове»"}[n.Military])
	}
	prev := map[int64]Item{}
	for _, it := range old.Items {
		prev[it.ID] = it
	}
	seen := map[int64]bool{}
	for _, it := range n.Items {
		p, ok := prev[it.ID]
		if it.ID == 0 || !ok {
			out = append(out, fmt.Sprintf("Додано: %s ×%d (%s)", it.Name, it.Quantity, Money(it.Sum())))
			continue
		}
		seen[it.ID] = true
		if p.ProductID != it.ProductID {
			out = append(out, fmt.Sprintf("Замінено: %s → %s ×%d", p.Name, it.Name, it.Quantity))
			continue
		}
		if p.Quantity != it.Quantity {
			out = append(out, fmt.Sprintf("%s: ×%d → ×%d", it.Name, p.Quantity, it.Quantity))
		}
		if p.UnitPriceCents != it.UnitPriceCents {
			out = append(out, fmt.Sprintf("%s: ціна %s → %s", it.Name, Money(p.UnitPriceCents), Money(it.UnitPriceCents)))
		}
		if p.ReadyBy != it.ReadyBy {
			out = append(out, fmt.Sprintf("%s: підготувати до %s → %s", it.Name, orNone(p.ReadyBy), orNone(it.ReadyBy)))
		}
		if p.PreparedAt != 0 && it.PreparedAt == 0 {
			out = append(out, it.Name+": позначку «підготовлено» знято (змінено позицію)")
		}
	}
	for _, it := range old.Items {
		if !seen[it.ID] {
			out = append(out, fmt.Sprintf("Вилучено: %s ×%d", it.Name, it.Quantity))
		}
	}
	return out
}

// sameBooking reports whether two choices are equal.
func sameBooking(a, b Booking) bool {
	x, _ := json.Marshal(a)
	y, _ := json.Marshal(b)
	return string(x) == string(y)
}
