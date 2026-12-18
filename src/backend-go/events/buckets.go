package events

// Bucket edges (D-040 Q-5): one table each, so they can change after the
// pilot without touching the call sites.
var (
	lengthEdges = []bucket{{50, "1-49"}, {200, "50-199"}, {1000, "200-999"}}
	lengthTop   = "1000+"
	sizeEdges   = []bucket{{100 << 10, "<100KB"}, {1 << 20, "100KB-1MB"}, {10 << 20, "1-10MB"}}
	sizeTop     = "10MB+"
)

type bucket struct {
	below int64
	name  string
}

func pick(n int64, edges []bucket, top string) string {
	for _, b := range edges {
		if n < b.below {
			return b.name
		}
	}
	return top
}

// LengthBucket is message_sent.length_bucket for a message of n
// characters (runes). An empty message (an image alone) counts as 1-49.
func LengthBucket(n int) string { return pick(int64(n), lengthEdges, lengthTop) }

// SizeBucket is material_*.size_bucket for a file of n bytes.
func SizeBucket(n int64) string { return pick(n, sizeEdges, sizeTop) }

func names(edges []bucket, top string) []string {
	out := make([]string, 0, len(edges)+1)
	for _, b := range edges {
		out = append(out, b.name)
	}
	return append(out, top)
}

func lengthBuckets() []string { return names(lengthEdges, lengthTop) }
func sizeBuckets() []string   { return names(sizeEdges, sizeTop) }

// Minutes is a whole number of minutes, at least 0.
func Minutes(seconds float64) int {
	if seconds < 0 {
		return 0
	}
	return int(seconds / 60)
}
