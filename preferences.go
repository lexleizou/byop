package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

const byopPreferencesVersion = 1

type byopPreferences struct {
	Version                int                         `json:"version"`
	Theme                  string                      `json:"theme,omitempty"`
	AppearancePreset       string                      `json:"appearancePreset,omitempty"`
	Contrast               string                      `json:"contrast,omitempty"`
	Motion                 string                      `json:"motion,omitempty"`
	PanelAnimationMS       int                         `json:"panelAnimationMs,omitempty"`
	Wallpaper              string                      `json:"wallpaper,omitempty"`
	JAgentWallpaper        string                      `json:"jAgentWallpaper,omitempty"`
	NavTransparency        int                         `json:"navTransparency"`
	GlassBlur              int                         `json:"glassBlur"`
	GlassRefraction        bool                        `json:"glassRefraction"`
	UILanguage             string                      `json:"uiLanguage,omitempty"`
	PluginThemePluginID    string                      `json:"pluginThemePluginId,omitempty"`
	PluginThemeResourceID  string                      `json:"pluginThemeResourceId,omitempty"`
	FollowUpStyle          string                      `json:"followUpStyle,omitempty"`
	RunningSendMode        string                      `json:"runningSendMode,omitempty"`
	NavCollapsed           bool                        `json:"navCollapsed,omitempty"`
	NavExpandedWidth       float32                     `json:"navExpandedWidth,omitempty"`
	JAgentNavExpandedWidth float32                     `json:"jAgentNavExpandedWidth,omitempty"`
	TasksOpen              bool                        `json:"tasksOpen,omitempty"`
	PluginChatOpen         bool                        `json:"pluginChatOpen,omitempty"`
	PluginChatWidth        float32                     `json:"pluginChatWidth,omitempty"`
	Workspace              string                      `json:"workspace,omitempty"`
	ClaudePalette          string                      `json:"claudePalette,omitempty"`
	ClaudeCustomPalettes   map[string]claudePaletteDef `json:"claudeCustomPalettes,omitempty"`
	ClaudeWidth            string                      `json:"claudeWidth,omitempty"`
	// P33: nil keeps the serif default for a new or missing preference; an
	// explicit sans persists as false so the choice survives restart.
	ClaudeSerifBody                *bool                                 `json:"claudeSerifBody,omitempty"`
	ClaudeDisplayName              string                                `json:"claudeDisplayName,omitempty"`
	LegacyMigrationPromptDismissed bool                                  `json:"legacyMigrationPromptDismissed,omitempty"`
	LastSessionByWorkspace         map[string]string                     `json:"lastSessionByWorkspace,omitempty"`
	SessionOrganization            map[string]map[string]sessionOrgEntry `json:"sessionOrganization,omitempty"`
	Drafts                         map[string]legacyDraft                `json:"drafts,omitempty"`
	Legacy                         map[string]legacyValue                `json:"legacy,omitempty"`
	ClaudeChatView                 string                                `json:"claudeChatView,omitempty"`     // "chat" (default) or "trajectory"
	ClaudeProcessFlat              bool                                  `json:"claudeProcessFlat,omitempty"`  // true = flat process display
	ClaudeHomeStyle                string                                `json:"claudeHomeStyle,omitempty"`    // "classic" (default) or "studio"
	ClaudeMascotHidden             bool                                  `json:"claudeMascotHidden,omitempty"` // true = hide the Pi pixel mascot
	ClaudeModelSort                string                                `json:"claudeModelSort,omitempty"`    // "catalog" (default), "model", or "brand"
}

type legacyValue struct {
	Value      json.RawMessage `json:"value"`
	Source     string          `json:"source"`
	ImportedAt string          `json:"importedAt"`
}

type legacyDraft struct {
	Text       string `json:"text"`
	Source     string `json:"source"`
	ImportedAt string `json:"importedAt"`
}

type byopPreferencesStore struct {
	mu      sync.Mutex
	path    string
	warning string
}

func defaultByopPreferences() byopPreferences {
	return byopPreferences{
		Version: byopPreferencesVersion,
		Theme:   string(themeSystem),
		// P32 §3: a fresh install lands on the BoardUI preset. The
		// normalizeAppearancePreset fallback stays BYOP so a damaged or
		// unknown saved value still rolls back visibly, not silently.
		AppearancePreset:       string(appearancePresetBoardUI),
		Contrast:               string(contrastSystem),
		Motion:                 string(motionSystem),
		PanelAnimationMS:       defaultPanelAnimationMS,
		Wallpaper:              runtimeTokens.Glass.WallpaperDefault,
		JAgentWallpaper:        "jagent-misty-mountains",
		NavTransparency:        runtimeTokens.Glass.NavTransparencyDefault,
		GlassBlur:              runtimeTokens.Glass.BlurDefault,
		GlassRefraction:        runtimeTokens.Glass.RefractionDefault,
		UILanguage:             "system",
		FollowUpStyle:          string(followUpStyleGhost),
		RunningSendMode:        string(runningSendQueue),
		LastSessionByWorkspace: make(map[string]string),
		SessionOrganization:    make(map[string]map[string]sessionOrgEntry),
		Drafts:                 make(map[string]legacyDraft),
		Legacy:                 make(map[string]legacyValue),
	}
}

func newByopPreferencesStore(configDir string) *byopPreferencesStore {
	return &byopPreferencesStore{path: filepath.Join(configDir, "preferences.json")}
}

func (store *byopPreferencesStore) load() (byopPreferences, string) {
	store.mu.Lock()
	defer store.mu.Unlock()

	preferences := defaultByopPreferences()
	data, err := os.ReadFile(store.path)
	if errors.Is(err, os.ErrNotExist) {
		store.warning = ""
		return preferences, ""
	}
	if err != nil {
		store.warning = "Preferences could not be read; defaults are in use."
		return preferences, store.warning
	}
	if len(bytes.TrimSpace(data)) == 0 {
		store.warning = "Preferences are empty; defaults are in use."
		return preferences, store.warning
	}
	decoder := json.NewDecoder(bytes.NewReader(data))
	if err := decoder.Decode(&preferences); err != nil {
		store.warning = "Preferences file is damaged; defaults are in use and the original file is preserved."
		return defaultByopPreferences(), store.warning
	}
	var trailing any
	if err := decoder.Decode(&trailing); !errors.Is(err, io.EOF) {
		store.warning = "Preferences file is damaged; defaults are in use and the original file is preserved."
		return defaultByopPreferences(), store.warning
	}
	var rawFields map[string]json.RawMessage
	if err := json.Unmarshal(data, &rawFields); err != nil {
		store.warning = "Preferences file is damaged; defaults are in use and the original file is preserved."
		return defaultByopPreferences(), store.warning
	}
	_, hasMotion := rawFields["motion"]
	_, hasPanelAnimationMS := rawFields["panelAnimationMs"]
	if hasMotion && !hasPanelAnimationMS {
		preferences.Motion = string(motionReduced)
	}
	normalizeByopPreferences(&preferences)
	store.warning = ""
	return preferences, ""
}

func normalizeByopPreferences(preferences *byopPreferences) {
	if preferences == nil {
		return
	}
	if preferences.Version == 0 {
		preferences.Version = byopPreferencesVersion
	}
	switch themeMode(strings.ToLower(strings.TrimSpace(preferences.Theme))) {
	case themeLight, themeDark, themeSystem:
		preferences.Theme = strings.ToLower(strings.TrimSpace(preferences.Theme))
	default:
		preferences.Theme = string(themeSystem)
	}
	preferences.AppearancePreset = string(normalizeAppearancePreset(preferences.AppearancePreset))
	preferences.UILanguage = savedUILanguage(preferences.UILanguage)
	preferences.FollowUpStyle = string(normalizeFollowUpStyle(preferences.FollowUpStyle))
	preferences.RunningSendMode = string(normalizeRunningSendMode(preferences.RunningSendMode))
	preferences.Contrast = string(normalizeContrastMode(preferences.Contrast))
	preferences.Motion = string(normalizeMotionMode(preferences.Motion))
	preferences.PanelAnimationMS = normalizePanelAnimationMS(preferences.PanelAnimationMS)
	preferences.Wallpaper = normalizeWallpaper(preferences.Wallpaper)
	preferences.JAgentWallpaper = normalizeJAgentWallpaper(preferences.JAgentWallpaper)
	preferences.NavExpandedWidth = normalizeNavExpandedWidth(preferences.NavExpandedWidth)
	preferences.JAgentNavExpandedWidth = normalizeJAgentNavExpandedWidth(preferences.JAgentNavExpandedWidth)
	preferences.PluginChatWidth = normalizePluginChatWidth(preferences.PluginChatWidth)
	preferences.NavTransparency = min(max(preferences.NavTransparency, 0), 100)
	preferences.GlassBlur = min(max(preferences.GlassBlur, 0), runtimeTokens.Glass.BlurMax)
	if preferences.LastSessionByWorkspace == nil {
		preferences.LastSessionByWorkspace = make(map[string]string)
	}
	if preferences.SessionOrganization == nil {
		preferences.SessionOrganization = make(map[string]map[string]sessionOrgEntry)
	}
	if preferences.Drafts == nil {
		preferences.Drafts = make(map[string]legacyDraft)
	}
	if preferences.Legacy == nil {
		preferences.Legacy = make(map[string]legacyValue)
	}
	// P33: the Claude Style preset's palette, width, serif and display name
	// choices fold onto canonical values; a saved palette id that no longer
	// resolves rolls back inside claudeSelectedPaletteID at read time.
	if preferences.ClaudeCustomPalettes != nil {
		custom := make(map[string]claudePaletteDef, len(preferences.ClaudeCustomPalettes))
		for id, def := range preferences.ClaudeCustomPalettes {
			custom[id] = normalizeClaudePaletteDef(def)
		}
		preferences.ClaudeCustomPalettes = custom
	}
	preferences.ClaudeWidth = string(normalizeClaudeWidth(preferences.ClaudeWidth))
	// P33 Seat B's own choices fold to canonical values too: an unknown chat
	// view or home style reads as the classic default at read time already,
	// but persisting keeps the file honest.
	if preferences.ClaudeChatView != "trajectory" {
		preferences.ClaudeChatView = "chat"
	}
	if preferences.ClaudeHomeStyle != "studio" {
		preferences.ClaudeHomeStyle = "classic"
	}
	preferences.ClaudeModelSort = normalizeClaudeModelSort(preferences.ClaudeModelSort)
}

// The plugin view's chat panel (P32 §6.5 G) is clamped between these widths;
// an unset (0) value means the default, the same convention as the nav width.
const (
	pluginChatMinWidth     float32 = 380
	pluginChatMaxWidth     float32 = 560
	pluginChatDefaultWidth float32 = 420
)

func normalizePluginChatWidth(value float32) float32 {
	if value <= 0 {
		return pluginChatDefaultWidth
	}
	return min(max(value, pluginChatMinWidth), pluginChatMaxWidth)
}

func normalizeWallpaper(value string) string {
	value = strings.ToLower(strings.TrimSpace(value))
	switch value {
	case "ember", "jade", "graphite", "none":
		return value
	default:
		if normalized := strings.ToLower(strings.TrimSpace(runtimeTokens.Glass.WallpaperDefault)); normalized != "" {
			return normalized
		}
		return "ember"
	}
}

func normalizeJAgentWallpaper(value string) string {
	value = strings.ToLower(strings.TrimSpace(value))
	switch value {
	case "jagent-misty-mountains", "none":
		return value
	default:
		return "jagent-misty-mountains"
	}
}

func cloneByopPreferences(preferences byopPreferences) byopPreferences {
	clone := preferences
	clone.LastSessionByWorkspace = make(map[string]string, len(preferences.LastSessionByWorkspace))
	for key, value := range preferences.LastSessionByWorkspace {
		clone.LastSessionByWorkspace[key] = value
	}
	clone.SessionOrganization = make(map[string]map[string]sessionOrgEntry, len(preferences.SessionOrganization))
	for workspace, entries := range preferences.SessionOrganization {
		clonedEntries := make(map[string]sessionOrgEntry, len(entries))
		for key, entry := range entries {
			clonedEntries[key] = entry
		}
		clone.SessionOrganization[workspace] = clonedEntries
	}
	clone.Drafts = make(map[string]legacyDraft, len(preferences.Drafts))
	for key, value := range preferences.Drafts {
		clone.Drafts[key] = value
	}
	clone.Legacy = make(map[string]legacyValue, len(preferences.Legacy))
	for key, value := range preferences.Legacy {
		value.Value = cloneRawMessage(value.Value)
		clone.Legacy[key] = value
	}
	clone.ClaudeCustomPalettes = make(map[string]claudePaletteDef, len(preferences.ClaudeCustomPalettes))
	for id, def := range preferences.ClaudeCustomPalettes {
		clone.ClaudeCustomPalettes[id] = def
	}
	return clone
}

func cloneRawMessage(value json.RawMessage) json.RawMessage {
	if value == nil {
		return nil
	}
	return append(json.RawMessage(nil), value...)
}

func (store *byopPreferencesStore) save(preferences byopPreferences) error {
	store.mu.Lock()
	defer store.mu.Unlock()

	normalizeByopPreferences(&preferences)
	data, err := json.MarshalIndent(preferences, "", "  ")
	if err != nil {
		return fmt.Errorf("encode preferences: %w", err)
	}
	data = append(data, '\n')
	directory := filepath.Dir(store.path)
	if err := os.MkdirAll(directory, 0o700); err != nil {
		return fmt.Errorf("create preferences directory: %w", err)
	}
	if err := os.Chmod(directory, 0o700); err != nil {
		return fmt.Errorf("set preferences directory mode: %w", err)
	}
	if store.warning != "" {
		if _, err := os.Stat(store.path); err == nil {
			backup := filepath.Join(directory,
				"preferences.corrupt-"+time.Now().UTC().Format("20060102T150405.000000000Z")+".json")
			if err := os.Rename(store.path, backup); err != nil {
				return fmt.Errorf("preserve damaged preferences: %w", err)
			}
		} else if !errors.Is(err, os.ErrNotExist) {
			return fmt.Errorf("inspect damaged preferences: %w", err)
		}
	}
	temp, err := os.CreateTemp(directory, ".preferences-*.tmp")
	if err != nil {
		return fmt.Errorf("create preferences file: %w", err)
	}
	tempName := temp.Name()
	remove := true
	defer func() {
		_ = temp.Close()
		if remove {
			_ = os.Remove(tempName)
		}
	}()
	if err := temp.Chmod(0o600); err != nil {
		return fmt.Errorf("set preferences file mode: %w", err)
	}
	if _, err := temp.Write(data); err != nil {
		return fmt.Errorf("write preferences: %w", err)
	}
	if err := temp.Close(); err != nil {
		return fmt.Errorf("close preferences: %w", err)
	}
	if err := os.Rename(tempName, store.path); err != nil {
		return fmt.Errorf("replace preferences: %w", err)
	}
	remove = false
	store.warning = ""
	return nil
}

func (store *byopPreferencesStore) warningSnapshot() string {
	store.mu.Lock()
	defer store.mu.Unlock()
	return store.warning
}

func (store *byopPreferencesStore) clearWarning() {
	store.mu.Lock()
	defer store.mu.Unlock()
	store.warning = ""
}
