package nasdaq

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"time"

	"macro-collector/internal/model"
)

// EconomicSource is consensus.source of Nasdaq's economic calendar (D31).
const EconomicSource = "nasdaq"

// economicZone is the zone of the calendar's "gmt" column: a fixed UTC−5,
// without daylight saving (LOOKUP CN2: ZEW at 05:00 = 11:00 CET in
// November, the ECB at 07:15 = 14:15 CEST in June).
var economicZone = time.FixedZone("UTC-5", -5*3600)

// EconomicDay returns the events of day (a calendar day in UTC−5) in
// countries (all if empty). The API lists under date=D the events of D−1
// (LOOKUP CN2), so day+1 is requested.
func (c *Client) EconomicDay(ctx context.Context, endpoint string, day time.Time, countries []string) ([]model.ConsensusEvent, error) {
	req := time.Date(day.Year(), day.Month(), day.Day(), 0, 0, 0, 0, time.UTC).AddDate(0, 0, 1)
	body, err := c.http.Get(ctx, strings.ReplaceAll(endpoint, "{date}", req.Format(time.DateOnly)))
	if err != nil {
		return nil, fmt.Errorf("nasdaq economic %s: %w", day.Format(time.DateOnly), err)
	}
	evs, err := ParseEconomic(body, day, countries)
	if err != nil {
		return nil, fmt.Errorf("nasdaq economic %s: %w", day.Format(time.DateOnly), err)
	}
	return evs, nil
}

// ParseEconomic decodes a response of the economic calendar whose events
// fall on day. A day without events ("No record found") is empty, not an
// error.
func ParseEconomic(body []byte, day time.Time, countries []string) ([]model.ConsensusEvent, error) {
	var raw struct {
		Data *struct {
			Rows []struct {
				GMT       string `json:"gmt"`
				Country   string `json:"country"`
				EventName string `json:"eventName"`
				Actual    string `json:"actual"`
				Consensus string `json:"consensus"`
				Previous  string `json:"previous"`
			} `json:"rows"`
		} `json:"data"`
		Status struct {
			RCode int `json:"rCode"`
			BCode []struct {
				Code int `json:"code"`
			} `json:"bCodeMessage"`
		} `json:"status"`
	}
	if err := json.Unmarshal(body, &raw); err != nil {
		return nil, fmt.Errorf("decode: %w", err)
	}
	if raw.Data == nil {
		if slices.ContainsFunc(raw.Status.BCode, func(b struct {
			Code int `json:"code"`
		}) bool {
			return b.Code == 1002
		}) {
			return nil, nil
		}
		return nil, fmt.Errorf("no data in response (rCode %d)", raw.Status.RCode)
	}
	y, m, d := day.Date()
	var out []model.ConsensusEvent
	for _, r := range raw.Data.Rows {
		if len(countries) > 0 && !slices.Contains(countries, r.Country) {
			continue
		}
		at := time.Date(y, m, d, 0, 0, 0, 0, economicZone)
		if t, err := time.Parse("15:04", strings.TrimSpace(r.GMT)); err == nil {
			at = at.Add(time.Duration(t.Hour())*time.Hour + time.Duration(t.Minute())*time.Minute)
		} // "24H", "All Day": the day only
		out = append(out, model.ConsensusEvent{Source: EconomicSource, Area: r.Country, Title: strings.TrimSpace(r.EventName),
			ScheduledAt: at.UTC(), Forecast: cell(r.Consensus), Previous: cell(r.Previous), Actual: cell(r.Actual)})
	}
	return out, nil
}

// cell is a value of the calendar without its HTML blanks.
func cell(s string) string { return strings.TrimSpace(strings.ReplaceAll(s, "&nbsp;", "")) }
