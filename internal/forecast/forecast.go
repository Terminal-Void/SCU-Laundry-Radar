package forecast

import (
	"math"
	"time"

	"laundry/internal/history"
)

const (
	minTraining = 60
	minChecks   = 30
	minDays     = 3
	checkWindow = 7 * day
	refitEvery  = 10 // minutes
)

type Outlook struct {
	At       int64      `json:"at"`
	Idle     int        `json:"idle"`
	Total    int        `json:"total"`
	Within10 int        `json:"within10"`
	Within30 int        `json:"within30"`
	Unknown  int        `json:"unknown"`
	Rows     []Estimate `json:"rows"`
}

type Estimate struct {
	Minutes  int      `json:"minutes"`
	Training int      `json:"training"`
	Checks   int      `json:"checks"`
	Days     int      `json:"days"`
	MeanIdle *float64 `json:"meanIdle,omitempty"`
	Method   string   `json:"method,omitempty"`
	Scores   []Score  `json:"scores,omitempty"`
}

type Score struct {
	Method string  `json:"method"`
	MAE    float64 `json:"mae"`
}

type model struct {
	Estimate
	beta coefficients
}

func (s series) train(cutoff int64, live history.Counts) []model {
	points := s.origins()
	var models []model
	for _, minutes := range []int{10, 30} {
		models = append(models, s.evaluate(points, cutoff, live, minutes))
	}
	return models
}

func (s series) predict(models []model, now time.Time, live history.Counts) *Outlook {
	current := s.point(now.Unix()/60, live)
	out := &Outlook{At: now.Unix(), Total: live.Total, Idle: live.Idle,
		Within10: live.Endings.Within10, Within30: live.Endings.Within30, Unknown: live.Endings.Unknown}
	for _, m := range models {
		row := m.Estimate
		if row.Method != "" {
			mean := m.beta.predict(current.x, current.idle, live.Total)
			row.MeanIdle = &mean
		}
		out.Rows = append(out.Rows, row)
	}
	return out
}

// The zero coefficients predict no change. All candidates are scored against
// the same outcomes, in machines, after clipping to the physical capacity.
type candidate struct {
	name     string
	learner  *regression
	beta     coefficients
	errorSum float64
}

type replay struct {
	models         []candidate
	pending        []point
	horizon        int64
	total, trained int
	fittedAt       int64
}

// A 30-minute target is unavailable until its actual observation, even
// when the origin precedes the replay boundary.
func (r *replay) advance(s series, at int64) bool {
	cutoff := at / refitEvery * refitEvery
	if cutoff == r.fittedAt {
		return r.trained >= minTraining
	}
	for len(r.pending) > 0 && r.pending[0].minute+r.horizon < cutoff {
		p := r.pending[0]
		r.pending = r.pending[1:]
		after, ok := s[p.minute+r.horizon]
		if !ok {
			continue
		}
		for _, m := range r.models {
			if m.learner != nil {
				m.learner.observe(p.minute, p.x, float64(after.Idle-p.idle)/float64(r.total))
			}
		}
		r.trained++
	}
	if r.trained < minTraining {
		return false
	}
	for i, m := range r.models {
		if m.learner != nil {
			beta, ok := m.learner.fit()
			if !ok {
				return false
			}
			r.models[i].beta = beta
		}
	}
	r.fittedAt = cutoff
	return true
}

func (s series) evaluate(points []point, cutoff int64, live history.Counts, minutes int) model {
	result := model{Estimate: Estimate{Minutes: minutes}}
	models := []candidate{
		{name: "unchanged"},
		{name: "ridge", learner: newRegression(0)},
		{name: "recent", learner: newRegression(3 * day)},
	}
	r := replay{models: models, pending: points, total: live.Total, horizon: int64(minutes)}
	dates := make(map[int64]bool)
	for _, p := range points {
		if p.minute < cutoff-checkWindow || p.minute+r.horizon >= cutoff || (p.idle*2 < live.Total) != (live.Idle*2 < live.Total) {
			continue
		}
		after, ok := s[p.minute+r.horizon]
		if !ok || !r.advance(s, p.minute) {
			continue
		}
		dates[(p.minute+8*60)/day] = true
		result.Checks++
		for i, m := range models {
			estimate := m.beta.predict(p.x, p.idle, live.Total)
			models[i].errorSum += math.Abs(estimate - float64(after.Idle))
		}
	}
	ready := r.advance(s, cutoff)
	result.Training, result.Days = r.trained, len(dates)
	if !ready {
		return result
	}
	best := models[1] // provisional until checks span enough distinct dates
	if result.Checks >= minChecks && result.Days >= minDays {
		best = models[0]
		for _, m := range models {
			result.Scores = append(result.Scores, Score{m.name, m.errorSum / float64(result.Checks)})
			if m.errorSum < best.errorSum {
				best = m
			}
		}
	}
	result.Method, result.beta = best.name, best.beta
	return result
}
