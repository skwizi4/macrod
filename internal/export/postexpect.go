package export

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"time"

	"macro-collector/internal/store"
)

// PostRef is the post an expectation of section 1 comes from (batch B17,
// D11): not checked, kept out of metrics and observations.
type PostRef struct {
	Channel     string    `json:"channel"`
	URL         string    `json:"url"`
	PublishedAt time.Time `json:"published_at"`
}

// postExpectNote is the note under section 1 when a forecast is a post's.
const postExpectNote = "«(пост)» — ожидание из Telegram-поста, где у Forex Factory и Nasdaq прогноза нет; не проверено, в метрики не входит (D11)"

// Window of a post about a release: written up to five days before it
// (an expectation) or up to 36 hours after (an "actual (expected)" line).
const (
	postExpectBefore = 5 * 24 * time.Hour
	postExpectAfter  = 36 * time.Hour
)

// postExpectations fills, after the consensus (releaseForecasts), the
// forecast of each transform of section 1 that has none from the
// expectation of a post of the region's news: the line is matched to a
// series by news.surprise_facts, the earliest post in the window wins.
func (w *week) postExpectations(ctx context.Context, rows []ReleaseRow) error {
	facts := w.cfg.News.SurpriseFacts
	if len(facts) == 0 || len(rows) == 0 {
		return nil
	}
	posts, err := w.st.PostsBetween(ctx, w.from.Add(-postExpectBefore), w.to)
	if err != nil {
		return fmt.Errorf("post expectations: %w", err)
	}
	cl := newNewsCleaner(w.cfg.News, w.newsConfig(), w.cfg.Classify.Rules, posts)
	cache := make(map[int]factValue)
	for _, p := range posts {
		if !w.inNews(p) || p.DupOf != 0 || !p.Classified || p.IsJunk {
			continue
		}
		body := cl.clean(p)
		for _, s := range append(extractSurprises(body), extractForecasts(body)...) {
			i, ok := matchSurpriseFact(facts, s.label, s.actual == "")
			if !ok {
				continue
			}
			f := facts[i]
			for ri := range rows {
				r := &rows[ri]
				if r.SeriesID != f.Series || p.PublishedAt.Before(r.At.Add(-postExpectBefore)) || p.PublishedAt.After(r.At.Add(postExpectAfter)) {
					continue
				}
				j := slices.IndexFunc(r.Fact, func(fv FactValue) bool { return fv.Code == f.Transform })
				if j < 0 || r.Fact[j].Forecast != "" {
					continue
				}
				fv, ok := cache[i]
				if !ok {
					if fv, err = w.surpriseFact(ctx, f); err != nil {
						return err
					}
					cache[i] = fv
				}
				if !fv.ok {
					continue
				}
				act, ok := factString(fv.v, f.Unit, s.actual, s.expected)
				if !ok {
					continue
				}
				cell := &r.Fact[j]
				cell.Forecast = s.expected + " (пост)"
				cell.Surprise = surpriseDiff(act, s.expected)
				cell.ForecastPost = &PostRef{Channel: postChannel(p), URL: p.URL, PublishedAt: p.PublishedAt.In(w.loc)}
			}
		}
	}
	return nil
}

// postChannel names a post's channel: "@handle" for Telegram, else the
// source's name.
func postChannel(p store.WeekPost) string {
	kind, name, ok := strings.Cut(p.Source, ":")
	if !ok {
		return p.Source
	}
	if kind == "telegram" {
		return "@" + name
	}
	return name
}

// postExpectSources is the note under section 1 listing the posts the
// "(пост)" forecasts come from, empty without them.
func postExpectSources(rows []ReleaseRow) string {
	var parts []string
	for _, r := range rows {
		for _, f := range r.Fact {
			if f.ForecastPost == nil {
				continue
			}
			name := r.SeriesID
			if n := factNames[f.Code]; n != "" && len(r.Fact) > 1 {
				name += " " + n
			}
			p := f.ForecastPost
			parts = append(parts, fmt.Sprintf("%s — %s %s, %s", name, p.Channel, p.PublishedAt.Format("02.01"), p.URL))
		}
	}
	if len(parts) == 0 {
		return ""
	}
	return postExpectNote + ": " + strings.Join(parts, "; ") + "."
}
