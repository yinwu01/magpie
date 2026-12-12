package gui

import (
	"context"
	"crypto/sha256"
	"maps"
	"os"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/yetone/magpie/internal/beat"
	"github.com/yetone/magpie/internal/filememo"
	"github.com/yetone/magpie/internal/lastgood"
	"github.com/yetone/magpie/internal/settings"
)

// settingsFollowUps is what the running app does when settings change from
// cur to in, beyond reading the file: the page's fonts, the Dock, the menu
// bar, alerts, the tray menu's language and the update check. The window's
// save runs it, and so does a change made outside the window (`magpie
// settings set`, another magpie, an edit by hand), which followSettings
// notices (#4752).
func settingsFollowUps(in, cur settings.Settings) {
	if onFonts != nil && (!sameFont(in.UIFont, cur.UIFont) || !sameFont(in.CodeFont, cur.CodeFont) || in.FallbackFont != cur.FallbackFont) {
		onFonts()
	}
	if (in.Dock != cur.Dock || in.DockWindow != cur.DockWindow || in.DockNever != cur.DockNever) && onDock != nil {
		onDock(in)
	}
	// the cards the menu bar shows, any of them (TrayUsage is only the first),
	// how often, with their logos or not (Claude's or Anthropic's), beside the bird or not, as
	// Windows' icon or not, and
	// with their Pace numbers or not, with magpie's totals' cost or not,
	// which of each subscription's windows, and the language the tooltip
	// is in (yi_time), and the currency its totals' cost is in
	if (!slices.Equal(settings.Load().TrayUsages, cur.TrayUsages) || in.TrayUsageEvery != cur.TrayUsageEvery ||
		in.TrayNoLogos != cur.TrayNoLogos || in.TrayAnthropicMark != cur.TrayAnthropicMark || in.TrayNoBird != cur.TrayNoBird || in.TrayNoNumber != cur.TrayNoNumber || in.TrayPace != cur.TrayPace ||
		in.TrayNoCost != cur.TrayNoCost || !maps.EqualFunc(in.TrayWindows, cur.TrayWindows, slices.Equal) || in.Lang != cur.Lang || in.ChineseUnits != cur.ChineseUnits ||
		in.TrayCostIn() != cur.TrayCostIn()) && onTrayUsage != nil {
		onTrayUsage()
	}
	// an alert turned on or moved is looked at now, the Mac asked for its
	// leave to notify as it is turned on (#368)
	if (in.UsageAlert != cur.UsageAlert || in.BalanceAlert != cur.BalanceAlert || in.ResetReminder != cur.ResetReminder || in.TurnDoneAlert != cur.TurnDoneAlert || in.MaskAlert != cur.MaskAlert) &&
		(in.UsageAlert > 0 || in.BalanceAlert > 0 || in.ResetReminder > 0 || in.TurnDoneAlert > 0 || in.MaskAlert) && onAlerts != nil {
		onAlerts()
	}
	// the tray menu follows the page's language (#301)
	if in.Lang != cur.Lang && onLang != nil {
		onLang()
	}
	// an update check that failed, without the proxy set just now, is
	// tried again through it, not in six hours (#294), and marked so
	// before this answers: the page stops asking on the old error
	if strings.TrimSpace(in.Proxy) != strings.TrimSpace(cur.Proxy) && updates.json().State == "error" && updates.beginAsked() {
		go updates.run()
	}
	// another update channel: the feed is asked again on it, so the
	// version row and the header's Update follow (a download from
	// every version is dropped on Stable, run), unless automatic
	// updates are off and nothing was found
	if in.UpdateChannel != cur.UpdateChannel && (!in.NoAutoUpdate || updates.json().Latest != "") && updates.beginAsked() {
		go updates.run()
	}
}

// followed is the settings.json the app last ran settingsFollowUps for:
// its bytes' sum and what they read as. Held across the window's save
// too, so a change is followed once, by whichever side saw it first.
var followed struct {
	sync.Mutex
	sum [sha256.Size]byte
	s   settings.Settings
	ok  bool // set once a first look or a save gave it
	on  bool // a followSettings loop is running: only then is a change made outside followed
}

// settingsNow is settings.json as it is now, and false while it is there
// but not one whole JSON value (caught mid-write: an editor or
// os.WriteFile truncates it first) or can't be read: such a read says
// nothing about what changed (#9094). No file is the defaults.
func settingsNow() ([sha256.Size]byte, settings.Settings, bool) {
	b, err := os.ReadFile(settings.Path())
	if os.IsNotExist(err) {
		return sha256.Sum256(nil), settings.Load(), true
	}
	if err != nil || !lastgood.JSON(b) {
		return [sha256.Size]byte{}, settings.Settings{}, false
	}
	s, err := settings.Parse(b)
	if err != nil {
		return [sha256.Size]byte{}, settings.Settings{}, false
	}
	return sha256.Sum256(b), s, true
}

// noteFollowedLocked takes settings.json as it is now for what the app
// has followed. followed is held.
func noteFollowedLocked() {
	if sum, s, ok := settingsNow(); ok {
		followed.sum, followed.s, followed.ok = sum, s, true
	}
}

// followedChangeLocked notes a change of settings.json since the last
// look and returns it (now, was), true when its follow-ups are to run;
// the caller runs them once followed is let go, since onLang waits on
// the main thread. The first look only takes the file as it is, and
// with no loop running (a test's handler, before the app has started
// it) nothing is followed from outside. followed is held.
func followedChangeLocked() (now, was settings.Settings, changed bool) {
	sum, s, ok := settingsNow()
	if !ok || (followed.ok && sum == followed.sum) {
		return now, was, false
	}
	was, had := followed.s, followed.ok && followed.on
	followed.sum, followed.s, followed.ok = sum, s, true
	return s, was, had
}

// followSettings has a change of settings.json made outside the window
// reach the running app as the window's save does: the gateway reads the
// file as it changes, but the follow-ups (settingsFollowUps) ran only
// from the window's save, so fonts, the Dock, the menu bar, alerts and
// the tray menu's language waited for the app's next start (#4752). It
// looks when a write is seen (filememo.Written) and every so often
// (every) for one it missed, until ctx ends. It takes the file as it is
// before returning the loop, so a change made before the loop runs is
// still seen.
func followSettings(ctx context.Context, every func() time.Duration) func() {
	followed.Lock()
	followed.on = true
	followedChangeLocked()
	followed.Unlock()
	return func() {
		defer func() {
			followed.Lock()
			followed.on = false
			followed.Unlock()
		}()
		written := filememo.Written()
		for {
			select {
			case <-ctx.Done():
				return
			case <-beat.Next(every()):
			case <-written:
			}
			// subscribed before the look, so a write during it wakes it again
			written = filememo.Written()
			followed.Lock()
			now, was, changed := followedChangeLocked()
			followed.Unlock()
			if changed {
				settingsFollowUps(now, was)
			}
		}
	}
}
