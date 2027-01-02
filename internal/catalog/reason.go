package catalog

import "strconv"

// Reason says why known is shown with shown: the same brand, the same kind,
// or else how far apart their years are.
func Reason(shown, known Car) string {
	if known.Brand == shown.Brand {
		return "Also a " + known.Brand
	}
	if known.Kind == shown.Kind {
		if known.Kind != "" && isVowel(known.Kind[0]) {
			return "Also an " + known.Kind
		}
		return "Also a " + known.Kind
	}
	d := known.YearIntroduced - shown.YearIntroduced
	switch {
	case d == 0:
		return "Same year"
	case d == -1:
		return "1 year earlier"
	case d < -1:
		return strconv.Itoa(-d) + " years earlier"
	case d == 1:
		return "1 year later"
	}
	return strconv.Itoa(d) + " years later"
}

func isVowel(b byte) bool {
	switch b {
	case 'a', 'e', 'i', 'o', 'u', 'A', 'E', 'I', 'O', 'U':
		return true
	}
	return false
}
