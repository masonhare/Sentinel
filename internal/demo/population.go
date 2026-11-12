package demo

import (
	"fmt"
	"time"
)

// Appearance times model a busy initial inventory, a taper, and occasional
// later connection bursts. No persisted identities are created here.
func arrival(index int) time.Duration {
	seconds := 0
	switch {
	case index < 9:
		seconds = 2 + index/2
	case index < 15:
		seconds = []int{10, 18, 35, 60, 100, 150}[index-9]
	case index < 20:
		seconds = 180 + index - 15
	case index == 20:
		seconds = 300
	case index == 21:
		seconds = 480
	case index < 27:
		seconds = 720 + index - 22
	default:
		seconds = 1200 + (index-27)*300
	}
	return time.Duration(seconds) * time.Second
}
func population(index int) deviceSpec {
	d := catalog[index%len(catalog)]
	d.ID = fmt.Sprintf("10.77.0.%d", index+10)
	if index >= len(catalog) {
		d.Name = fmt.Sprintf("%s %d", d.Name, index/len(catalog)+1)
	}
	return d
}
func activePopulation(age time.Duration) []deviceSpec {
	var result []deviceSpec
	for i := 0; i < 72; i++ {
		if age >= arrival(i) {
			result = append(result, population(i))
		}
	}
	return result
}

// Three endpoints answer discovery from startup. Two later begin sending
// captured traffic; the third remains discovery-only.
func discoveryPopulation(age time.Duration) []deviceSpec {
	result := activePopulation(age)
	for i := 72; i < 75; i++ {
		result = append(result, population(i))
	}
	return result
}
func trafficPopulation(age time.Duration) []deviceSpec {
	result := activePopulation(age)
	if age >= 45*time.Second {
		result = append(result, population(73))
	}
	if age >= 90*time.Second {
		result = append(result, population(74))
	}
	return result
}
func populationIndex(ip string) int {
	for i := 0; i < 75; i++ {
		if population(i).ID == ip {
			return i
		}
	}
	return -1
}
