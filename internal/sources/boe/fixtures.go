package boe

import (
	"archive/zip"
	"bytes"
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"macro-collector/internal/xlsx"
)

// FixtureMaturities are the columns kept in the recorded fixtures: the
// Bank's data is for personal use, so testdata holds a trimmed copy (the
// layout of the sheet, a few maturities, a few weeks), not the files.
var FixtureMaturities = []string{"1", "2", "5", "10", "30"}

// fixtureArchiveDays: the dated rows kept from the end of the history file.
const fixtureArchiveDays = 25

// FixtureFiles are the recorded archives in testdata/boe.
var FixtureFiles = []string{LatestFile, ArchiveFile}

// RecordFixtures fetches both archives and writes trimmed copies into dir:
// a zip with the nominal workbook of the same member name, its spot curve
// sheet cut to FixtureMaturities (and, in the history file, its last
// fixtureArchiveDays days).
func (c *Client) RecordFixtures(ctx context.Context, dir string) error {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return fmt.Errorf("boe record mkdir %s: %w", dir, err)
	}
	for _, file := range FixtureFiles {
		body, err := c.http.Get(ctx, c.URL(file))
		if err != nil {
			return fmt.Errorf("boe record %s: %w", file, err)
		}
		trimmed, err := Trim(body, file == ArchiveFile)
		if err != nil {
			return fmt.Errorf("boe record %s: %w", file, err)
		}
		path := filepath.Join(dir, file)
		if err := os.WriteFile(path, trimmed, 0o644); err != nil {
			return fmt.Errorf("boe record %s: %w", file, err)
		}
		c.log.Info("fixture recorded", "file", path, "bytes", len(trimmed))
	}
	return nil
}

// Trim cuts an archive to its nominal workbook's spot curve sheet with the
// fixture maturities; with history, to its last days.
func Trim(body []byte, history bool) ([]byte, error) {
	zr, err := zip.NewReader(bytes.NewReader(body), int64(len(body)))
	if err != nil {
		return nil, fmt.Errorf("zip: %w", err)
	}
	for _, f := range zr.File {
		match := f.Name == latestMember
		if history {
			match = strings.HasPrefix(f.Name, archivePrefix) && strings.HasSuffix(f.Name, archiveSuffix)
		}
		if !match {
			continue
		}
		rc, err := f.Open()
		if err != nil {
			return nil, err
		}
		data, err := io.ReadAll(io.LimitReader(rc, maxMemberBytes))
		_ = rc.Close()
		if err != nil {
			return nil, err
		}
		wb, err := xlsx.Open(data)
		if err != nil {
			return nil, err
		}
		rows, err := wb.Rows(Sheet)
		if err != nil {
			return nil, err
		}
		cut, err := trimRows(rows, history)
		if err != nil {
			return nil, err
		}
		var buf bytes.Buffer
		zw := zip.NewWriter(&buf)
		w, err := zw.Create(f.Name)
		if err != nil {
			return nil, err
		}
		if _, err := w.Write(xlsx.Build(Sheet, cut)); err != nil {
			return nil, err
		}
		if err := zw.Close(); err != nil {
			return nil, err
		}
		return buf.Bytes(), nil
	}
	return nil, fmt.Errorf("no nominal daily workbook in the archive")
}

// trimRows keeps the title rows, the "years:" row and the dated rows, in
// column A and the fixture maturities.
func trimRows(rows [][]string, history bool) ([][]string, error) {
	head := -1
	keep := []int{0}
	for i, r := range rows {
		if len(r) > 0 && strings.EqualFold(strings.TrimSpace(r[0]), "years:") {
			head = i
			for j, cell := range r {
				if y, err := strconv.ParseFloat(strings.TrimSpace(cell), 64); err == nil && slices.Contains(FixtureMaturities, strconv.FormatFloat(y, 'f', -1, 64)) {
					keep = append(keep, j)
				}
			}
			break
		}
	}
	if head < 0 || len(keep) != len(FixtureMaturities)+1 {
		return nil, fmt.Errorf("sheet layout: years row %d, %d of %d maturities", head+1, len(keep)-1, len(FixtureMaturities))
	}
	pick := func(r []string) []string {
		out := make([]string, len(keep))
		for k, j := range keep {
			if j < len(r) {
				out[k] = r[j]
			}
		}
		return out
	}
	var dated [][]string
	for _, r := range rows[head+1:] {
		if len(r) > 0 {
			if v, err := strconv.ParseFloat(strings.TrimSpace(r[0]), 64); err == nil && v > 20000 {
				dated = append(dated, pick(r))
			}
		}
	}
	if history && len(dated) > fixtureArchiveDays {
		dated = dated[len(dated)-fixtureArchiveDays:]
	}
	out := make([][]string, 0, head+1+len(dated))
	for _, r := range rows[:head] {
		if len(r) > 0 { // titles: the first cell only (no data)
			r = r[:1]
		}
		out = append(out, r)
	}
	out = append(out, pick(rows[head]))
	return append(out, dated...), nil
}
