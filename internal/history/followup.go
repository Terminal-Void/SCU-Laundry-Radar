package history

var horizons = [...]int{10, 30}

func (e Endings) within(minutes int) int {
	if minutes == 10 {
		return e.Within10
	}
	return e.Within30
}

// FollowUp measures availability of the selected pool, not whether a specific
// device finished on time. Consecutive readings are not independent trials.
type FollowUp struct {
	Minutes   int `json:"minutes"`
	Samples   int `json:"samples"`
	Available int `json:"available"`
}

func followUps(minutes map[int64]Counts) []FollowUp {
	var result []FollowUp
	for _, horizon := range horizons {
		row := FollowUp{Minutes: horizon}
		for minute, before := range minutes {
			if before.Idle != 0 || before.Endings == nil {
				continue
			}
			ending := before.Endings.within(horizon)
			after, ok := minutes[minute+int64(horizon)]
			if ending == 0 || !ok || after.Total != before.Total {
				continue
			}
			row.Samples++
			if after.Idle > 0 {
				row.Available++
			}
		}
		if row.Samples > 0 {
			result = append(result, row)
		}
	}
	return result
}
