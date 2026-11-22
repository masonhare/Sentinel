package demo

import "time"

// A finite clinic inventory arrives at progressively longer intervals.
func arrival(index int) time.Duration {
	return time.Duration(2+2*index*index) * time.Second
}
func population(index int) deviceSpec {
	d := clinicCatalog[index]
	return deviceSpec{d.ID, d.Name, d.Category, d.Group, d.Protocol, d.Transport, d.Port}
}
func activePopulation(age time.Duration) []deviceSpec {
	var result []deviceSpec
	for i := range clinicCatalog {
		if age >= arrival(i) {
			result = append(result, population(i))
		}
	}
	return result
}
func discoveryPopulation(age time.Duration) []deviceSpec { return activePopulation(age) }

// Presence alone cannot provide a learned traffic profile. The guest starts
// sending observations thirty seconds after answering discovery.
func trafficPopulation(age time.Duration) []deviceSpec {
	result := activePopulation(age)
	if age < arrival(len(clinicCatalog)-1)+30*time.Second && len(result) == len(clinicCatalog) {
		return result[:len(result)-1]
	}
	return result
}
func populationIndex(ip string) int {
	for i, d := range clinicCatalog {
		if d.ID == ip {
			return i
		}
	}
	return -1
}
