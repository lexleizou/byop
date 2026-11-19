package main

import (
	"context"
	"fmt"
	"math"
	"os/exec"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/egoist/mygo/ui"
	"github.com/oneo-me/onevra/source/components"
)

type hudState struct {
	cwd                   string
	branch                string
	stats                 *piSessionStats
	autoCompact           bool
	contextWindowFallback int
	usingSubscription     bool
	generation            uint64
	branchGeneration      uint64
	avgOutputTokens       int64
	avgGenerationSeconds  float64
	statsRequest          uint64
	statsRequestedAt      time.Time
	statsLoading          bool
	currentTPS            float64
	currentTPSKnown       bool
	currentTPSUpdatedAt   time.Time
	streamStartedAt       time.Time
	streamTokens          float64
	liveTurnOutputTokens  float64
}

func (s *appState) beginPiHUD(cwd string, state *piSessionState) {
	s.hud.generation++
	s.hud.branchGeneration++
	s.hud.cwd = strings.TrimSpace(cwd)
	s.hud.branch = ""
	s.hud.stats = nil
	s.hud.statsLoading = false
	s.hud.usingSubscription = false
	s.hud.avgOutputTokens = 0
	s.hud.avgGenerationSeconds = 0
	s.hud.liveTurnOutputTokens = 0
	s.resetPiHUDSpeed()
	s.applyPiHUDState(state)
	s.refreshPiHUDBranch()
	s.refreshPiHUD()
}

func (s *appState) resetPiHUDData() {
	s.hud.generation++
	s.hud.stats = nil
	s.hud.statsRequestedAt = time.Time{}
	s.hud.statsLoading = false
	s.hud.avgOutputTokens = 0
	s.hud.avgGenerationSeconds = 0
	s.hud.liveTurnOutputTokens = 0
	s.resetPiHUDSpeed()
}

func (s *appState) clearPiHUD() {
	s.hud.generation++
	s.hud.branchGeneration++
	s.hud.cwd = ""
	s.hud.branch = ""
	s.hud.stats = nil
	s.hud.statsRequestedAt = time.Time{}
	s.hud.statsLoading = false
	s.hud.autoCompact = false
	s.hud.contextWindowFallback = 0
	s.hud.usingSubscription = false
	s.hud.avgOutputTokens = 0
	s.hud.avgGenerationSeconds = 0
	s.hud.liveTurnOutputTokens = 0
	s.resetPiHUDSpeed()
}

func (s *appState) applyPiHUDState(state *piSessionState) {
	if state == nil {
		return
	}
	s.hud.autoCompact = state.AutoCompactionEnabled
	s.hud.contextWindowFallback = state.Model.ContextWindow
}

func (s *appState) refreshPiHUDBranch() {
	cwd := strings.TrimSpace(s.hud.cwd)
	if cwd == "" {
		return
	}
	generation := s.hud.generation
	s.hud.branchGeneration++
	branchGeneration := s.hud.branchGeneration
	go func() {
		branch := piGitBranch(cwd)
		s.postUI(func() {
			if generation != s.hud.generation ||
				branchGeneration != s.hud.branchGeneration ||
				cwd != s.hud.cwd {
				return
			}
			s.hud.branch = branch
		})
	}()
}

func piGitBranch(cwd string) string {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "git", "-C", cwd, "rev-parse", "--abbrev-ref", "HEAD")
	output, err := cmd.Output()
	if err != nil {
		return ""
	}
	branch := strings.TrimSpace(string(output))
	if branch == "" || branch == "HEAD" {
		hashCtx, hashCancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer hashCancel()
		hashCmd := exec.CommandContext(hashCtx, "git", "-C", cwd, "rev-parse", "--short", "HEAD")
		hash, hashErr := hashCmd.Output()
		if hashErr != nil {
			return ""
		}
		return strings.TrimSpace(string(hash))
	}
	return branch
}

func (s *appState) refreshPiHUD() {
	if s.pi == nil || s.piConn != piConnected {
		return
	}
	client := s.pi
	epoch := s.piEpoch
	generation := s.hud.generation
	s.hud.statsRequest++
	request := s.hud.statsRequest
	s.hud.statsRequestedAt = time.Now()
	s.hud.statsLoading = true
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		stats, err := client.GetSessionStats(ctx)
		s.postUI(func() { s.applyPiHUDStats(generation, epoch, request, client, stats, err) })
	}()
}

func (s *appState) applyPiHUDStats(generation, epoch, request uint64, client *piClient,
	stats *piSessionStats, err error,
) {
	if generation != s.hud.generation ||
		epoch != s.piEpoch ||
		request != s.hud.statsRequest ||
		client != s.pi {
		return
	}
	s.hud.statsLoading = false
	if err != nil || stats == nil {
		return
	}
	s.hud.stats = stats
}

func (s *appState) recordPiHUDSample(outputTokens int64, seconds float64) {
	if outputTokens <= 0 || seconds <= 0 {
		return
	}
	s.hud.avgOutputTokens += outputTokens
	s.hud.avgGenerationSeconds += seconds
	s.hud.currentTPS = float64(outputTokens) / seconds
	s.hud.currentTPSKnown = true
	s.hud.currentTPSUpdatedAt = time.Now()
	s.hud.streamStartedAt = time.Time{}
	s.hud.streamTokens = 0
}

func (s *appState) piHUDAverageTokensPerSecond() (float64, bool) {
	if s.hud.avgOutputTokens <= 0 || s.hud.avgGenerationSeconds <= 0 {
		return 0, false
	}
	return float64(s.hud.avgOutputTokens) / s.hud.avgGenerationSeconds, true
}

func (s *appState) beginPiHUDSpeed() {
	s.hud.liveTurnOutputTokens = 0
	s.hud.currentTPS = 0
	s.hud.currentTPSKnown = false
	s.hud.currentTPSUpdatedAt = time.Time{}
	s.hud.streamStartedAt = time.Time{}
	s.hud.streamTokens = 0
}

func (s *appState) resetPiHUDSpeed() {
	s.hud.liveTurnOutputTokens = 0
	s.hud.currentTPS = 0
	s.hud.currentTPSKnown = false
	s.hud.currentTPSUpdatedAt = time.Time{}
	s.hud.streamStartedAt = time.Time{}
	s.hud.streamTokens = 0
}

func (s *appState) observePiHUDSpeed(delta string) {
	s.observePiHUDSpeedAt(delta, time.Now())
}

func piHUDEstimatedTokens(value string) float64 {
	var wide, narrow int
	for _, r := range value {
		if unicode.Is(unicode.Han, r) || unicode.Is(unicode.Hiragana, r) ||
			unicode.Is(unicode.Katakana, r) || unicode.Is(unicode.Hangul, r) {
			wide++
		} else {
			narrow++
		}
	}
	return max(1, float64(wide)+float64(narrow)/4)
}

func (s *appState) observePiHUDSpeedAt(delta string, now time.Time) {
	delta = strings.TrimSpace(delta)
	if delta == "" {
		return
	}
	if s.hud.streamStartedAt.IsZero() {
		s.hud.streamStartedAt = now
	}
	estimated := piHUDEstimatedTokens(delta)
	s.hud.liveTurnOutputTokens += estimated
	s.hud.streamTokens += estimated
	elapsed := now.Sub(s.hud.streamStartedAt)
	if elapsed < 250*time.Millisecond || s.hud.streamTokens <= 0 {
		return
	}
	s.hud.currentTPS = s.hud.streamTokens / elapsed.Seconds()
	s.hud.currentTPSKnown = true
	s.hud.currentTPSUpdatedAt = now
	s.hud.streamStartedAt = now
	s.hud.streamTokens = 0
}

func (s *appState) refreshPiHUDIfStale(now time.Time) {
	if s.hud.statsLoading {
		return
	}
	if !s.hud.statsRequestedAt.IsZero() && now.Sub(s.hud.statsRequestedAt) < 2*time.Second {
		return
	}
	s.refreshPiHUD()
}

func formatPiTokens(count int64) string {
	if count < 0 {
		count = 0
	}
	switch {
	case count < 1000:
		return strconv.FormatInt(count, 10)
	case count < 10000:
		return fmt.Sprintf("%.1fk", float64(count)/1000)
	case count < 1000000:
		return fmt.Sprintf("%dk", int64((float64(count)/1000)+0.5))
	case count < 10000000:
		return fmt.Sprintf("%.1fM", float64(count)/1000000)
	default:
		return fmt.Sprintf("%dM", int64((float64(count)/1000000)+0.5))
	}
}

func piCacheHitRate(stats *piSessionStats) (float64, bool) {
	if stats == nil {
		return 0, false
	}
	cacheRead := max(int64(0), stats.Tokens.CacheRead)
	total := max(int64(0), stats.Tokens.Input) + cacheRead + max(int64(0), stats.Tokens.CacheWrite)
	if total <= 0 {
		return 0, false
	}
	return float64(cacheRead) / float64(total) * 100, true
}

func piContextPercent(stats *piSessionStats) (float64, bool) {
	if stats == nil || stats.ContextUsage == nil || stats.ContextUsage.Percent == nil {
		return 0, false
	}
	return *stats.ContextUsage.Percent, true
}

func piContextWindow(stats *piSessionStats, fallback int) int {
	if stats != nil && stats.ContextUsage != nil && stats.ContextUsage.ContextWindow > 0 {
		return stats.ContextUsage.ContextWindow
	}
	return max(0, fallback)
}

func hudContextSeverity(percent float64, hasPercent bool) int {
	if !hasPercent {
		return 0
	}
	switch {
	case percent > 90:
		return 2
	case percent > 70:
		return 1
	default:
		return 0
	}
}

func truncateHUDStatus(value string, limit int) string {
	value = singleLineText(value)
	if limit <= 0 {
		return ""
	}
	runes := []rune(value)
	if len(runes) <= limit {
		return value
	}
	if limit == 1 {
		return "…"
	}
	return string(runes[:limit-1]) + "…"
}

func formatHUDContextTokens(count int64) string {
	if count < 0 {
		count = 0
	}
	switch {
	case count < 1000:
		return strconv.FormatInt(count, 10)
	case count < 1000000:
		return compactContextWindow(int(count), 1000) + "K"
	default:
		return compactContextWindow(int(count), 1000000) + "M"
	}
}

func piHUDContextSummary(stats *piSessionStats, fallbackWindow int, autoCompact bool) string {
	percent, hasPercent := piContextPercent(stats)
	window := piContextWindow(stats, fallbackWindow)
	var used *int64
	if stats != nil && stats.ContextUsage != nil {
		used = stats.ContextUsage.Tokens
	}

	body := ""
	switch {
	case used != nil && window > 0 && hasPercent:
		body = fmt.Sprintf("%.1f%% · %s / %s",
			percent, formatHUDContextTokens(*used), formatContextWindow(window))
	case used != nil && window > 0:
		body = formatHUDContextTokens(*used) + " / " + formatContextWindow(window)
	case hasPercent && window > 0:
		body = fmt.Sprintf("%.1f%% · %s", percent, formatContextWindow(window))
	case used != nil:
		body = formatHUDContextTokens(*used)
	case hasPercent:
		body = fmt.Sprintf("%.1f%%", percent)
	default:
		return ""
	}
	if autoCompact {
		body += text("hudAutoSuffix")
	}
	return textArgs("hudContextUsage", map[string]any{"usage": body})
}

func (s *appState) piHUDModelName() string {
	if name := strings.TrimSpace(s.piModelName); name != "" {
		return name
	}
	for _, model := range s.piModels {
		if model.Provider == s.piModelProvider && model.ID == s.piModelID {
			return fallback(strings.TrimSpace(model.Name), s.piModelID)
		}
	}
	if model := strings.TrimSpace(s.piModel); model != "" {
		return model
	}
	return ""
}

const (
	piTPSExcellentThreshold = 80.0
	piTPSFastThreshold      = 40.0
	piTPSModerateThreshold  = 20.0
	piTPSLowThreshold       = 5.0
	piTPSStaleAfter         = 30 * time.Second
)

type piTPSTier uint8

const (
	piTPSExcellent piTPSTier = iota
	piTPSFast
	piTPSModerate
	piTPSLow
	piTPSPoor
)

func piTPSTierFor(rate float64) piTPSTier {
	switch {
	case rate >= piTPSExcellentThreshold:
		return piTPSExcellent
	case rate >= piTPSFastThreshold:
		return piTPSFast
	case rate >= piTPSModerateThreshold:
		return piTPSModerate
	case rate >= piTPSLowThreshold:
		return piTPSLow
	default:
		return piTPSPoor
	}
}

func piTPSStyle(t *ui.Theme, rate float64) (foreground, background, border ui.Color) {
	switch piTPSTierFor(rate) {
	case piTPSExcellent:
		foreground = t.Success
	case piTPSFast:
		foreground = t.Success.Mix(t.TextMuted, .30)
	case piTPSModerate:
		foreground = t.Warning
	case piTPSLow:
		foreground = t.TextMuted
	default:
		foreground = t.Danger
	}
	return foreground, foreground.Alpha(.10), foreground.Alpha(.30)
}

// piTPSCapsuleStyle is the live t/s capsule as it is painted: piTPSStyle's
// tier colour, then nudged until it reads against the surface the capsule
// actually sits on (P30 1.2), and the capsule's own translucent fill and edge
// built from that final ink. The rate calculation, its updates, the 30s
// staleness rule and the tier grading all stay in piTPSTierFor and
// piTPSStyle; only the displayed colour moves here.
func piTPSCapsuleStyle(t *ui.Theme, p palette, rate float64) (
	foreground, background, border ui.Color,
) {
	foreground, _, _ = piTPSStyle(t, rate)
	foreground = p29AccessibleInk(p, foreground, p29ContrastText)
	return foreground, foreground.Alpha(.10), foreground.Alpha(.30)
}

func (s *appState) piHUDCurrentTPS() (float64, bool) {
	if !s.hud.currentTPSKnown {
		return 0, false
	}
	if !s.hud.currentTPSUpdatedAt.IsZero() &&
		time.Since(s.hud.currentTPSUpdatedAt) > piTPSStaleAfter {
		return 0, false
	}
	return s.hud.currentTPS, true
}

type hudItemKind uint8

const (
	hudItemMeta hudItemKind = iota
	hudItemModel
	hudItemTurnTokens
	hudItemTPS
	hudItemContextCapacity
)

type hudItemSide uint8

const (
	hudItemLeft hudItemSide = iota
	hudItemRight
)

type hudItem struct {
	label, value string
	flexible     bool
	kind         hudItemKind
	side         hudItemSide
	// tone is a plugin status tone, "" or one of the plugin tones, and colours
	// the value the way the task panel colours its status.
	tone string
}

func (s *appState) piHUDConnected() bool {
	return s.piConn == piConnected && !s.piConnectionErrorActive()
}

func (s *appState) piHUDPrimaryItems() []hudItem {
	if !s.piHUDConnected() {
		return nil
	}
	items := make([]hudItem, 0, 2)
	if model := s.piHUDModelName(); model != "" {
		items = append(items, hudItem{value: model, flexible: true, kind: hudItemModel})
	}
	if rate, ok := s.piHUDCurrentTPS(); ok {
		items = append(items, hudItem{
			value: textArgs("hudTokensPerSecond", map[string]any{
				"speed": fmt.Sprintf("%.1f", rate),
			}),
			kind: hudItemTPS,
		})
	}
	return items
}

func (s *appState) piHUDTurnItems(message *chatMessage) []hudItem {
	items := s.piHUDPrimaryItems()
	outputTokens := int64(0)
	if message != nil {
		outputTokens = message.outputTokens
	}
	if s.runActive() {
		outputTokens += int64(math.Round(s.hud.liveTurnOutputTokens))
	}
	if outputTokens <= 0 {
		return items
	}
	withTokens := make([]hudItem, 0, len(items)+1)
	for _, item := range items {
		withTokens = append(withTokens, item)
		if item.kind == hudItemModel {
			withTokens = append(withTokens, hudItem{
				value: "↓" + formatPiTokens(outputTokens),
				kind:  hudItemTurnTokens,
			})
		}
	}
	if len(withTokens) == len(items) {
		withTokens = append([]hudItem{{
			value: "↓" + formatPiTokens(outputTokens),
			kind:  hudItemTurnTokens,
		}}, items...)
	}
	return withTokens
}

func piHUDContextCapacitySummary(
	stats *piSessionStats,
	fallbackWindow int,
	autoCompact bool,
) string {
	window := piContextWindow(stats, fallbackWindow)
	if window <= 0 {
		return ""
	}
	body := formatContextWindow(window)
	if autoCompact {
		body += text("hudAutoSuffix")
	}
	return textArgs("hudContextUsage", map[string]any{"usage": body})
}

func (s *appState) piHUDFooterItems() []hudItem {
	if !s.piHUDConnected() {
		return nil
	}
	items := make([]hudItem, 0, 8)
	context := piHUDContextSummary(
		s.hud.stats,
		s.hud.contextWindowFallback,
		s.hud.autoCompact,
	)
	if context == "" {
		context = piHUDContextCapacitySummary(
			s.hud.stats,
			s.hud.contextWindowFallback,
			s.hud.autoCompact,
		)
	}
	if context != "" {
		items = append(items, hudItem{
			value: context, flexible: true, kind: hudItemContextCapacity,
		})
	}
	if stats := s.hud.stats; stats != nil {
		tokens := make([]string, 0, 4)
		if value := stats.Tokens.Input; value > 0 {
			tokens = append(tokens, "↑"+formatPiTokens(value))
		}
		if value := stats.Tokens.Output; value > 0 {
			tokens = append(tokens, "↓"+formatPiTokens(value))
		}
		if len(tokens) > 0 {
			items = append(items, hudItem{value: strings.Join(tokens, " ")})
		}
		if rate, ok := piCacheHitRate(stats); ok {
			value := fmt.Sprintf("%d%%", int64(math.Round(rate)))
			label := strings.TrimSpace(strings.TrimSuffix(
				textArgs("hudCache", map[string]any{"percent": int64(math.Round(rate))}),
				value,
			))
			items = append(items, hudItem{label: label, value: value, flexible: true})
		}
	}
	if speed, ok := s.piHUDAverageTokensPerSecond(); ok {
		items = append(items, hudItem{
			value: textArgs("hudAverageSpeed", map[string]any{
				"speed": fmt.Sprintf("%.1f", speed),
			}),
		})
	}
	items = append(items, s.piHUDBranchItem()...)
	if stats := s.hud.stats; stats != nil && (stats.Cost > 0 || s.hud.usingSubscription) {
		cost := fmt.Sprintf("$%.3f", stats.Cost)
		if s.hud.usingSubscription {
			cost += text("hudSubscriptionSuffix")
		}
		items = append(items, hudItem{value: cost, flexible: true})
	}
	items = append(items, s.piHUDPluginStatusItems()...)
	return items
}

// piHUDBranchItem returns the git-branch status item, if any. It is one of the
// session-status signals the Claude preset surfaces beside its own stats row.
func (s *appState) piHUDBranchItem() []hudItem {
	if branch := strings.TrimSpace(s.hud.branch); branch != "" {
		return []hudItem{{value: branch, flexible: true}}
	}
	return nil
}

// piHUDPluginStatusItems returns one status item per visible plugin, keyed by
// plugin id for a stable order. The HUD is the status line of the running
// session, so these share its visibility and sit on the right beside any Pi
// extension statuses.
func (s *appState) piHUDPluginStatusItems() []hudItem {
	items := make([]hudItem, 0, len(s.pluginStatusItems))
	for _, key := range s.pluginStatusItemKeys() {
		item := s.pluginStatusItems[key]
		if strings.TrimSpace(item.Text) == "" {
			continue
		}
		items = append(items, hudItem{
			label:    truncateHUDStatus(item.Title, 24),
			value:    truncateHUDStatus(item.Text, 40),
			flexible: true,
			side:     hudItemRight,
			tone:     item.Tone,
		})
	}
	return items
}

// piHUDClaudeFooterItems returns the session-status signals — the git branch and
// the per-plugin status lines — that the Claude preset appends to its concise
// stats row (review #2). The stats row already surfaces context, tokens, cache,
// speed and cost, so only these unique items are added to the Claude footer.
func (s *appState) piHUDClaudeFooterItems() []hudItem {
	if !s.piHUDConnected() {
		return nil
	}
	items := s.piHUDBranchItem()
	return append(items, s.piHUDPluginStatusItems()...)
}

// pluginStatusItemKeys lists the plugins that currently hold a status item, in
// a stable order.
func (s *appState) pluginStatusItemKeys() []string {
	if len(s.pluginStatusItems) == 0 {
		return nil
	}
	keys := make([]string, 0, len(s.pluginStatusItems))
	for key, item := range s.pluginStatusItems {
		if item.Hidden || strings.TrimSpace(item.Text) == "" {
			continue
		}
		keys = append(keys, key)
	}
	sort.Strings(keys)
	return keys
}

func (s *appState) piHUDItems() []hudItem {
	if s.piConn != piConnected || s.piConnectionErrorActive() {
		return nil
	}
	return mergePiHUDItems(s.piHUDPrimaryItems(), s.piHUDFooterItems())
}

func mergePiHUDItems(primary, footer []hudItem) []hudItem {
	items := append([]hudItem(nil), primary...)
	return append(items, footer...)
}

func piHUDItemsLabel(items []hudItem) string {
	parts := make([]string, 0, len(items))
	for _, item := range items {
		if item.label == "" {
			parts = append(parts, item.value)
			continue
		}
		parts = append(parts, item.label+" "+item.value)
	}
	return strings.Join(parts, "  ")
}

func (s *appState) piHUDLabel() string {
	return piHUDItemsLabel(s.piHUDItems())
}

func (s *appState) piHUDTurnLabel(message *chatMessage) string {
	return piHUDItemsLabel(s.piHUDTurnItems(message))
}

func (s *appState) piHUDFooterLabel() string {
	return piHUDItemsLabel(s.piHUDFooterItems())
}

// piHUDShowsContextCapacity reports whether the composer's secondary HUD row
// already shows a non-empty context capacity item, so the accessory row can
// skip its own capacity chip.
func (s *appState) piHUDShowsContextCapacity() bool {
	for _, item := range s.piHUDFooterItems() {
		if item.kind == hudItemContextCapacity && strings.TrimSpace(item.value) != "" {
			return true
		}
	}
	return false
}

func (s *appState) piHUDContextLabel() string {
	return piHUDContextSummary(s.hud.stats, s.hud.contextWindowFallback, s.hud.autoCompact)
}

func (s *appState) piHUDTurn(c *ui.Context, message *chatMessage) {
	// The HUD renders before this turn's markdown, so it marks the message
	// whose output-file cards may open their preview by themselves.
	s.chatView.previewMessage = message
	items := s.piHUDTurnItems(message)
	if len(items) == 0 {
		return
	}
	p := themePaletteForAppearance(
		s.currentAppearancePreset(),
		s.effectiveDark(),
		s.highContrastActive(currentAppearanceHighContrast()),
		currentAppearanceReduceTransparency(),
	)
	t := c.Theme()
	label := s.piHUDTurnLabel(message)
	model := s.piHUDModelName()
	brand := modelBrand(s.piModelProvider, s.piModelID, model)
	logo := icon("pi")
	if brand != "" {
		logo = icon("brand-" + brand)
	}
	hud := ui.Row(c).Key("conversation-hud").Label(label).
		FillWidth().MinWidth(0).Shrink(0).MinHeight(20).Margin(-8, 0, 0, 0).
		Gap(6).AlignItems(ui.Center).Clip().
		Tooltip(s.piHUDTooltip()).Children(func() {
		ui.Icon(c, logo).Key("conversation-hud-model-logo").
			Label("conversation-hud-model-logo").Size(14, 14).
			Shrink(0).TextColor(p.text)
		for _, item := range items {
			switch item.kind {
			case hudItemModel:
				components.Text(c, item.value).FontSize(fontSmall).LineHeight(1.2).
					FontWeight(600).TextColor(p.text).SingleLine().
					Shrink(1).MinWidth(0).Ellipsis("…").Tooltip(item.value)
				modelReleaseBadgeNode(c, s.composerModelLabelBadge(
					s.piModelProvider, s.piModelID, model))
			case hudItemTurnTokens:
				components.Text(c, item.value).FontSize(fontSmall).LineHeight(1.2).
					FontWeight(500).FontFeatures("tnum").TextColor(p.muted).
					SingleLine().Shrink(0)
			case hudItemTPS:
				rate, _ := s.piHUDCurrentTPS()
				color, background, border := piTPSCapsuleStyle(t, p, rate)
				ui.Row(c).Key("conversation-hud-tps").Label(item.value).
					Height(20).Padding(0, 7).Radius(10).Shrink(0).
					Background(background).Border(v12BorderWidth, border).
					AlignItems(ui.Center).Children(func() {
					components.Text(c, item.value).FontSize(fontSmall).LineHeight(1).
						FontWeight(600).FontFeatures("tnum").TextColor(color)
				})
			}
		}
	})
	if s.jAgentPresetActive() {
		hud.Padding(4, 8)
		hud = styleRaisedSurface(hud, p, 8)
	}
}

func (s *appState) piHUDItemsRow(
	c *ui.Context,
	items []hudItem,
	label string,
	tooltip string,
) {
	if len(items) == 0 {
		return
	}
	t := c.Theme()
	left, right := splitHUDItems(items)
	ui.Row(c).Key("pi-hud").Label(label).FillWidth().MinWidth(0).Clip().
		AlignItems(ui.Center).Gap(12).Tooltip(tooltip).
		Children(func() {
			if len(left) > 0 {
				s.piHUDItemGroup(c, t, left, false)
			} else if len(right) > 0 {
				ui.Spacer(c).Grow(1)
			}
			if len(right) > 0 {
				s.piHUDItemGroup(c, t, right, true)
			}
		})
}

func splitHUDItems(items []hudItem) (left, right []hudItem) {
	for _, item := range items {
		if item.side == hudItemRight {
			right = append(right, item)
		} else {
			left = append(left, item)
		}
	}
	return left, right
}

func (s *appState) piHUDItemGroup(
	c *ui.Context,
	t *ui.Theme,
	items []hudItem,
	right bool,
) {
	group := ui.Row(c).MinWidth(0).Clip().AlignItems(ui.Center).Gap(12)
	if right {
		group.Key("pi-hud-right").Shrink(1)
	} else {
		group.Key("pi-hud-left").Grow(1)
	}
	group.Children(func() {
		for _, item := range items {
			row := ui.Row(c)
			if item.flexible {
				row.Shrink(1).MinWidth(0)
			} else {
				row.Shrink(0)
			}
			row.AlignItems(ui.Center).Gap(4).Children(func() {
				color := t.Text.Mix(t.TextMuted, .45)
				if item.kind == hudItemContextCapacity {
					if percent, ok := piContextPercent(s.hud.stats); ok {
						switch hudContextSeverity(percent, ok) {
						case 2:
							color = t.Danger
						case 1:
							color = t.Warning
						}
					}
				}
				switch item.tone {
				case "success":
					color = t.Success
				case "warning":
					color = t.Warning
				case "danger":
					color = t.Danger
				}
				if item.label != "" {
					label := ui.Text(c, item.label).FontSize(fontCaption).LineHeight(1.2).
						FontWeight(400).TextColor(t.TextMuted).SingleLine()
					if item.flexible {
						label.MinWidth(0).Ellipsis("…")
					}
				}
				value := ui.Text(c, item.value).FontSize(fontCaption).LineHeight(1.2).
					FontWeight(500).FontFeatures("tnum").TextColor(color).SingleLine()
				if item.flexible {
					value.Grow(1).MinWidth(0).Ellipsis("…")
				}
			})
		}
	})
}

func (s *appState) piHUDFooter(c *ui.Context) {
	items := s.piHUDFooterItems()
	s.piHUDItemsRow(c, items, piHUDItemsLabel(items), s.piHUDTooltip())
}

func (s *appState) piHUDTooltip() string {
	label := s.piHUDLabel()
	if rate, ok := piCacheHitRate(s.hud.stats); ok {
		label += "\n" + textArgs("hudCacheHitCumulative", map[string]any{
			"percent": fmt.Sprintf("%.1f", rate),
		})
	}
	if s.hud.stats != nil && (s.hud.stats.Tokens.CacheRead > 0 || s.hud.stats.Tokens.CacheWrite > 0) {
		label += "\n" + textArgs("hudCacheTokens", map[string]any{
			"read":  formatPiTokens(s.hud.stats.Tokens.CacheRead),
			"write": formatPiTokens(s.hud.stats.Tokens.CacheWrite),
		})
	}
	if speed, ok := s.piHUDAverageTokensPerSecond(); ok {
		label += "\n" + textArgs("hudAverageSpeedTooltip", map[string]any{
			"speed": fmt.Sprintf("%.1f", speed),
		})
	}
	if rate, ok := s.piHUDCurrentTPS(); ok {
		label += "\n" + textArgs("hudCurrentSpeedTooltip", map[string]any{
			"speed": fmt.Sprintf("%.1f", rate),
		})
	}
	return label
}
