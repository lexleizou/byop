// P33 · Seat A (increment 2): the Claude Style preset's sidebar session
// search. The field takes the brand's place above the session list: typing
// filters the workspace sessions by title at once, and one async scan per
// workspace+query covers every listed session's visible user/assistant text,
// so a session whose prose matches can be opened by a click (sessionNavRow
// already switches on click). The scan reuses the existing Pi session store
// (the summaries in s.piSessions and the JSONL files they point to), reads at
// most claudeSearchWorkerCap files in flight, and only lands its results when
// the generation it started with is still current — a query change or a
// session list refresh bumps the generation and orphans the old scan.
// Other presets never render the field.
package main

import (
	"bufio"
	"bytes"
	"encoding/json"
	"io"
	"os"
	"strings"
	"sync"

	"github.com/egoist/mygo/ui"
	lu "github.com/oneo-me/onevra/source/icons/lucide"
)

// claudeSessionSearchBodyLimit caps one session file's body scan: the
// summaries themselves already skip files above piSessionLargeFileLimit, and
// a search should not stall the UI on the one huge transcript either. The
// tail is scanned, because the conversation's recent prose is where the
// reader's own words live.
const claudeSessionSearchBodyLimit = 1024 * 1024

// claudeSearchWorkerCap bounds the concurrent file reads of one scan.
const claudeSearchWorkerCap = 4

// claudeSearchSlots is the shared semaphore: at most claudeSearchWorkerCap
// body reads run at once across all scans.
var claudeSearchSlots = make(chan struct{}, claudeSearchWorkerCap)

// claudeSessionsChanged answers whether the stored session list differs from
// the fresh scan: a different path set (or order) needs a new search pass.
func claudeSessionsChanged(old, fresh []piSessionSummary) bool {
	if len(old) != len(fresh) {
		return true
	}
	for index, summary := range fresh {
		if old[index].Path != summary.Path {
			return true
		}
	}
	return false
}

// claudeSessionSearchInvalidate drops every cached scan: the session list
// changed, so the old hits no longer answer for the sessions they were
// matched on. Any in-flight scan lands on a dead generation and is ignored.
func (s *appState) claudeSessionSearchInvalidate() {
	s.sessionSearchGeneration++
	s.sessionSearchHits = nil
	s.sessionSearchScanning = nil
	s.sessionSearchApplied = ""
}

// claudeSessionSearchSync reconciles the search state with the live query
// and session list: a new or changed query bumps the generation and starts
// one scan over every listed session. It runs on the UI thread each frame.
func (s *appState) claudeSessionSearchSync(sessions []piSessionSummary) {
	query := strings.ToLower(strings.TrimSpace(s.sessionSearchQuery))
	if query == "" || query == s.sessionSearchApplied {
		return
	}
	generation := s.claudeSessionSearchPrepare(query, sessions)
	go func() {
		hits := claudeScanSessionBodies(sessions, query)
		s.postUI(func() {
			s.claudeApplySearchHits(generation, query, hits)
		})
	}()
}

// claudeSessionSearchPrepare records one scan's starting point: the query's
// own generation, an empty hit map (never a nil write) and the scanning
// flag. The goroutine seam stays out so tests can drive the state directly.
func (s *appState) claudeSessionSearchPrepare(query string, sessions []piSessionSummary) uint64 {
	s.sessionSearchGeneration++
	s.sessionSearchApplied = query
	if s.sessionSearchHits == nil {
		s.sessionSearchHits = make(map[string]map[string]bool)
	}
	s.sessionSearchHits[query] = make(map[string]bool, len(sessions))
	if s.sessionSearchScanning == nil {
		s.sessionSearchScanning = make(map[string]bool)
	}
	s.sessionSearchScanning[query] = true
	return s.sessionSearchGeneration
}

// claudeApplySearchHits lands one finished scan: only when the generation it
// started with is still current, and never into a nil map.
func (s *appState) claudeApplySearchHits(generation uint64, query string, hits map[string]bool) {
	if s.sessionSearchGeneration != generation {
		return
	}
	if s.sessionSearchHits == nil {
		s.sessionSearchHits = make(map[string]map[string]bool)
	}
	s.sessionSearchHits[query] = hits
	if s.sessionSearchScanning != nil {
		delete(s.sessionSearchScanning, query)
	}
	s.invalidateUI()
}

// claudeScanSessionBodies scans every listed session's visible text for the
// query, at most claudeSearchWorkerCap reads in flight. Sessions whose title
// already matches count as hits without touching the disk. The function is
// synchronous so tests can drive it directly; the search goroutine only
// wraps it.
func claudeScanSessionBodies(sessions []piSessionSummary, query string) map[string]bool {
	hits := make(map[string]bool, len(sessions))
	if query == "" {
		return hits
	}
	var mu sync.Mutex
	var wg sync.WaitGroup
	for _, summary := range sessions {
		if claudeSessionTitleMatches(summary, query) {
			mu.Lock()
			hits[summary.Path] = true
			mu.Unlock()
			continue
		}
		wg.Add(1)
		claudeSearchSlots <- struct{}{}
		go func(summary piSessionSummary) {
			defer wg.Done()
			defer func() { <-claudeSearchSlots }()
			matched := claudeSessionVisibleTextContains(summary.Path, query)
			mu.Lock()
			hits[summary.Path] = matched
			mu.Unlock()
		}(summary)
	}
	wg.Wait()
	return hits
}

// claudeSessionTitleMatches answers the title half of the filter: the
// summary's title and stored name both count.
func claudeSessionTitleMatches(summary piSessionSummary, query string) bool {
	haystack := strings.ToLower(summary.Title + " " + summary.Name)
	return strings.Contains(haystack, query)
}

// claudeSessionSearchMatches answers "would this session show for the
// query?" by title first and the body scan second: only proven matches
// appear, so a session the scan has not answered for yet stays hidden until
// the scan lands. The status line reports the scan while it runs.
func (s *appState) claudeSessionSearchMatches(summary piSessionSummary, query string) bool {
	if claudeSessionTitleMatches(summary, query) {
		return true
	}
	hits := s.sessionSearchHits[query]
	if hit, seen := hits[summary.Path]; seen {
		return hit
	}
	// A session the scan has not answered for yet is not a proven match:
	// showing it would list non-matching sessions and shrink the list again
	// once the scan lands. The status line reports the scan instead.
	return false
}

// claudeVisibleLineMatches answers whether one JSONL line carries visible
// user or assistant prose with the query. Tool calls, tool results and
// thinking never count: only the text the reader actually saw.
func claudeVisibleLineMatches(line []byte, needle string) bool {
	if len(line) == 0 || needle == "" {
		return false
	}
	var envelope struct {
		Type    string `json:"type"`
		Message struct {
			Role    string          `json:"role"`
			Content json.RawMessage `json:"content"`
		} `json:"message"`
	}
	if json.Unmarshal(line, &envelope) != nil || envelope.Type != "message" {
		return false
	}
	switch envelope.Message.Role {
	case "user", "assistant":
	default:
		return false
	}
	text := contentText(envelope.Message.Content)
	if strings.TrimSpace(text) == "" {
		return false
	}
	return strings.Contains(strings.ToLower(text), needle)
}

// claudeSessionVisibleTextContains reads one session's JSONL and reports
// whether any user or assistant message's visible text carries the query.
// Files above the limit scan their tail, dropping the partial first line.
func claudeSessionVisibleTextContains(path, query string) bool {
	file, err := os.Open(path)
	if err != nil {
		return false
	}
	defer file.Close()
	var reader io.Reader = file
	if info, err := file.Stat(); err == nil && info.Size() > claudeSessionSearchBodyLimit {
		tail := make([]byte, claudeSessionSearchBodyLimit)
		n, _ := file.ReadAt(tail, info.Size()-claudeSessionSearchBodyLimit)
		tail = tail[:n]
		if index := bytes.IndexByte(tail, '\n'); index >= 0 {
			tail = tail[index+1:]
		} else {
			return false
		}
		reader = bytes.NewReader(tail)
	}
	scanner := bufio.NewReaderSize(reader, 64*1024)
	needle := strings.ToLower(query)
	for {
		line, tooLong, err := readBoundedJSONLine(scanner, piSessionScanLineLimit)
		if !tooLong && claudeVisibleLineMatches(line, needle) {
			return true
		}
		if err != nil {
			return false
		}
	}
}

// claudeSessionSearchField draws the sidebar box: a hairline field the
// height of a session row, a search glyph at the leading end and a clear
// button at the trailing one.
func (s *appState) claudeSessionSearchField(c *ui.Context, p palette) {
	ui.Row(c).FillWidth().Shrink(0).Padding(0, 8, 8, 8).AlignItems(ui.Center).
		Gap(6).Children(func() {
		ui.Icon(c, icon("search")).Size(14, 14).TextColor(p.muted)
		input := ui.TextInputBase(c.Key("claude-session-search"), &s.sessionSearchQuery).
			FillWidth().Shrink(1).MinWidth(0).Height(28).Padding(0, 6).
			Radius(6).Border(0.5, p.border).Background(p.background).
			FontSize(12).TextColor(p.text).
			Label(text("claudeSessionSearchLabel")).
			Placeholder(text("claudeSessionSearchPlaceholder"))
		if input.Focused() {
			input.BorderColor(p.focus)
		}
		if s.sessionSearchQuery != "" {
			clear := ui.ButtonBase(c.Key("claude-session-search-clear")).
				Size(20, 20).Radius(4).Center().Cursor(ui.CursorPointer)
			clear.Children(func() {
				ui.Icon(c, lu.CircleX()).Size(12, 12).TextColor(p.muted)
			})
			if clear.Clicked() {
				s.sessionSearchQuery = ""
				s.claudeSessionSearchInvalidate()
				s.invalidateUI()
			}
		}
	})
}

// claudeSearchScanning answers whether the query's scan is still running.
func (s *appState) claudeSearchScanning(query string) bool {
	return s.sessionSearchScanning != nil && s.sessionSearchScanning[query]
}

func (s *appState) claudeSessionSearchResults() []piSessionSummary {
	query := strings.ToLower(strings.TrimSpace(s.sessionSearchQuery))
	if query == "" {
		return nil
	}
	results := make([]piSessionSummary, 0, len(s.piSessions))
	for _, summary := range s.piSessions {
		if s.claudeSessionSearchMatches(summary, query) {
			results = append(results, summary)
		}
	}
	return results
}

// claudeSessionSearchSection renders the field and, while a query is up, the
// matched rows instead of the grouped list. The grouped sections stay hidden
// so the search result is the whole visible list.
func (s *appState) claudeSessionSearchSection(c *ui.Context, p palette) bool {
	s.claudeSessionSearchField(c, p)
	query := strings.ToLower(strings.TrimSpace(s.sessionSearchQuery))
	if query == "" {
		return false
	}
	// One scan per workspace+query: the reconciliation happens before the
	// results read, so a fresh query starts its own scan this frame.
	s.claudeSessionSearchSync(s.piSessions)
	results := s.claudeSessionSearchResults()
	ui.Row(c).FillWidth().Shrink(0).Padding(0, 8, 4, 8).Children(func() {
		status := textArgs("claudeSessionSearchResults", map[string]any{
			"count": len(results),
		})
		if s.claudeSearchScanning(query) {
			status = text("claudeSessionSearchScanning")
		}
		ui.Text(c, status).FontSize(12).TextColor(p.muted).SingleLine()
	})
	ui.Scroll(c).Grow(1).MinHeight(0).FillWidth().Padding(0, 0, 8, 0).Children(func() {
		if len(results) == 0 {
			ui.Text(c, text("claudeSessionSearchEmpty")).FontSize(12).
				TextColor(p.muted).Padding(4, 8, 0, 8).Wrap()
			return
		}
		for _, summary := range results {
			s.sessionNavRow(c, p, summary)
		}
	})
	return true
}
