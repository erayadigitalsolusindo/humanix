package kpi

import (
	"fmt"
	"math"
	"regexp"
	"strconv"
	"strings"
	"time"
)

var periodRe = regexp.MustCompile(`^(\d{4})(?:-(0[1-9]|1[0-2])|-Q([1-4])|-S([12]))?$`)

// span: rentang tanggal periode YYYY-MM, YYYY-Qn, YYYY-Sn, atau YYYY.
type span struct {
	from   time.Time
	months int
}

func parsePeriod(p string) (span, bool) {
	m := periodRe.FindStringSubmatch(strings.ToUpper(p))
	if m == nil {
		return span{}, false
	}
	year, _ := strconv.Atoi(m[1])
	month, months := 1, 12
	for i, size := range []int{1, 3, 6} {
		if n, err := strconv.Atoi(m[i+2]); err == nil {
			month, months = (n-1)*size+1, size
		}
	}
	return span{time.Date(year, time.Month(month), 1, 0, 0, 0, 0, time.UTC), months}, true
}

func (s span) to() time.Time { return s.from.AddDate(0, s.months, -1) }

// shift: periode sejenis yang berjarak n dari s (negatif = sebelumnya).
func (s span) shift(n int) span { return span{s.from.AddDate(0, n*s.months, 0), s.months} }

func (s span) String() string {
	y, m := s.from.Year(), int(s.from.Month())
	switch s.months {
	case 1:
		return fmt.Sprintf("%04d-%02d", y, m)
	case 3:
		return fmt.Sprintf("%04d-Q%d", y, (m-1)/3+1)
	case 6:
		return fmt.Sprintf("%04d-S%d", y, (m-1)/6+1)
	default:
		return fmt.Sprintf("%04d", y)
	}
}

// scoreOf: capaian realisasi terhadap target, 0–100. lower = makin kecil makin baik (mis. jumlah komplain).
func scoreOf(actual, target float64, direction string) int {
	ratio := 0.0
	switch {
	case direction == "lower" && actual <= target:
		ratio = 1
	case direction == "lower":
		ratio = target / actual
	case target > 0:
		ratio = actual / target
	}
	return int(math.Round(min(ratio, 1) * 100))
}
