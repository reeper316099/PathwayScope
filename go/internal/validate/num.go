package validate

import "math"

// finite reports whether x is a real number.
func finite(x float64) bool { return !math.IsNaN(x) && !math.IsInf(x, 0) }

// floor rounds down.
func floor(x float64) float64 { return math.Floor(x) }

// minFloat returns the smaller of two numbers.
func minFloat(a, b float64) float64 { return math.Min(a, b) }
