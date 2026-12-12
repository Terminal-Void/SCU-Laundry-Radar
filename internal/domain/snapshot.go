package domain

// Machine is the normalized snapshot, not the operator's original observation.
type Machine struct {
	ID           int64       `json:"id"`
	Name         string      `json:"name"`
	Operator     string      `json:"operator"`
	Kind         Kind        `json:"kind"`
	Operation    Operation   `json:"operation"`
	Reservation  Reservation `json:"reservation"`
	EstimatedEnd *int64      `json:"estimatedEnd"`
	ObservedAt   int64       `json:"observedAt"`
	Stale        bool        `json:"stale"`
}

type Room struct {
	ID         string    `json:"id"`
	Name       string    `json:"name"`
	Incomplete bool      `json:"incomplete"`
	Machines   []Machine `json:"machines"`
}
