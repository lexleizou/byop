package main

// P33 extended: real Claude Studio workspace usage.
//
// The Studio home must show what this workspace has actually done in the last
// seven days — active days, conversation rounds and the input / output / cache
// tokens and USD cost Pi recorded on its assistant messages — from the visible
// Pi session JSONL records, not from the empty-session HUD (which has no data
// on a fresh session).
//
// Rules kept honest:
//   - The scan is scheduled only while the Studio home is actually showing, and
//     separately from publishing the session list, so a refresh in any other
//     preset (or with the Studio card hidden) never opens a session file. The
//     scan itself runs on its own background goroutine, never in a render
//     frame, so drawing does no I/O.
//   - The result is cached as an immutable snapshot keyed by workspace, local
//     calendar day and a cheap stat signature of the session files. An unchanged
//     workspace/day/files reuses the snapshot without re-reading any file.
//   - The produced claudeWorkspaceUsage value is immutable: the renderer only
//     reads the fixed seven-day array and totals.
//   - It is scoped to the workspace because the session summaries handed in are
//     already the workspace-scoped list (piSessionsForWorkspace).
//   - Cost is taken from Pi's recorded per-message usage.cost.total, read as a
//     nullable value so an explicit $0 is known while a message with no cost is
//     unknown. A window that mixes known and unknown amounts reports unknown
//     rather than silently understating the total.

import (
	"bufio"
	"encoding/json"
	"os"
	"strconv"
	"strings"
	"time"
)

// claudeUsageWindowDays is the fixed length of the Studio activity window.
const claudeUsageWindowDays = 7

// claudeUsageDay is one calendar day in the Studio usage window. Rounds counts
// real user prompts; the token fields sum Pi's recorded assistant-message usage
// for that day. Cost sums only the messages that carried a recorded cost;
// costSeen is true when at least one did (including an explicit zero) and
// costMissing is true when at least one assistant usage carried no cost, so the
// UI can avoid presenting an understated total as a real one.
type claudeUsageDay struct {
	Date        time.Time
	Rounds      int
	Input       int64
	Output      int64
	CacheRead   int64
	CacheWrite  int64
	Cost        float64
	costSeen    bool
	costMissing bool
}

// claudeWorkspaceUsage is the immutable seven-day snapshot the Studio home
// renders. Index 0 is the oldest day, index 6 is today. CostKnown reports
// whether Cost is a trustworthy window total: it is false when any in-window
// assistant usage lacked a recorded cost, so the UI shows "unknown" instead of
// a subtotal that would silently understate the real spend.
type claudeWorkspaceUsage struct {
	Days        [claudeUsageWindowDays]claudeUsageDay
	ActiveDays  int
	Rounds      int
	Input       int64
	Output      int64
	CacheRead   int64
	CacheWrite  int64
	Cost        float64
	CostKnown   bool
	HasActivity bool
}

// claudeDayKey normalises a timestamp to its local calendar-date key so records
// from the same wall-clock day bucket together.
func claudeDayKey(t time.Time) [3]int {
	y, m, d := t.Local().Date()
	return [3]int{y, int(m), d}
}

// claudeUsageMessageEnvelope parses one JSONL line of a Pi session, keeping the
// fields needed to attribute a message to a day and to sum its usage.
type claudeUsageMessageEnvelope struct {
	Type      string         `json:"type"`
	Timestamp string         `json:"timestamp"`
	Message   claudeUsageMsg `json:"message"`
}

type claudeUsageMsg struct {
	Role string `json:"role"`
	// Usage is a pointer so an assistant message that recorded no usage at all
	// can be told apart from one whose usage simply omitted a cost.
	Usage *claudeUsageRecord `json:"usage"`
}

type claudeUsageRecord struct {
	Input      int64 `json:"input"`
	Output     int64 `json:"output"`
	CacheRead  int64 `json:"cacheRead"`
	CacheWrite int64 `json:"cacheWrite"`
	Cost       struct {
		// Total is a pointer so an explicit cost.total of 0 (a known, free
		// call) is distinguishable from a message that recorded no cost.
		Total *float64 `json:"total"`
	} `json:"cost"`
}

// scanClaudeSessionUsage reads one session file and folds its user/assistant
// message records into the day buckets that fall inside the supplied window. It
// performs the file I/O; it is only ever called from the usage scan goroutine.
func scanClaudeSessionUsage(path string, buckets map[[3]int]*claudeUsageDay) {
	file, err := os.Open(path)
	if err != nil {
		return
	}
	defer file.Close()

	reader := bufio.NewReaderSize(file, 64*1024)
	for {
		line, tooLong, err := readBoundedJSONLine(reader, piSessionScanLineLimit)
		if len(line) > 0 && !tooLong {
			var entry claudeUsageMessageEnvelope
			if json.Unmarshal(line, &entry) == nil && entry.Type == "message" {
				switch entry.Message.Role {
				case "user", "assistant":
					ts, parseErr := time.Parse(time.RFC3339Nano, entry.Timestamp)
					if parseErr == nil {
						if bucket, ok := buckets[claudeDayKey(ts)]; ok {
							bucket.add(entry.Message.Role, entry.Message.Usage)
						}
					}
				}
			}
		}
		if err != nil {
			break
		}
	}
}

// add folds a single message's contribution into the day. A user message is a
// round; an assistant message carries the token and cost usage Pi recorded. An
// assistant message with no usage block adds nothing and does not affect the
// day's cost knowledge; one whose usage omitted a cost marks the day's cost
// unknown so the window total is not understated.
func (d *claudeUsageDay) add(role string, usage *claudeUsageRecord) {
	if role == "user" {
		d.Rounds++
		return
	}
	if usage == nil {
		return
	}
	d.Input += usage.Input
	d.Output += usage.Output
	d.CacheRead += usage.CacheRead
	d.CacheWrite += usage.CacheWrite
	if usage.Cost.Total != nil {
		// A recorded cost, including an explicit zero, is a known price.
		d.Cost += *usage.Cost.Total
		d.costSeen = true
	} else {
		// Pi did not price this call; the day's cost is unknown, not zero.
		d.costMissing = true
	}
}

// buildClaudeWorkspaceUsage produces the immutable seven-day snapshot for the
// given workspace session summaries. sessions is already scoped to the current
// workspace, so the result describes that workspace. now is passed in so the
// window is deterministic under test.
func buildClaudeWorkspaceUsage(sessions []piSessionSummary, now time.Time) *claudeWorkspaceUsage {
	today := now.Local()
	y, m, d := today.Date()
	start := time.Date(y, m, d, 0, 0, 0, 0, today.Location()).AddDate(0, 0, -(claudeUsageWindowDays - 1))

	usage := &claudeWorkspaceUsage{}
	buckets := make(map[[3]int]*claudeUsageDay, claudeUsageWindowDays)
	for i := 0; i < claudeUsageWindowDays; i++ {
		day := start.AddDate(0, 0, i)
		usage.Days[i].Date = day
		buckets[claudeDayKey(day)] = &usage.Days[i]
	}

	// Only files that could still hold in-window activity are opened: a session
	// last written before the window cannot have a message inside it.
	windowStartKey := claudeDayKey(start)
	for _, sess := range sessions {
		if sess.Path == "" {
			continue
		}
		anchor := sess.Updated
		if anchor.IsZero() {
			anchor = sess.Created
		}
		if anchor.IsZero() {
			continue
		}
		if claudeDayBefore(claudeDayKey(anchor), windowStartKey) {
			continue
		}
		scanClaudeSessionUsage(sess.Path, buckets)
	}

	costSeen := false
	costMissing := false
	for i := 0; i < claudeUsageWindowDays; i++ {
		day := &usage.Days[i]
		if day.Rounds > 0 || day.Input > 0 || day.Output > 0 {
			usage.ActiveDays++
			usage.HasActivity = true
		}
		usage.Rounds += day.Rounds
		usage.Input += day.Input
		usage.Output += day.Output
		usage.CacheRead += day.CacheRead
		usage.CacheWrite += day.CacheWrite
		usage.Cost += day.Cost
		if day.costSeen {
			costSeen = true
		}
		if day.costMissing {
			costMissing = true
		}
	}
	// The total is trustworthy only when something was priced and none of the
	// pricing was missing; a mix (some priced, some not) would understate, so it
	// is reported unknown rather than as the partial sum.
	usage.CostKnown = costSeen && !costMissing
	return usage
}

// claudeDayBefore reports whether day a precedes day b on the calendar.
func claudeDayBefore(a, b [3]int) bool {
	if a[0] != b[0] {
		return a[0] < b[0]
	}
	if a[1] != b[1] {
		return a[1] < b[1]
	}
	return a[2] < b[2]
}

// claudeWorkspaceUsageKey is the cache key for the immutable snapshot: it binds
// the workspace path, the local calendar day (so the rolling window refreshes at
// midnight) and a cheap signature of the session files (their paths, sizes and
// modification times, read with os.Stat, never by opening them). Two identical
// keys mean no file was added, removed, grown or touched, so the cached snapshot
// can be reused without reading a single JSONL file. The signature is what makes
// new messages appended to an existing session invalidate the cache even though
// the session list itself (paths) is unchanged.
func claudeWorkspaceUsageKey(cwd string, sessions []piSessionSummary) string {
	var b strings.Builder
	b.WriteString(cwd)
	b.WriteByte(0)
	b.WriteString(time.Now().Local().Format("2006-01-02"))
	b.WriteByte(0)
	for _, sess := range sessions {
		if sess.Path == "" {
			continue
		}
		b.WriteString(sess.Path)
		b.WriteByte('|')
		if info, err := os.Stat(sess.Path); err != nil {
			b.WriteString("missing")
		} else {
			b.WriteString(strconv.FormatInt(info.Size(), 10))
			b.WriteByte('@')
			b.WriteString(strconv.FormatInt(info.ModTime().UnixNano(), 10))
		}
		b.WriteByte(';')
	}
	return b.String()
}

// requestClaudeWorkspaceUsage schedules the seven-day workspace-usage scan only
// while the Studio home is actually showing, and only when the inputs have
// changed since the cached snapshot. Otherwise it is a cheap no-op: a session
// refresh in the Classic preset (or any preset that is not Studio, and Studio
// with the card hidden) never opens a session file, and a Studio refresh with an
// unchanged workspace/day/files reuses the cache rather than re-scanning.
//
// The scan runs on its own goroutine, separate from publishing the session list,
// and its result is applied through a UI callback scoped to this request: a
// newer request, a workspace change, a day roll, or the files or list changing
// mid-scan all discard the stale result.
func (s *appState) requestClaudeWorkspaceUsage() {
	if s.window == nil || s.closed.Load() {
		return // nowhere to post the result back to
	}
	if s.claudeHomeStyleResolved() != "studio" || piEphemeralSessions() {
		return
	}
	if s.claudeUsageLoading {
		return // a scan is already running; its callback re-checks current inputs
	}
	cwd, err := s.sessionWorkspaceCwd()
	if err != nil {
		return
	}
	key := claudeWorkspaceUsageKey(cwd, s.piSessions)
	if key == s.claudeUsageKey {
		return // cache hit: reuse s.claudeWorkspaceUsage, no file I/O
	}
	sessions := append([]piSessionSummary(nil), s.piSessions...)
	s.claudeUsageLoading = true
	s.claudeUsageReq++
	req := s.claudeUsageReq
	go func() {
		usage := buildClaudeWorkspaceUsage(sessions, time.Now())
		s.postUI(func() {
			s.claudeUsageLoading = false
			if req != s.claudeUsageReq || piEphemeralSessions() {
				return // a reset (reconnect / ephemeral) dropped this request
			}
			cwdNow, keyErr := s.sessionWorkspaceCwd()
			if keyErr != nil || claudeWorkspaceUsageKey(cwdNow, s.piSessions) != key {
				// The workspace, the day, or a session file changed while the
				// scan ran; retry against the current state.
				s.requestClaudeWorkspaceUsage()
				return
			}
			s.claudeWorkspaceUsage = usage
			s.claudeUsageKey = key
			s.invalidateUI()
		})
	}()
}

// resetClaudeWorkspaceUsage drops the cached snapshot and any in-flight scan so
// the next Studio load rebuilds it. It bumps the request generation so a scan
// already running for the old workspace is discarded when it posts back.
func (s *appState) resetClaudeWorkspaceUsage() {
	s.claudeWorkspaceUsage = nil
	s.claudeUsageKey = ""
	s.claudeUsageLoading = false
	s.claudeUsageReq++
}
