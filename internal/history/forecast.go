package history

import "time"

// Forecast groups past outcomes by the live conditions observable in the UI.
// The client can match a revised ETA without waiting for another history query.
type Forecast struct {
	Minutes  int     `json:"minutes"`
	Total    int     `json:"total"`
	Idle     int     `json:"idle"`
	Ending   int     `json:"ending"`
	Unknown  int     `json:"unknown"`
	Weeks    int     `json:"weeks"`
	MeanIdle float64 `json:"meanIdle"`
}

func forecasts(minutes map[int64]Counts, current time.Time) []Forecast {
	type condition struct{ horizon, total, idle, ending, unknown int }
	type outcomes struct{ sum, n int }
	var result []Forecast
	index := make(map[condition]int)
	// Average within each matching week first, so denser polling doesn't
	// give a single evening more weight than all the others combined.
	for week := 1; week <= 4; week++ {
		start := current.AddDate(0, 0, -7*week).Unix() / 60
		observed := make(map[condition]outcomes)
		for minute := start; minute < start+60; minute++ {
			before := minutes[minute]
			if before.Endings == nil {
				continue
			}
			for _, horizon := range horizons {
				after, ok := minutes[minute+int64(horizon)]
				if !ok || after.Total != before.Total {
					continue
				}
				key := condition{
					horizon: horizon, total: before.Total, idle: before.Idle,
					ending: before.Endings.within(horizon), unknown: before.Endings.Unknown,
				}
				if _, exists := index[key]; !exists {
					index[key] = len(result)
					result = append(result, Forecast{
						Minutes: horizon, Total: key.total, Idle: key.idle,
						Ending: key.ending, Unknown: key.unknown,
					})
				}
				batch := observed[key]
				observed[key] = outcomes{batch.sum + after.Idle, batch.n + 1}
			}
		}
		for key, batch := range observed {
			f := &result[index[key]]
			f.Weeks++
			f.MeanIdle += float64(batch.sum) / float64(batch.n)
		}
	}
	qualified := result[:0]
	for _, f := range result {
		if f.Weeks >= MinDays {
			f.MeanIdle /= float64(f.Weeks)
			qualified = append(qualified, f)
		}
	}
	return qualified
}
