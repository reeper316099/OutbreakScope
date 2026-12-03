// Package dataio reads and writes the files OutbreakScope works with: case-count CSVs, scenario JSON, CSV exports and the bundled datasets.
// It depends only on the numerical core, never on the user interface, so it is tested on its own.
package dataio

import (
	"math"
	"strconv"
	"strings"
)

// jsString formats a number the way JavaScript's String(number) does (shortest round-trip digits; exponent only below 1e-6 or from 1e21).
func jsString(x float64) string {
	switch {
	case math.IsNaN(x):
		return "NaN"
	case math.IsInf(x, 1):
		return "Infinity"
	case math.IsInf(x, -1):
		return "-Infinity"
	case x == 0:
		return "0"
	}
	if a := math.Abs(x); a < 1e-6 || a >= 1e21 {
		s := strconv.FormatFloat(x, 'e', -1, 64)
		i := strings.IndexByte(s, 'e')
		mant, exp := s[:i], s[i+1:]
		sign := exp[0]
		digits := strings.TrimLeft(exp[1:], "0")
		return mant + "e" + string(sign) + digits
	}
	return strconv.FormatFloat(x, 'f', -1, 64)
}

// num formats a number for CSV with 12 significant digits (like JavaScript's String(Number(x.toPrecision(12)))); empty for NaN and infinities.
func num(x float64) string {
	if math.IsNaN(x) || math.IsInf(x, 0) {
		return ""
	}
	rounded, _ := strconv.ParseFloat(strconv.FormatFloat(x, 'g', 12, 64), 64)
	return jsString(rounded)
}
