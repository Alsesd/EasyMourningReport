package orders

import (
	"strconv"
	"strings"
)

// The sum in Ukrainian words for the contract («Вартість послуг становить … (сума словами)»). It is the same text as
// the printed contract's (frontend/src/modules/orders/words.ts); the tests of both use the same examples.

var (
	onesM    = []string{"", "один", "два", "три", "чотири", "п’ять", "шість", "сім", "вісім", "дев’ять"}
	onesF    = []string{"", "одна", "дві", "три", "чотири", "п’ять", "шість", "сім", "вісім", "дев’ять"}
	teens    = []string{"десять", "одинадцять", "дванадцять", "тринадцять", "чотирнадцять", "п’ятнадцять", "шістнадцять", "сімнадцять", "вісімнадцять", "дев’ятнадцять"}
	tens     = []string{"", "", "двадцять", "тридцять", "сорок", "п’ятдесят", "шістдесят", "сімдесят", "вісімдесят", "дев’яносто"}
	hundreds = []string{"", "сто", "двісті", "триста", "чотириста", "п’ятсот", "шістсот", "сімсот", "вісімсот", "дев’ятсот"}
)

// plural picks the noun's form after n: [1 гривня, 2–4 гривні, 5+ гривень].
func plural(n int64, one, few, many string) string {
	m10, m100 := n%10, n%100
	switch {
	case m10 == 1 && m100 != 11:
		return one
	case m10 >= 2 && m10 <= 4 && (m100 < 12 || m100 > 14):
		return few
	}
	return many
}

func triple(n int64, feminine bool) []string {
	var out []string
	if h := n / 100; h > 0 {
		out = append(out, hundreds[h])
	}
	rest := n % 100
	if rest >= 10 && rest < 20 {
		return append(out, teens[rest-10])
	}
	if rest/10 > 0 {
		out = append(out, tens[rest/10])
	}
	if rest%10 > 0 {
		if feminine {
			out = append(out, onesF[rest%10])
		} else {
			out = append(out, onesM[rest%10])
		}
	}
	return out
}

var scales = []struct {
	one, few, many string
	feminine       bool
}{
	{"", "", "", true}, // hryvnias are feminine: «одна гривня, дві гривні»
	{"тисяча", "тисячі", "тисяч", true},
	{"мільйон", "мільйони", "мільйонів", false},
	{"мільярд", "мільярди", "мільярдів", false},
}

// numberWords writes a whole number in words, the units in the feminine (for hryvnias).
func numberWords(n int64) string {
	if n <= 0 {
		return "нуль"
	}
	var parts []string
	for scale := 0; n > 0 && scale < len(scales); scale++ {
		if chunk := n % 1000; chunk > 0 {
			words := triple(chunk, scales[scale].feminine)
			if scale > 0 {
				s := scales[scale]
				words = append(words, plural(chunk, s.one, s.few, s.many))
			}
			parts = append([]string{strings.Join(words, " ")}, parts...)
		}
		n /= 1000
	}
	return strings.Join(parts, " ")
}

func kopecks(k int64) string {
	if k < 10 {
		return "0" + strconv.FormatInt(k, 10)
	}
	return strconv.FormatInt(k, 10)
}

// amountInWords: 1245000 cents -> "дванадцять тисяч чотириста п’ятдесят гривень 00 копійок".
func amountInWords(cents int64) string {
	if cents < 0 {
		cents = 0
	}
	uah, kop := cents/100, cents%100
	return numberWords(uah) + " " + plural(uah, "гривня", "гривні", "гривень") + " " + kopecks(kop) + " " + plural(kop, "копійка", "копійки", "копійок")
}

// amountInWordsShort is the owner's paper form's way: "сім тисяч п’ятсот сорок одна грн 00 коп.".
func amountInWordsShort(cents int64) string {
	if cents < 0 {
		cents = 0
	}
	return numberWords(cents/100) + " грн " + kopecks(cents%100) + " коп."
}
