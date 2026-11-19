// P33 · Seat A increment 2: the Claude Style preset's palettes and appearance
// options. Six built-in palettes (each with its own light and dark canvas,
// text, link and accent) ship beside user-created palettes, which carry the
// same fields and persist in preferences.json. The resolved selection reaches
// claudeThemePalette and the settings rows through one snapshot, so the
// settings page, the theme and the tests read the same answer.

package main

import (
	"errors"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/egoist/mygo/ui"
)

// claudeSerifFontFamily is the serif body choice: a system serif cascade, no
// embedded brand font, so it renders with whatever Core Text resolves first.
const claudeSerifFontFamily = "Georgia, 'Times New Roman', serif"

// claudeColorScheme is one canvas: the visible colours a palette fixes per
// light and dark. Surface may stay empty — the canvas is used flat then.
type claudeColorScheme struct {
	Canvas  string `json:"canvas,omitempty"`
	Surface string `json:"surface,omitempty"`
	Text    string `json:"text,omitempty"`
	Link    string `json:"link,omitempty"`
}

// claudePaletteDef is one selectable palette: built-in or user-created, both
// with the same shape so custom palettes can later be shared verbatim.
type claudePaletteDef struct {
	ID      string            `json:"id"`
	Name    string            `json:"name"`
	Accent  string            `json:"accent,omitempty"`
	Light   claudeColorScheme `json:"light"`
	Dark    claudeColorScheme `json:"dark"`
	Builtin bool              `json:"builtin,omitempty"`
}

// claudeBuiltinPalettes lists the six built-ins in settings order. The first
// entry ("claude") is the increment-1 classic: it doubles as the fallback when
// a saved palette id no longer resolves.
var claudeBuiltinPalettes = []claudePaletteDef{
	{
		ID:      "claude",
		Name:    "Classic",
		Accent:  "#d97757",
		Light:   claudeColorScheme{Canvas: "#ffffff", Surface: "#fafafa", Text: "#161616", Link: "#184f95"},
		Dark:    claudeColorScheme{Canvas: "#191919", Surface: "#1f1f1f", Text: "#fdfdfd", Link: "#8ab4f8"},
		Builtin: true,
	},
	{
		ID:      "sunset",
		Name:    "Sunset",
		Accent:  "#b4523d",
		Light:   claudeColorScheme{Canvas: "#fbf5f0", Surface: "#f7efe9", Text: "#3a2d28", Link: "#a34e33"},
		Dark:    claudeColorScheme{Canvas: "#201614", Surface: "#2a1e1b", Text: "#f5ece8", Link: "#e8a06b"},
		Builtin: true,
	},
	{
		ID:      "forest",
		Name:    "Forest",
		Accent:  "#4a7c59",
		Light:   claudeColorScheme{Canvas: "#f7faf6", Surface: "#eff4ef", Text: "#1e2a20", Link: "#2f6d45"},
		Dark:    claudeColorScheme{Canvas: "#141a15", Surface: "#1c231d", Text: "#e8efe9", Link: "#8fc7a3"},
		Builtin: true,
	},
	{
		ID:      "ocean",
		Name:    "Ocean",
		Accent:  "#2b6c8f",
		Light:   claudeColorScheme{Canvas: "#f5f9fb", Surface: "#eef3f5", Text: "#14222b", Link: "#1a5a7d"},
		Dark:    claudeColorScheme{Canvas: "#10171b", Surface: "#182025", Text: "#e6eef2", Link: "#7fb3d0"},
		Builtin: true,
	},
	{
		ID:      "parchment",
		Name:    "Parchment",
		Accent:  "#8a6a4a",
		Light:   claudeColorScheme{Canvas: "#f5efe2", Surface: "#efe7d6", Text: "#33291e", Link: "#6d5236"},
		Dark:    claudeColorScheme{Canvas: "#1d1a15", Surface: "#262119", Text: "#ece4d4", Link: "#c9b189"},
		Builtin: true,
	},
	{
		ID:      "graphite",
		Name:    "Graphite",
		Accent:  "#6b7580",
		Light:   claudeColorScheme{Canvas: "#f4f5f6", Surface: "#ebedee", Text: "#1b1d20", Link: "#3d596e"},
		Dark:    claudeColorScheme{Canvas: "#141517", Surface: "#1d1f22", Text: "#e9eaec", Link: "#93a9bb"},
		Builtin: true,
	},
}

// claudeWidthMode picks the reading column: a fixed compact column, a fixed
// wide one, or the adaptive column that follows the window up to its ceiling.
type claudeWidthMode string

const (
	claudeWidthCompact  claudeWidthMode = "compact"
	claudeWidthAdaptive claudeWidthMode = "adaptive"
	claudeWidthWide     claudeWidthMode = "wide"
)

// The fixed column widths: compact keeps a narrow reading column, wide gives
// long tables and code room; adaptive is the increment-1 960 ceiling.
const (
	claudeWidthCompactMax  float32 = 640
	claudeWidthWideMax     float32 = 1120
	claudeWidthAdaptiveMax float32 = 960
)

func normalizeClaudeWidth(value string) claudeWidthMode {
	switch claudeWidthMode(strings.ToLower(strings.TrimSpace(value))) {
	case claudeWidthCompact:
		return claudeWidthCompact
	case claudeWidthWide:
		return claudeWidthWide
	default:
		return claudeWidthAdaptive
	}
}

// normalizeClaudeHex folds one colour field onto the exact text the user
// typed (lowercase, trimmed) when MyGo accepts it; anything invalid falls
// back, so a damaged palette still paints with sane colours.
func normalizeClaudeHex(value, fallback string) string {
	shape := strings.TrimSpace(value)
	if _, err := parseHexColor(shape); err != nil {
		return fallback
	}
	return strings.ToLower(shape)
}

func normalizeClaudeScheme(scheme claudeColorScheme, fallback claudeColorScheme) claudeColorScheme {
	return claudeColorScheme{
		Canvas:  normalizeClaudeHex(scheme.Canvas, fallback.Canvas),
		Surface: normalizeClaudeHex(scheme.Surface, fallback.Surface),
		Text:    normalizeClaudeHex(scheme.Text, fallback.Text),
		Link:    normalizeClaudeHex(scheme.Link, fallback.Link),
	}
}

// claudeColor resolves one palette colour field; an unusable value falls back
// to the classic scheme's answer so a damaged palette still paints.
func claudeColor(value, fallback string) ui.Color {
	color, err := parseHexColor(value)
	if err == nil {
		return color
	}
	return ui.Hex(fallback)
}

// normalizeClaudePaletteDef cleans one palette for storage: hex fields fold,
// the name trims and the built-in flag stays honest.
func normalizeClaudePaletteDef(def claudePaletteDef) claudePaletteDef {
	if def.Builtin {
		return def
	}
	return claudePaletteDef{
		ID:      strings.TrimSpace(def.ID),
		Name:    strings.TrimSpace(def.Name),
		Accent:  normalizeClaudeHex(def.Accent, claudeAccent),
		Light:   normalizeClaudeScheme(def.Light, claudeBuiltinPalettes[0].Light),
		Dark:    normalizeClaudeScheme(def.Dark, claudeBuiltinPalettes[0].Dark),
		Builtin: false,
	}
}

// newClaudeCustomID mints a fresh id for a user palette; the nanosecond part
// keeps collisions practically impossible within one preferences file.
func newClaudeCustomID() string {
	return "custom-" + strconv.FormatInt(int64(time.Now().UnixNano()%1e12), 36)
}

// claudePaletteUsable reports whether a custom palette entry still deserves a
// chip: an id and a name at least, with normalized colours inside.
func claudePaletteUsable(def claudePaletteDef) bool {
	return strings.TrimSpace(def.ID) != "" && strings.TrimSpace(def.Name) != ""
}

// claudeAppearanceOptions is the snapshot the theme and the settings rows
// read: the selected palette id, the user palettes, the width and the serif
// choice. The mutex keeps the snapshot swap safe against a redraw.
type claudeAppearanceOptions struct {
	paletteID string
	custom    map[string]claudePaletteDef
	width     claudeWidthMode
	serif     bool
}

var (
	claudeOptionsLock  sync.RWMutex
	claudeOptionsValue = claudeAppearanceOptions{
		paletteID: claudeBuiltinPalettes[0].ID,
		width:     claudeWidthAdaptive,
	}
)

func claudeOptionsSnapshot() claudeAppearanceOptions {
	claudeOptionsLock.RLock()
	defer claudeOptionsLock.RUnlock()
	return claudeOptionsValue
}

func setClaudeAppearanceOptions(options claudeAppearanceOptions) {
	claudeOptionsLock.Lock()
	defer claudeOptionsLock.Unlock()
	claudeOptionsValue = options
}

// claudeOptionsFromPreferences folds the stored values into one snapshot;
// unknown palette ids and damaged custom entries roll back to the classic.
func claudeOptionsFromPreferences(preferences byopPreferences) claudeAppearanceOptions {
	custom := make(map[string]claudePaletteDef, len(preferences.ClaudeCustomPalettes))
	for id, def := range preferences.ClaudeCustomPalettes {
		custom[id] = normalizeClaudePaletteDef(def)
	}
	return claudeAppearanceOptions{
		paletteID: claudeSelectedPaletteID(preferences, custom),
		custom:    custom,
		width:     normalizeClaudeWidth(preferences.ClaudeWidth),
		serif:     preferences.ClaudeSerifBody == nil || *preferences.ClaudeSerifBody,
	}
}

// claudeSelectedPaletteID answers the palette the app should paint with: the
// saved id when it resolves, otherwise the classic built-in.
func claudeSelectedPaletteID(preferences byopPreferences, custom map[string]claudePaletteDef) string {
	id := strings.TrimSpace(preferences.ClaudePalette)
	if id != "" {
		if _, ok := custom[id]; ok {
			return id
		}
		for _, def := range claudeBuiltinPalettes {
			if def.ID == id {
				return id
			}
		}
	}
	return claudeBuiltinPalettes[0].ID
}

// claudeSelectedPalette resolves the palette to paint with: a usable custom
// entry first, then the built-ins, then the classic fallback.
func claudeSelectedPalette(dark bool) (claudePaletteDef, bool) {
	options := claudeOptionsSnapshot()
	if def, ok := options.custom[options.paletteID]; ok && claudePaletteUsable(def) {
		return normalizeClaudePaletteDef(def), true
	}
	for _, def := range claudeBuiltinPalettes {
		if def.ID == options.paletteID {
			return def, true
		}
	}
	return claudeBuiltinPalettes[0], true
}

// claudeSchemeFor picks the palette's half for the current dark mode.
func claudeSchemeFor(def claudePaletteDef, dark bool) claudeColorScheme {
	if dark {
		return def.Dark
	}
	return def.Light
}

// claudeDisplayLabel is the name the Claude sidebar shows: the user's custom
// display name, or the built-in Pi brand when none is set.
func (s *appState) claudeDisplayLabel() string {
	if s == nil {
		return text("claudeDisplayNameDefault")
	}
	if name := strings.TrimSpace(s.preferences.ClaudeDisplayName); name != "" {
		return name
	}
	return text("claudeDisplayNameDefault")
}

// syncClaudeOptions publishes the current preferences as the appearance
// snapshot; callers invalidate the UI themselves when the change is visible.
func (s *appState) syncClaudeOptions() {
	if s == nil {
		return
	}
	setClaudeAppearanceOptions(claudeOptionsFromPreferences(s.preferences))
}

// setClaudePalette selects one palette and persists the choice, rolling both
// copies back when the save fails.
func (s *appState) setClaudePalette(id string) {
	options := claudeOptionsSnapshot()
	next := id
	if _, ok := options.custom[next]; !ok {
		builtin := false
		for _, def := range claudeBuiltinPalettes {
			if def.ID == next {
				builtin = true
			}
		}
		if !builtin {
			return
		}
	}
	if strings.TrimSpace(s.preferences.ClaudePalette) == next {
		return
	}
	previous := s.preferences.ClaudePalette
	s.preferences.ClaudePalette = next
	s.syncClaudeOptions()
	s.invalidateUI()
	if err := s.persistPreferencePatch(func(preferences *byopPreferences) {
		preferences.ClaudePalette = next
	}); err != nil {
		s.preferences.ClaudePalette = previous
		s.syncClaudeOptions()
		s.invalidateUI()
		s.showNotice(text("noticePreferenceSaveAppearance"))
	}
}

// upsertClaudeCustomPalette stores one user palette and persists it, rolling
// back the in-memory copy when the save fails.
func (s *appState) upsertClaudeCustomPalette(def claudePaletteDef) error {
	def = normalizeClaudePaletteDef(def)
	if def.ID == "" || !claudePaletteUsable(def) {
		return errClaudePaletteInvalid
	}
	previous := s.preferences.ClaudeCustomPalettes
	next := make(map[string]claudePaletteDef, len(previous)+1)
	for id, entry := range previous {
		next[id] = entry
	}
	next[def.ID] = def
	s.preferences.ClaudeCustomPalettes = next
	s.syncClaudeOptions()
	s.invalidateUI()
	if err := s.persistPreferencePatch(func(preferences *byopPreferences) {
		if preferences.ClaudeCustomPalettes == nil {
			preferences.ClaudeCustomPalettes = make(map[string]claudePaletteDef)
		}
		preferences.ClaudeCustomPalettes[def.ID] = def
	}); err != nil {
		s.preferences.ClaudeCustomPalettes = previous
		s.syncClaudeOptions()
		s.invalidateUI()
		return err
	}
	return nil
}

// deleteClaudeCustomPalette removes one user palette and persists the list;
// the selection rolls back to the classic when the deleted palette was shown.
func (s *appState) deleteClaudeCustomPalette(id string) error {
	id = strings.TrimSpace(id)
	if id == "" {
		return errClaudePaletteInvalid
	}
	previous := s.preferences.ClaudeCustomPalettes
	next := make(map[string]claudePaletteDef, len(previous))
	for key, def := range previous {
		if key != id {
			next[key] = def
		}
	}
	selectedPrevious := s.preferences.ClaudePalette
	s.preferences.ClaudeCustomPalettes = next
	if selectedPrevious == id {
		s.preferences.ClaudePalette = claudeBuiltinPalettes[0].ID
	}
	s.syncClaudeOptions()
	s.invalidateUI()
	if err := s.persistPreferencePatch(func(preferences *byopPreferences) {
		custom := make(map[string]claudePaletteDef, len(previous))
		for key, def := range previous {
			if key != id {
				custom[key] = def
			}
		}
		preferences.ClaudeCustomPalettes = custom
		if preferences.ClaudePalette == id {
			preferences.ClaudePalette = claudeBuiltinPalettes[0].ID
		}
	}); err != nil {
		s.preferences.ClaudeCustomPalettes = previous
		s.preferences.ClaudePalette = selectedPrevious
		s.syncClaudeOptions()
		s.invalidateUI()
		return err
	}
	return nil
}

// setClaudeWidth stores the reading-column choice and persists it.
func (s *appState) setClaudeWidth(width claudeWidthMode) {
	width = normalizeClaudeWidth(string(width))
	if normalizeClaudeWidth(s.preferences.ClaudeWidth) == width {
		return
	}
	previous := s.preferences.ClaudeWidth
	s.preferences.ClaudeWidth = string(width)
	s.syncClaudeOptions()
	s.invalidateUI()
	if err := s.persistPreferencePatch(func(preferences *byopPreferences) {
		preferences.ClaudeWidth = string(width)
	}); err != nil {
		s.preferences.ClaudeWidth = previous
		s.syncClaudeOptions()
		s.invalidateUI()
		s.showNotice(text("noticePreferenceSaveAppearance"))
	}
}

// setClaudeSerifBody switches the conversation body between the serif and
// sans-serif families and persists the choice. Nil stays the serif default,
// so the first explicit sans writes false and still survives restart.
func (s *appState) setClaudeSerifBody(serif bool) {
	current := s.preferences.ClaudeSerifBody != nil && *s.preferences.ClaudeSerifBody
	if s.preferences.ClaudeSerifBody != nil && current == serif {
		return
	}
	previous := s.preferences.ClaudeSerifBody
	value := serif
	s.preferences.ClaudeSerifBody = &value
	s.syncClaudeOptions()
	s.invalidateUI()
	if err := s.persistPreferencePatch(func(preferences *byopPreferences) {
		preferences.ClaudeSerifBody = &value
	}); err != nil {
		s.preferences.ClaudeSerifBody = previous
		s.syncClaudeOptions()
		s.invalidateUI()
		s.showNotice(text("noticePreferenceSaveAppearance"))
	}
}

// setClaudeDisplayName stores the sidebar display name and persists it; an
// empty value keeps the built-in Pi brand.
func (s *appState) setClaudeDisplayName(name string) {
	name = strings.TrimSpace(name)
	if s.preferences.ClaudeDisplayName == name {
		return
	}
	previous := s.preferences.ClaudeDisplayName
	s.preferences.ClaudeDisplayName = name
	s.invalidateUI()
	if err := s.persistPreferencePatch(func(preferences *byopPreferences) {
		preferences.ClaudeDisplayName = name
	}); err != nil {
		s.preferences.ClaudeDisplayName = previous
		s.invalidateUI()
		s.showNotice(text("noticePreferenceSaveAppearance"))
	}
}

// errClaudePaletteInvalid marks a palette the store refuses: no id, no name
// or colours it cannot normalize.
var errClaudePaletteInvalid = errors.New("claude palette needs an id, a name and valid hex colours")

// claudePaletteDraft is the in-progress palette the settings editor shows:
// a name plus the light and dark schemes' canvas, surface, text and link
// colours and the shared accent, either creating a new palette or updating
// an existing custom one. error carries the first validation problem.
type claudePaletteDraft struct {
	id           string
	name         string
	lightCanvas  string
	lightSurface string
	lightText    string
	lightLink    string
	darkCanvas   string
	darkSurface  string
	darkText     string
	darkLink     string
	accent       string
	existing     bool
	error        string
}
