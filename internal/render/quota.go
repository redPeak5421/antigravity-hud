package render

import (
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/redpeak5421/antigravity-hud/internal/core"
	"github.com/redpeak5421/antigravity-hud/internal/width"
)

const (
	fiveHourWindowSec int64 = 5 * 3600
	dayWindowSec      int64 = 24 * 3600
	weekWindowSec     int64 = 7 * 24 * 3600
)

// QuotaWindow holds normalized telemetry for a single quota time window (`5h`, `week`,
// or a dedicated model sub-bucket).
type QuotaWindow struct {
	Key        string  // Raw bucket key from StatusLineData.Quota
	Label      string  // Short label: "5h", "week", or humanized extra bucket name
	Pct        float64 // Remaining percentage clamped to [0, 100]
	ResetSec   int64   // Remaining seconds until reset (0 when unknown or unused-full)
	WindowSec  int64   // Nominal rolling window length in seconds
	UnusedFull bool    // True when Pct >= 99.95 && ResetSec <= 0
	PaceSafe   bool    // True when remaining fraction keeps pace with remaining reset window
}

// QuotaGroup represents a model-family quota pool (e.g. Gemini or Claude & GPT).
type QuotaGroup struct {
	ID           string        // "gemini" | "3p"
	ShortLabel   string        // "Gem" | "C/G"
	Title        string        // "GEMINI MODELS" | "CLAUDE & GPT MODELS"
	ModelsDesc   string        // Model family description shown in DrawerQuota / Dashboard
	Active       bool          // True for the currently selected model's group
	FiveHour     *QuotaWindow  // Rolling 5h window (nil if unsupported/disabled on plan)
	Weekly       *QuotaWindow  // Rolling weekly window (nil if unsupported/disabled on plan)
	ExtraBuckets []QuotaWindow // Dedicated model sub-buckets or unrecognized extra buckets
}

// HasData reports whether the group has at least one non-disabled active window or bucket.
func (g QuotaGroup) HasData() bool {
	return g.FiveHour != nil || g.Weekly != nil || len(g.ExtraBuckets) > 0
}

// BindingWindow returns the most constrained (lowest remaining %) window in the group.
func (g QuotaGroup) BindingWindow() *QuotaWindow {
	var best *QuotaWindow
	consider := func(w *QuotaWindow) {
		if w == nil {
			return
		}
		if best == nil || w.Pct < best.Pct {
			best = w
		}
	}
	consider(g.FiveHour)
	consider(g.Weekly)
	for i := range g.ExtraBuckets {
		consider(&g.ExtraBuckets[i])
	}
	return best
}

// QuotaAnalysis is the single source of truth for plan-aware, model-group-aware quota
// telemetry shared by the inline HUD bar, DrawerQuota, Dock fallback, and Dashboard Tab 2.
type QuotaAnalysis struct {
	PlanLabel        string       // Short badge: "Ultra", "Pro", "Plus", "Free", or trimmed <=12 chars
	RawPlanTier      string       // Original trimmed StatusLineData.PlanTier
	ActiveGroupKey   string       // "gemini" | "3p"
	Groups           []QuotaGroup // Ordered: active model group FIRST, secondary only if non-empty
	CreditsRemaining *int64       // Non-nil when a credits/overage amount bucket exists
	BankedResets     int          // StatusLineData.BankedResets.TotalRemaining
	BankedClaimable  int          // StatusLineData.BankedResets.ClaimableCount
}

// HasData reports whether any quota group or credit balance is available.
func (qa QuotaAnalysis) HasData() bool {
	return len(qa.Groups) > 0 || qa.CreditsRemaining != nil
}

// SummaryText builds a concise plain-text summary suitable for clipboard copy and tooltips.
func (qa QuotaAnalysis) SummaryText() string {
	var parts []string
	if qa.RawPlanTier != "" {
		parts = append(parts, qa.RawPlanTier)
	}
	for _, g := range qa.Groups {
		var wParts []string
		if g.FiveHour != nil {
			wParts = append(wParts, fmt.Sprintf("5h:%.2f%%", g.FiveHour.Pct))
		}
		if g.Weekly != nil {
			wParts = append(wParts, fmt.Sprintf("week:%.2f%%", g.Weekly.Pct))
		}
		for _, ex := range g.ExtraBuckets {
			wParts = append(wParts, fmt.Sprintf("%s:%.2f%%", ex.Label, ex.Pct))
		}
		if len(wParts) > 0 {
			parts = append(parts, g.ShortLabel+" "+strings.Join(wParts, " "))
		}
	}
	if qa.CreditsRemaining != nil {
		parts = append(parts, fmt.Sprintf("Credits:%d", *qa.CreditsRemaining))
	}
	if qa.BankedResets > 0 {
		parts = append(parts, fmt.Sprintf("BankedResets:%d", qa.BankedResets))
	}
	if len(parts) == 0 {
		return "No quota telemetry"
	}
	return strings.Join(parts, " | ")
}

// AnalyzeQuota classifies all non-disabled quota buckets in status into plan-aware,
// model-group-aware multi-window (`5h` + `week`) quota pools ordered with the active
// model family first.
func AnalyzeQuota(status *core.StatusLineData, now time.Time) QuotaAnalysis {
	if now.IsZero() {
		now = time.Now()
	}
	qa := QuotaAnalysis{
		ActiveGroupKey: "gemini",
	}
	if status == nil {
		return qa
	}

	qa.RawPlanTier = strings.TrimSpace(status.PlanTier)
	qa.PlanLabel = shortenPlanLabel(qa.RawPlanTier)
	qa.ActiveGroupKey = detectActiveModelGroup(status.Model)

	if status.BankedResets != nil {
		qa.BankedResets = status.BankedResets.TotalRemaining
		qa.BankedClaimable = status.BankedResets.ClaimableCount
	}

	if len(status.Quota) == 0 {
		return qa
	}

	keys := make([]string, 0, len(status.Quota))
	for k := range status.Quota {
		keys = append(keys, k)
	}
	sort.Strings(keys)

	geminiGrp := QuotaGroup{
		ID:         "gemini",
		ShortLabel: "Gem",
		Title:      "GEMINI MODELS",
		ModelsDesc: "Gemini 4 Neon, Carbon, Hydrogen, Orchestrator",
	}
	tpGrp := QuotaGroup{
		ID:         "3p",
		ShortLabel: "C/G",
		Title:      "CLAUDE & GPT MODELS",
		ModelsDesc: "Claude Opus, Claude Sonnet, GPT",
	}

	type rawEntry struct {
		key      string
		lowerKey string
		bucket   core.StatusLineQuotaBucket
		pct      float64
		resetSec int64
	}
	var fracEntries []rawEntry

	for _, k := range keys {
		b := status.Quota[k]
		if b.Disabled {
			continue
		}
		lk := strings.ToLower(strings.TrimSpace(k))

		isCreditKey := strings.Contains(lk, "credit") || strings.Contains(lk, "overage")
		if b.RemainingAmount != nil && (b.RemainingFraction == nil || isCreditKey) {
			val := *b.RemainingAmount
			qa.CreditsRemaining = &val
			if b.RemainingFraction == nil {
				continue
			}
		}
		if b.RemainingFraction == nil {
			continue
		}

		pct := clampPct(float64(*b.RemainingFraction) * 100.0)
		var resetSec int64
		if b.ResetInSeconds != nil && *b.ResetInSeconds > 0 {
			resetSec = *b.ResetInSeconds
		} else if b.ResetTime != nil && b.ResetTime.After(now) {
			resetSec = int64(b.ResetTime.Sub(now).Seconds())
		}
		fracEntries = append(fracEntries, rawEntry{
			key:      k,
			lowerKey: lk,
			bucket:   b,
			pct:      pct,
			resetSec: resetSec,
		})
	}

	placed := make([]bool, len(fracEntries))

	// Pass 1: Assign primary canonical group keys (e.g. gemini-5h, gemini-weekly, 3p-5h, 3p-weekly)
	// before inspecting dedicated sub-buckets so keys like `gemini-argon-weekly` never shadow `gemini-weekly`.
	for i, e := range fracEntries {
		lk := e.lowerKey
		switch {
		case isGeminiGroupKey(lk) && !isDedicatedGeminiSubBucket(lk):
			if isFiveHourKey(lk) {
				if geminiGrp.FiveHour == nil || lk == "gemini-5h" {
					w := makeQuotaWindow(e.key, "5h", e.pct, e.resetSec, fiveHourWindowSec)
					geminiGrp.FiveHour = &w
					placed[i] = true
				}
			} else if isWeeklyKey(lk) {
				if geminiGrp.Weekly == nil || lk == "gemini-weekly" || lk == "gemini-week" || lk == "gemini-7d" {
					w := makeQuotaWindow(e.key, "week", e.pct, e.resetSec, weekWindowSec)
					geminiGrp.Weekly = &w
					placed[i] = true
				}
			}

		case is3pGroupKey(lk):
			if isFiveHourKey(lk) {
				if tpGrp.FiveHour == nil || lk == "3p-5h" {
					w := makeQuotaWindow(e.key, "5h", e.pct, e.resetSec, fiveHourWindowSec)
					tpGrp.FiveHour = &w
					placed[i] = true
				}
			} else if isWeeklyKey(lk) {
				if tpGrp.Weekly == nil || lk == "3p-weekly" || lk == "3p-week" || lk == "3p-7d" {
					w := makeQuotaWindow(e.key, "week", e.pct, e.resetSec, weekWindowSec)
					tpGrp.Weekly = &w
					placed[i] = true
				}
			}
		}
	}

	// Pass 2: Classify dedicated sub-buckets, non-explicitly-windowed group keys, and unknown future keys.
	activePtr := &geminiGrp
	if qa.ActiveGroupKey == "3p" {
		activePtr = &tpGrp
	}
	for i, e := range fracEntries {
		if placed[i] {
			continue
		}
		lk := e.lowerKey
		switch {
		case isGeminiGroupKey(lk):
			if isDedicatedGeminiSubBucket(lk) {
				// Dedicated model sub-buckets (e.g. gemini-argon-*) stay in ExtraBuckets
				// unless no primary weekly exists and the sub-bucket carries a weekly window.
				if geminiGrp.Weekly == nil && isWeeklyKey(lk) {
					w := makeQuotaWindow(e.key, "week", e.pct, e.resetSec, weekWindowSec)
					geminiGrp.Weekly = &w
				} else {
					w := makeExtraQuotaWindow(e.key, e.pct, e.resetSec)
					geminiGrp.ExtraBuckets = append(geminiGrp.ExtraBuckets, w)
				}
			} else {
				assignByKeyOrReset(&geminiGrp, e.key, lk, e.pct, e.resetSec)
			}

		case is3pGroupKey(lk):
			assignByKeyOrReset(&tpGrp, e.key, lk, e.pct, e.resetSec)

		default:
			assignByKeyOrReset(activePtr, e.key, lk, e.pct, e.resetSec)
		}
	}

	// Apply agy's zeroFiveHourWhenWeeklyEmpty rule per group:
	// when the weekly pool is exhausted (<= 0%), 5h effective availability is also 0%.
	applyZeroFiveHourWhenWeeklyEmpty(&geminiGrp)
	applyZeroFiveHourWhenWeeklyEmpty(&tpGrp)

	// Order Groups: active model group FIRST, secondary ONLY if it has active non-disabled windows/buckets.
	if qa.ActiveGroupKey == "3p" {
		tpGrp.Active = true
		if tpGrp.HasData() {
			qa.Groups = append(qa.Groups, tpGrp)
		}
		if geminiGrp.HasData() {
			qa.Groups = append(qa.Groups, geminiGrp)
		}
	} else {
		geminiGrp.Active = true
		if geminiGrp.HasData() {
			qa.Groups = append(qa.Groups, geminiGrp)
		}
		if tpGrp.HasData() {
			qa.Groups = append(qa.Groups, tpGrp)
		}
	}

	return qa
}

func shortenPlanLabel(raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return ""
	}
	l := strings.ToLower(raw)
	switch {
	case strings.Contains(l, "ultra"):
		return "Ultra"
	case strings.Contains(l, "pro"):
		return "Pro"
	case strings.Contains(l, "plus"):
		return "Plus"
	case strings.Contains(l, "free"):
		return "Free"
	default:
		return width.Truncate(raw, 12, "…")
	}
}

func detectActiveModelGroup(m *core.StatusLineModelInfo) string {
	if m == nil {
		return "gemini"
	}
	combined := strings.ToLower(strings.TrimSpace(m.ID) + " " + strings.TrimSpace(m.DisplayName))
	for _, needle := range []string{
		"claude", "sonnet", "opus", "haiku", "gpt", "openai", "anthropic", "3p", "o1-", "o3-", "o4-",
	} {
		if strings.Contains(combined, needle) {
			return "3p"
		}
	}
	return "gemini"
}

func isGeminiGroupKey(lk string) bool {
	if strings.HasPrefix(lk, "gemini") {
		return true
	}
	return isDedicatedGeminiSubBucket(lk)
}

func isDedicatedGeminiSubBucket(lk string) bool {
	for _, sub := range []string{"neon", "carbon", "hydrogen", "argon", "orchestrator"} {
		if strings.Contains(lk, sub) {
			return true
		}
	}
	return false
}

func is3pGroupKey(lk string) bool {
	if strings.HasPrefix(lk, "3p") {
		return true
	}
	for _, sub := range []string{"claude", "gpt", "third"} {
		if strings.Contains(lk, sub) {
			return true
		}
	}
	return false
}

func isFiveHourKey(lk string) bool {
	return lk == "gemini-5h" || lk == "3p-5h" ||
		strings.Contains(lk, "5h") || strings.Contains(lk, "five") || strings.Contains(lk, "hourly")
}

func isWeeklyKey(lk string) bool {
	return lk == "gemini-weekly" || lk == "gemini-week" || lk == "gemini-7d" ||
		lk == "3p-weekly" || lk == "3p-week" || lk == "3p-7d" ||
		strings.Contains(lk, "week") || strings.Contains(lk, "7d")
}

func assignByKeyOrReset(grp *QuotaGroup, rawKey, lk string, pct float64, resetSec int64) {
	switch {
	case isFiveHourKey(lk) || (!isWeeklyKey(lk) && resetSec > 0 && resetSec <= 6*3600):
		if grp.FiveHour == nil {
			w := makeQuotaWindow(rawKey, "5h", pct, resetSec, fiveHourWindowSec)
			grp.FiveHour = &w
			return
		}
	case isWeeklyKey(lk) || resetSec > dayWindowSec:
		if grp.Weekly == nil {
			w := makeQuotaWindow(rawKey, "week", pct, resetSec, weekWindowSec)
			grp.Weekly = &w
			return
		}
	}
	grp.ExtraBuckets = append(grp.ExtraBuckets, makeExtraQuotaWindow(rawKey, pct, resetSec))
}

func makeQuotaWindow(key, label string, pct float64, resetSec, windowSec int64) QuotaWindow {
	pct = clampPct(pct)
	unused := pct >= 99.95 && resetSec <= 0
	return QuotaWindow{
		Key:        key,
		Label:      label,
		Pct:        pct,
		ResetSec:   resetSec,
		WindowSec:  windowSec,
		UnusedFull: unused,
		PaceSafe:   computeWindowPaceSafe(pct/100.0, resetSec, windowSec),
	}
}

func makeExtraQuotaWindow(key string, pct float64, resetSec int64) QuotaWindow {
	lk := strings.ToLower(strings.TrimSpace(key))
	winSec := fiveHourWindowSec
	switch {
	case isWeeklyKey(lk) || resetSec > dayWindowSec:
		winSec = weekWindowSec
	case !isFiveHourKey(lk) && resetSec > fiveHourWindowSec:
		winSec = dayWindowSec
	}
	return makeQuotaWindow(key, humanizeBucketLabel(key), pct, resetSec, winSec)
}

func humanizeBucketLabel(key string) string {
	clean := strings.TrimSpace(key)
	clean = strings.TrimPrefix(clean, "gemini-")
	clean = strings.TrimPrefix(clean, "3p-")
	if clean == "" {
		clean = key
	}
	return width.Truncate(clean, 14, "…")
}

func applyZeroFiveHourWhenWeeklyEmpty(g *QuotaGroup) {
	if g.Weekly != nil && g.FiveHour != nil && g.Weekly.Pct <= 0.0 {
		g.FiveHour.Pct = 0.0
		g.FiveHour.UnusedFull = false
		g.FiveHour.PaceSafe = computeWindowPaceSafe(0.0, g.FiveHour.ResetSec, g.FiveHour.WindowSec)
	}
}

func computeWindowPaceSafe(remFrac float64, resetSec, windowSec int64) bool {
	if resetSec <= 0 {
		return remFrac >= 0.35
	}
	if windowSec <= 0 {
		windowSec = fiveHourWindowSec
	}
	timeRemFrac := float64(resetSec) / float64(windowSec)
	return remFrac+0.05 >= timeRemFrac
}

func clampPct(p float64) float64 {
	if p < 0 {
		return 0
	}
	if p > 100 {
		return 100
	}
	return p
}

// formatQuotaPctInline formats a remaining percentage cleanly for inline HUD pills.
func formatQuotaPctInline(pct float64, precise bool) string {
	if pct >= 99.95 {
		return "100%"
	}
	if pct <= 0.04 {
		return "0%"
	}
	if precise {
		return strings.TrimSuffix(fmt.Sprintf("%.1f", pct), ".0") + "%"
	}
	return fmt.Sprintf("%.0f%%", pct)
}
