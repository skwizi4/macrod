package transform

import "time"

// FillAfter completes primary with the points of fill dated after its last
// point (D32: the Treasury curve completes FRED's DGS*/DFII10, published a
// business day later). Both are in date order; an empty primary takes all
// of fill. The history of primary is never replaced.
func FillAfter[T any](primary, fill []T, date func(T) time.Time) []T {
	var last time.Time
	if n := len(primary); n > 0 {
		last = date(primary[n-1])
	}
	out := primary
	for _, o := range fill {
		if date(o).After(last) {
			if len(out) == len(primary) {
				out = append(primary[:len(primary):len(primary)], o)
				continue
			}
			out = append(out, o)
		}
	}
	return out
}
