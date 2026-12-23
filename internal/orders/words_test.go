package orders

import "testing"

// The same examples as frontend/src/modules/orders/words.test.ts, so the printout and the Excel file agree.
func TestAmountInWords(t *testing.T) {
	for cents, want := range map[int64]string{
		1245000: "дванадцять тисяч чотириста п’ятдесят гривень 00 копійок",
		100:     "одна гривня 00 копійок",
		222:     "дві гривні 22 копійки",
		1101:    "одинадцять гривень 01 копійка",
		0:       "нуль гривень 00 копійок",
	} {
		if got := amountInWords(cents); got != want {
			t.Errorf("%d: %q, want %q", cents, got, want)
		}
	}
	for n, want := range map[int64]string{21000: "двадцять одна тисяча", 2_004_313: "два мільйони чотири тисячі триста тринадцять", 115: "сто п’ятнадцять"} {
		if got := numberWords(n); got != want {
			t.Errorf("%d: %q, want %q", n, got, want)
		}
	}
	// The owner's example contract (34 + 3 851 + 3 656 грн).
	if got := amountInWordsShort(754100); got != "сім тисяч п’ятсот сорок одна грн 00 коп." {
		t.Errorf("short: %q", got)
	}
}
