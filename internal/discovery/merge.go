package discovery

// MergeAdvertisements keeps independent device-reported services when a later
// probe only receives a subset. New observations take precedence for the same
// service/name/model key. Bound the persisted metadata per address.
func MergeAdvertisements(previous, current []Advertisement) []Advertisement {
	result := []Advertisement{}
	seen := map[Advertisement]bool{}
	for _, list := range [][]Advertisement{current, previous} {
		for _, ad := range list {
			if !seen[ad] && len(result) < 64 {
				seen[ad] = true
				result = append(result, ad)
			}
		}
	}
	return result
}
