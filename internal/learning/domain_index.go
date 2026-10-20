package learning

import (
	"sort"
	"time"
)

// Index once per historical calculation, instead of scanning every captured DNS
// binding for every observation. Client identity and TTL semantics stay intact.
func indexedDomains(state State) func(string, string, time.Time) string {
	type key struct{ device, address string }
	index := make(map[key][]DNSBinding)
	for _, b := range state.DNS {
		k := key{canonical(state, b.ClientIP), b.Address}
		index[k] = append(index[k], b)
	}
	for k := range index {
		sort.SliceStable(index[k], func(i, j int) bool { return index[k][i].Seen.After(index[k][j].Seen) })
	}
	return func(device, address string, at time.Time) string {
		bindings := index[key{device, address}]
		i := sort.Search(len(bindings), func(i int) bool { return !bindings[i].Seen.After(at) })
		for ; i < len(bindings); i++ {
			b := bindings[i]
			if at.Before(b.Expires) && b.Seen.After(time.Time{}) {
				return b.Name
			}
		}
		return ""
	}
}
