package fedtexts

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"strings"
	"time"

	"github.com/mmcdole/gofeed"
)

// fixtureItems is how many of the newest items of each feed are recorded.
const fixtureItems = 2

// Fixtures records federalreserve.gov pages into testdata/fed, each under
// the base name of its URL (speeches.xml, waller20261008a.htm,
// FOMCpresconf20261028.pdf), for tests without network: the feeds and
// their newest items, the FOMC calendar with the Implementation Note and
// the press conference transcript of the last meeting held, the Beige
// Book schedule with its latest summary.
type Fixtures struct {
	Client       *Client
	BaseURL      string   // links are taken by path onto BaseURL, as Feed does
	Feeds        []string // feed URLs
	FOMCCalendar string
	BeigeBook    string
	Location     *time.Location   // America/New_York
	Now          func() time.Time // defaults to time.Now
	Log          *slog.Logger
}

// Record writes the fixtures into dir and returns the files written. A
// meeting document not published yet (404) is skipped.
func (f *Fixtures) Record(ctx context.Context, dir string) ([]string, error) {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, fmt.Errorf("fed record mkdir %s: %w", dir, err)
	}
	var written []string
	save := func(link string) ([]byte, error) {
		u, err := f.local(link)
		if err != nil {
			return nil, err
		}
		b, err := f.Client.Get(ctx, u)
		if err != nil {
			return nil, fmt.Errorf("fed record %s: %w", u, err)
		}
		name := path.Base(strings.TrimSuffix(u, "/"))
		dst := filepath.Join(dir, name)
		if err := os.WriteFile(dst, b, 0o644); err != nil {
			return nil, fmt.Errorf("fed record %s: %w", name, err)
		}
		written = append(written, name)
		return b, nil
	}

	for _, feedURL := range f.Feeds {
		b, err := save(feedURL)
		if err != nil {
			return written, err
		}
		feed, err := gofeed.NewParser().Parse(bytes.NewReader(b))
		if err != nil {
			return written, fmt.Errorf("fed record %s parse: %w", feedURL, err)
		}
		n := 0
		for _, it := range feed.Items {
			if n == fixtureItems {
				break
			}
			if itemID(it) == "" {
				continue
			}
			link := it.Link
			if link == "" {
				link = it.GUID
			}
			if _, err := save(link); err != nil {
				return written, err
			}
			n++
		}
	}

	page, err := save(f.FOMCCalendar)
	if err != nil {
		return written, err
	}
	meetings, err := ParseFOMCCalendar(page)
	if err != nil {
		return written, err
	}
	if day, ok := lastMeeting(meetings, f.now().In(f.Location)); ok {
		stamp := day.Format("20060102")
		for _, p := range []string{"/newsevents/pressreleases/monetary" + stamp + "a1.htm", "/mediacenter/files/FOMCpresconf" + stamp + ".pdf"} {
			if _, err := save(p); err != nil {
				if !errors.Is(err, ErrNotFound) {
					return written, err
				}
				f.log().Info("meeting document not published yet, skipped", "path", p)
			}
		}
	}

	page, err = save(f.BeigeBook)
	if err != nil {
		return written, err
	}
	href, _, err := latestBeigeBook(page)
	if err != nil {
		return written, err
	}
	u, err := resolve(f.BeigeBook, href)
	if err != nil {
		return written, err
	}
	if _, err := save(u); err != nil {
		return written, err
	}
	return written, nil
}

// lastMeeting is the decision day (the last day) of the newest meeting
// that ended on or before today.
func lastMeeting(ms []Meeting, now time.Time) (time.Time, bool) {
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.UTC)
	var last time.Time
	for _, m := range ms {
		if !m.End.After(today) && m.End.After(last) {
			last = m.End
		}
	}
	return last, !last.IsZero()
}

// local maps a link onto BaseURL by its path, as Feed.local.
func (f *Fixtures) local(link string) (string, error) {
	u, err := url.Parse(strings.TrimSpace(link))
	if err != nil {
		return "", fmt.Errorf("link %q: %w", link, err)
	}
	return resolve(f.BaseURL, u.EscapedPath())
}

func (f *Fixtures) now() time.Time {
	if f.Now != nil {
		return f.Now()
	}
	return time.Now()
}

func (f *Fixtures) log() *slog.Logger {
	if f.Log != nil {
		return f.Log
	}
	return slog.New(slog.DiscardHandler)
}
