package domain

import "time"

type Kind string
type Operation string
type Reservation string

const (
	Washer     Kind = "washer"
	Dryer      Kind = "dryer"
	ShoeWasher Kind = "shoe_washer"
	Other      Kind = "other"

	Idle    Operation = "idle"
	Running Operation = "running"
	Fault   Operation = "fault"
	Offline Operation = "offline"
	Unknown Operation = "unknown"

	Open        Reservation = "open"
	Reserved    Reservation = "reserved"
	Disabled    Reservation = "disabled"
	Unspecified Reservation = "unknown"
)

// Group is a provider-local selector, e.g. the floor within a shared site.
type Observation struct {
	ExternalID   string
	Group        string
	Name         string
	Kind         Kind
	Operation    Operation
	Reservation  Reservation
	EstimatedEnd *time.Time
}

type Source struct {
	School   string
	Provider string
	Point    string
}
