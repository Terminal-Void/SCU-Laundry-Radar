package haile

import (
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"

	"laundry/internal/domain"
)

var numberedDevice = regexp.MustCompile(`(?:^|([0-9]+)[层楼])\s*([0-9]{1,4})号\s*(?:洗衣机|洗鞋机|烘干机|干衣机)?\s*([男女]生专用|白大褂专用)?$`)
var unit = regexp.MustCompile(`[0-9]+单元`)
var namedFloor = regexp.MustCompile(`([0-9]+)[层楼]`)

// Resolve the provider's location before shortening its label. Floor codes
// are sometimes missing or copied across a whole site.
func (d Device) group() string {
	floor := strings.TrimSpace(d.Floor)
	if p := numberedDevice.FindStringSubmatch(d.Name); p != nil && p[1] != "" {
		floor = p[1]
	} else if p := namedFloor.FindStringSubmatch(d.Name); p != nil && p[1] != floor {
		return "unconfirmed"
	}
	if u := unit.FindString(d.Name); u != "" {
		return "u" + strings.TrimSuffix(u, "单元") + ":f" + floor
	}
	return floor
}

func labelDevices(items []domain.Observation) {
	floors := make(map[string]bool)
	parts := make([][]string, len(items))
	for i, item := range items {
		p := numberedDevice.FindStringSubmatch(item.Name)
		if p == nil {
			continue
		}
		if p[1] == "" {
			p[1] = item.Group
		}
		floors[p[1]] = true
		parts[i] = p
	}
	for i, p := range parts {
		if p == nil {
			continue
		}
		n, _ := strconv.Atoi(p[2])
		label := fmt.Sprintf("%02d 号%s", n, p[3])
		if p[1] != "" && (len(floors) > 1 || p[1] != "1") {
			label = p[1] + " 楼 " + label
		}
		if u := unit.FindString(items[i].Name); u != "" {
			label = u + " " + label
		}
		items[i].Name = label
	}
}

type Device struct {
	ID            json.Number `json:"id"`
	DeviceID      json.Number `json:"deviceId"`
	Name          string      `json:"name"`
	Floor         string      `json:"floorCode"`
	Category      string      `json:"categoryCode"`
	State         int         `json:"state"`
	EnableReserve *bool       `json:"enableReserve"`
	ReserveState  *int        `json:"reserveState"`
	FinishTime    string      `json:"finishTime"`
}

func (d Device) Observation() (domain.Observation, error) {
	id := d.ID
	if id == "" {
		id = d.DeviceID
	}
	if id == "" || id == "0" {
		return domain.Observation{}, errors.New("missing haile device ID")
	}
	d.Name = strings.TrimSpace(d.Name)
	m := domain.Observation{ExternalID: id.String(), Name: d.Name, Group: d.group(), Operation: domain.Unknown, Kind: domain.Other, Reservation: domain.Unspecified}
	switch d.Category {
	case "00":
		m.Kind = domain.Washer
	case "01":
		m.Kind = domain.ShoeWasher
	case "02":
		m.Kind = domain.Dryer
	case "":
		switch {
		case strings.Contains(d.Name, "洗鞋"):
			m.Kind = domain.ShoeWasher
		case strings.Contains(d.Name, "烘干"):
			m.Kind = domain.Dryer
		case strings.Contains(d.Name, "洗衣"):
			m.Kind = domain.Washer
		}
	}
	switch d.State {
	case 1:
		m.Operation = domain.Idle
	case 2:
		m.Operation = domain.Running
		if end, err := time.ParseInLocation("2006-01-02 15:04:05", d.FinishTime, time.FixedZone("CST", 8*3600)); err == nil {
			m.EstimatedEnd = &end
		}
		if d.EnableReserve != nil {
			if !*d.EnableReserve {
				m.Reservation = domain.Disabled
			} else if d.ReserveState != nil {
				switch *d.ReserveState {
				case 0:
					m.Reservation = domain.Reserved
				case 1:
					m.Reservation = domain.Open
				}
			}
		}
	case 3:
		m.Operation = domain.Fault
	}
	return m, nil
}
