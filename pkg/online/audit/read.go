package audit

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"
)

// MaxReadLimit is the most records one Read returns.
const MaxReadLimit = 1000

// ErrCursor reports a Query.Cursor that is not one Read returned.
var ErrCursor = errors.New("audit: malformed cursor")

// maxLineBytes is the longest line Read accepts; a longer one is skipped as corrupt rather than read whole into memory.
const maxLineBytes = 1 << 20

// Query selects records for Read.
type Query struct {
	// From is the earliest time a record may have, inclusive; zero means no lower bound.
	From time.Time
	// To is the time records must be before, exclusive; zero means no upper bound.
	To time.Time
	// Actor, when set, keeps only the records of that actor.
	Actor string
	// Action, when set, keeps only the records of that action, or with a trailing "*" ("accounts.*") of every action that starts with what precedes it.
	Action string
	// Limit is the most records to return, from 1 to MaxReadLimit; 0 means MaxReadLimit.
	Limit int
	// Cursor continues a previous Read where it stopped: the Next it returned.
	Cursor string
}

// Page is what Read returns: the matching records in the order they were written, and where to continue.
type Page struct {
	// Records are the matching records, oldest file first and in each file in the order they were appended.
	Records []Record
	// Next is the Query.Cursor that reads on after the last record, or empty when the files hold no more matching records. A cursor stays valid as the log grows, since the files are only appended to.
	Next string
	// Corrupt is how many lines Read skipped because they are not records of this schema, such as a line torn by a crash or a full disk.
	Corrupt int
}

// Read reads the records of the log in dir that match q, at most q.Limit of them, from the daily files Writer writes. It reads what has reached the files: a record still queued in a Writer is not there yet. A line that is not a record of this schema is skipped and counted in Page.Corrupt, and a last line with no newline, a record still being appended, is left for a later Read.
func Read(dir string, q Query) (Page, error) {
	limit := q.Limit
	if limit == 0 {
		limit = MaxReadLimit
	}
	if limit < 0 || limit > MaxReadLimit {
		return Page{}, fmt.Errorf("audit: limit %d must be from 1 to %d", q.Limit, MaxReadLimit)
	}
	startDay, startLine, err := parseCursor(q.Cursor)
	if err != nil {
		return Page{}, err
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return Page{}, nil
		}
		return Page{}, fmt.Errorf("audit: %w", err)
	}
	var days []string
	for _, e := range entries {
		d, ok := strings.CutSuffix(e.Name(), ".jsonl")
		if !ok || e.IsDir() {
			continue
		}
		if _, err := time.Parse(dayLayout, d); err != nil {
			continue
		}
		days = append(days, d)
	}
	slices.Sort(days)
	var fromDay, toDay string
	if !q.From.IsZero() {
		fromDay = q.From.UTC().Format(dayLayout)
	}
	if !q.To.IsZero() {
		toDay = q.To.UTC().Format(dayLayout)
	}
	var page Page
	for _, day := range days {
		if day < startDay || fromDay != "" && day < fromDay || toDay != "" && day > toDay {
			continue
		}
		skip := 0
		if day == startDay {
			skip = startLine
		}
		next, err := readDay(filepath.Join(dir, day+".jsonl"), day, skip, q, limit, &page)
		if err != nil {
			return Page{}, err
		}
		if next != "" {
			page.Next = next
			return page, nil
		}
	}
	return page, nil
}

// readDay appends the matching records of one day's file to page, from line skip (0-based) on, and returns the cursor of the first matching line that did not fit within limit, or "". A last line with no newline is a record still being appended and is left for a later read; a line that is not a record of this schema, or longer than maxLineBytes, is counted in page.Corrupt and skipped.
func readDay(path, day string, skip int, q Query, limit int, page *Page) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", fmt.Errorf("audit: %w", err)
	}
	defer func() { _ = f.Close() }()
	br := bufio.NewReaderSize(f, maxLineBytes)
	for n := 0; ; n++ {
		raw, err := br.ReadSlice('\n')
		if errors.Is(err, bufio.ErrBufferFull) {
			// Too long to be a record: skip the rest of the line.
			for errors.Is(err, bufio.ErrBufferFull) {
				_, err = br.ReadSlice('\n')
			}
			if err != nil && !errors.Is(err, io.EOF) {
				return "", fmt.Errorf("audit: %s:%d: %w", filepath.Base(path), n+1, err)
			}
			if err == nil && n >= skip {
				page.Corrupt++
			}
			if err != nil {
				return "", nil
			}
			continue
		}
		if errors.Is(err, io.EOF) {
			return "", nil // nothing more, or a line still being appended
		}
		if err != nil {
			return "", fmt.Errorf("audit: %s:%d: %w", filepath.Base(path), n+1, err)
		}
		if n < skip || len(bytes.TrimSpace(raw)) == 0 {
			continue
		}
		r, err := decodeLine(raw)
		if err != nil {
			page.Corrupt++
			continue
		}
		if !q.matches(r) {
			continue
		}
		if len(page.Records) == limit {
			return day + ":" + strconv.Itoa(n), nil
		}
		page.Records = append(page.Records, r)
	}
}

func (q Query) matches(r Record) bool {
	if !q.From.IsZero() && r.Time.Before(q.From) {
		return false
	}
	if !q.To.IsZero() && !r.Time.Before(q.To) {
		return false
	}
	if q.Actor != "" && r.Actor != q.Actor {
		return false
	}
	if q.Action != "" {
		if prefix, ok := strings.CutSuffix(q.Action, "*"); ok {
			return strings.HasPrefix(r.Action, prefix)
		}
		return r.Action == q.Action
	}
	return true
}

// decodeLine decodes one line as Writer writes it, refusing unknown keys and another schema version.
func decodeLine(raw []byte) (Record, error) {
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	var l line
	if err := dec.Decode(&l); err != nil {
		return Record{}, err
	}
	if l.V != SchemaVersion {
		return Record{}, fmt.Errorf("schema version %d, want %d", l.V, SchemaVersion)
	}
	t, err := time.Parse(time.RFC3339Nano, l.Time)
	if err != nil {
		return Record{}, fmt.Errorf("time: %w", err)
	}
	return Record{V: l.V, Time: t.UTC(), Actor: l.Actor, Action: l.Action, Subject: l.Subject, Data: l.Data}, nil
}

// parseCursor splits a cursor "<yyyy-mm-dd>:<line>" into its day and 0-based line.
func parseCursor(c string) (string, int, error) {
	if c == "" {
		return "", 0, nil
	}
	day, n, ok := strings.Cut(c, ":")
	line, err := strconv.Atoi(n)
	if !ok || err != nil || line < 0 || strconv.Itoa(line) != n {
		return "", 0, fmt.Errorf("%w %q", ErrCursor, c)
	}
	if _, err := time.Parse(dayLayout, day); err != nil {
		return "", 0, fmt.Errorf("%w %q", ErrCursor, c)
	}
	return day, line, nil
}
