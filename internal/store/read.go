package store

import (
	"context"
	"database/sql"
	"time"

	"laundry/internal/domain"
)

type Machine struct {
	ID           int64              `json:"id"`
	Name         string             `json:"name"`
	Operator     string             `json:"operator"`
	Kind         domain.Kind        `json:"kind"`
	Operation    domain.Operation   `json:"operation"`
	Reservation  domain.Reservation `json:"reservation"`
	EstimatedEnd *int64             `json:"estimatedEnd"`
	ObservedAt   int64              `json:"observedAt"`
	Stale        bool               `json:"stale"`
}

type Room struct {
	ID         string    `json:"id"`
	Name       string    `json:"name"`
	Incomplete bool      `json:"incomplete"`
	Machines   []Machine `json:"machines"`
}

func (s *Store) Rooms(ctx context.Context, school, building string, now time.Time, ttl time.Duration) ([]Room, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT r.id,r.name,rs.operator,COALESCE(s.observed_at,0),s.failed,
		COALESCE(m.id,0),COALESCE(m.name,''),COALESCE(m.kind,'other'),COALESCE(st.operation,'unknown'),COALESCE(st.reservation,'unknown'),st.estimated_end
		FROM rooms r JOIN room_sources rs ON rs.school=r.school AND rs.room=r.id
		JOIN sources s ON s.id=rs.source
		LEFT JOIN machines m ON m.source=s.id AND (rs.selector='' OR m.group_key=rs.selector)
		LEFT JOIN machine_states st ON st.machine=m.id
		WHERE r.school=? AND r.building=? ORDER BY r.sort_order,m.name,m.id`, school, building)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var rooms []Room
	for rows.Next() {
		var id, name string
		var m Machine
		var failed bool
		if err := rows.Scan(&id, &name, &m.Operator, &m.ObservedAt, &failed, &m.ID, &m.Name, &m.Kind, &m.Operation, &m.Reservation, &m.EstimatedEnd); err != nil {
			return nil, err
		}
		if len(rooms) == 0 || rooms[len(rooms)-1].ID != id {
			rooms = append(rooms, Room{ID: id, Name: name, Machines: []Machine{}})
		}
		r := &rooms[len(rooms)-1]
		age := now.Sub(time.Unix(m.ObservedAt, 0))
		m.Stale = failed || age >= ttl || age < 0
		r.Incomplete = r.Incomplete || m.Stale || m.ID == 0
		if m.ID != 0 {
			r.Machines = append(r.Machines, m)
		}
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if len(rooms) == 0 {
		return nil, sql.ErrNoRows
	}
	return rooms, nil
}
