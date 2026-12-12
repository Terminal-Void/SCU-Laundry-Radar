// Package haile reads public laundry status for configured points only.
package haile

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	"laundry/internal/domain"
)

const deviceURL = "https://yshz-user.haier-ioc.com/position/deviceDetailPage"

type Provider struct {
	client *http.Client
	url    string
}

func New() *Provider {
	return &Provider{url: deviceURL, client: &http.Client{
		Timeout:       5 * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}}
}

type pageRequest struct {
	Point    int64  `json:"positionId"`
	Category string `json:"categoryCode"`
	Page     int    `json:"page"`
	PageSize int    `json:"pageSize"`
}

type pageData struct {
	Items []Device `json:"items"`
	Total *int     `json:"total"`
}

func (p *Provider) page(ctx context.Context, query pageRequest) (pageData, error) {
	var result struct {
		Code *int     `json:"code"`
		Data pageData `json:"data"`
	}
	body, err := json.Marshal(query)
	if err != nil {
		return pageData{}, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, p.url, bytes.NewReader(body))
	if err != nil {
		return pageData{}, err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := p.client.Do(req)
	if err != nil {
		return pageData{}, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return pageData{}, fmt.Errorf("haile: HTTP %d", resp.StatusCode)
	}
	const maxBytes = 2 << 20
	data, err := io.ReadAll(io.LimitReader(resp.Body, maxBytes+1))
	if err != nil {
		return pageData{}, err
	}
	if len(data) > maxBytes {
		return pageData{}, errors.New("haile: oversized page")
	}
	if err := json.Unmarshal(data, &result); err != nil {
		return pageData{}, err
	}
	if result.Code == nil || *result.Code != 0 || result.Data.Total == nil || *result.Data.Total < 0 || result.Data.Items == nil {
		return pageData{}, errors.New("haile: unsuccessful or incomplete page")
	}
	return result.Data, nil
}

func (p *Provider) Fetch(ctx context.Context, point string) ([]domain.Observation, error) {
	id, err := strconv.ParseInt(point, 10, 64)
	if err != nil || id <= 0 {
		return nil, errors.New("haile: invalid point")
	}
	var items []domain.Observation
	seen := make(map[string]bool)
	// The unfiltered list contains dispensers with the same names as washers.
	// Filter on the server: the individual records don't carry categoryCode.
	for _, category := range []string{"00", "01", "02"} {
		count, total := 0, -1
		for page := 1; count != total; page++ {
			if page > 10 {
				return nil, errors.New("haile: page limit exceeded")
			}
			data, err := p.page(ctx, pageRequest{Point: id, Category: category, Page: page, PageSize: 100})
			if err != nil {
				return nil, fmt.Errorf("category %s page %d: %w", category, page, err)
			}
			if page == 1 {
				total = *data.Total
			}
			count += len(data.Items)
			if total != *data.Total || count > total || (len(data.Items) == 0 && count < total) {
				return nil, errors.New("haile: inconsistent pagination")
			}
			for _, d := range data.Items {
				if (d.Category != "" && d.Category != category) || strings.Contains(d.Name, "投放器") {
					return nil, errors.New("haile: unexpected device category")
				}
				d.Category = category
				m, err := d.Observation()
				if err != nil {
					return nil, err
				}
				if seen[m.ExternalID] {
					return nil, errors.New("haile: duplicate device across pages or categories")
				}
				seen[m.ExternalID] = true
				items = append(items, m)
			}
		}
	}
	if len(items) == 0 {
		return nil, errors.New("haile: empty point")
	}
	labelDevices(items)
	return items, nil
}
