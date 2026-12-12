package mock

import (
	"context"
	"fmt"
	"time"

	"laundry/internal/domain"
)

type Provider struct{}

func (Provider) Fetch(_ context.Context, point string) ([]domain.Observation, error) {
	now := time.Now()
	var items []domain.Observation
	add := func(group string, kind domain.Kind, state domain.Operation, minutes int, reservation domain.Reservation) {
		id := fmt.Sprintf("%02d", len(items)+1)
		m := domain.Observation{Group: group, ExternalID: id, Name: id + " 号", Kind: kind, Operation: state, Reservation: reservation}
		if minutes > 0 {
			// Repeatable countdown, shared by all readers, independent of page reloads.
			end := now.Truncate(20 * time.Minute).Add(time.Duration(minutes) * time.Minute)
			// Keep the fixture's next cycle ahead of the refresh window. Real
			// operators may instead leave an elapsed estimate pending confirmation.
			if !end.After(now.Add(90 * time.Second)) {
				end = end.Add(20 * time.Minute)
			}
			m.EstimatedEnd = &end
		}
		items = append(items, m)
	}
	switch point {
	case "south":
		add("1", domain.Washer, domain.Idle, 0, domain.Unspecified)
		add("1", domain.Washer, domain.Running, 14, domain.Open)
		add("1", domain.Washer, domain.Idle, 0, domain.Unspecified)
		add("1", domain.Washer, domain.Running, 32, domain.Reserved)
		add("1", domain.Washer, domain.Running, 23, domain.Disabled)
		add("1", domain.Dryer, domain.Idle, 0, domain.Unspecified)
		add("1", domain.Dryer, domain.Running, 41, domain.Disabled)
		add("1", domain.ShoeWasher, domain.Fault, 0, domain.Disabled)
		add("3", domain.Washer, domain.Running, 26, domain.Open)
		add("3", domain.Washer, domain.Idle, 0, domain.Unspecified)
		add("3", domain.Dryer, domain.Running, 17, domain.Disabled)
		add("3", domain.ShoeWasher, domain.Idle, 0, domain.Unspecified)
	case "north":
		add("1", domain.Washer, domain.Running, 30, domain.Disabled)
		add("1", domain.Washer, domain.Running, 12, domain.Open)
		add("1", domain.Dryer, domain.Offline, 0, domain.Unspecified)
	case "east":
		add("2", domain.Washer, domain.Idle, 0, domain.Unspecified)
		add("2", domain.Washer, domain.Running, 27, domain.Disabled)
		add("2", domain.Washer, domain.Running, 0, domain.Unspecified)
		add("2", domain.ShoeWasher, domain.Idle, 0, domain.Unspecified)
	case "west":
		add("1", domain.Washer, domain.Idle, 0, domain.Unspecified)
		add("1", domain.Dryer, domain.Idle, 0, domain.Unspecified)
	default:
		return nil, fmt.Errorf("unknown fixture %q", point)
	}
	return items, nil
}
