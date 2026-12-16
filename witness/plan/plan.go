// Package plan decides which captures a witness checks, in which window, and
// whether what it saw must be submitted. Every rule depends only on the
// capture as read from the realm, so all witnesses pick the same windowStart.
package plan

import (
	"fmt"

	"github.com/stele-land/stele/witness/chain"
)

// Status values signed in receipts (docs/CONTRACT.md).
const (
	Available uint8 = 1
	Deleted   uint8 = 2
)

const (
	retryEvery      = 3600
	deletionRecheck = 600
	// captureDeadline is how long after startWindow the realm accepts the
	// first receipt of a once capture.
	captureDeadline = 24 * 3600
)

// Planner keeps what this witness already checked. It is not shared: a
// restarted witness only checks the current windows again.
type Planner struct {
	// Window is the capture window of the realm, in seconds.
	Window int64
	// PostSchedule returns the check windows of an X post after its first
	// receipt (xpost.Schedule).
	PostSchedule func(url string) ([]int64, error)

	checked  map[uint64]int64
	deletion map[uint64]pending
}

// pending is a deletion seen once and waiting for its confirmation.
type pending struct {
	window int64 // window of the first observation
	seenAt int64 // time of the first observation
}

type Check struct {
	Capture chain.Capture
	Window  int64
}

// Due returns the check to run now for c, if any.
func (p *Planner) Due(c chain.Capture, now int64) (Check, bool, error) {
	if d, ok := p.deletion[c.ID]; ok {
		confirm := d.window + deletionRecheck
		switch {
		case p.checked[c.ID] >= confirm || c.LastWindow >= confirm:
			delete(p.deletion, c.ID)
		case now < max(confirm, d.seenAt+deletionRecheck):
			return Check{}, false, nil
		case p.open(confirm, now):
			return Check{Capture: c, Window: confirm}, true, nil
		default:
			delete(p.deletion, c.ID)
		}
	}
	w, err := p.window(c, now)
	if err != nil || w == 0 || !p.open(w, now) || w <= c.LastWindow || w <= p.checked[c.ID] {
		return Check{}, false, err
	}
	return Check{Capture: c, Window: w}, true, nil
}

// window returns the latest check window of c that started at or before now,
// or 0 if there is none.
func (p *Planner) window(c chain.Capture, now int64) (int64, error) {
	if c.LastWindow == 0 {
		if now < c.StartWindow {
			return 0, nil
		}
		w := c.StartWindow + (now-c.StartWindow)/retryEvery*retryEvery
		if c.Kind == "once" && w >= c.StartWindow+captureDeadline {
			return 0, nil
		}
		return w, nil
	}
	switch c.Kind {
	case "once":
		return 0, nil
	case "page":
		every := int64(c.EveryMinutes) * 60
		if every <= 0 || every%p.Window != 0 {
			return 0, fmt.Errorf("capture %d: everyMinutes %d is not a multiple of the window", c.ID, c.EveryMinutes)
		}
		return now / every * every, nil
	case "post":
		windows, err := p.PostSchedule(c.URL)
		if err != nil {
			return 0, fmt.Errorf("capture %d: %w", c.ID, err)
		}
		var latest int64
		for _, w := range windows {
			if w <= now && w > latest {
				latest = w
			}
		}
		return latest, nil
	}
	return 0, fmt.Errorf("capture %d: unknown kind %q", c.ID, c.Kind)
}

// open reports whether a receipt for window w is still accepted: the realm
// takes it until one window after w ends.
func (p *Planner) open(w, now int64) bool {
	return w <= now && now < w+2*p.Window
}

// Decision is what to do with an observation.
type Decision int

const (
	Skip Decision = iota
	Submit
	Recheck
)

// Observed records the observation of check k, made at time at, and says
// what to do with it. A deletion is checked again in the window 600 s later,
// at least 600 s after the first observation, then submitted with that window.
// The pending deletion is kept until its window is certified or closed, so a
// failed submission can be retried after Forget.
func (p *Planner) Observed(k Check, at int64, status uint8, normVersion string, textHash [32]byte) Decision {
	if p.checked == nil {
		p.checked = map[uint64]int64{}
		p.deletion = map[uint64]pending{}
	}
	id := k.Capture.ID
	first, isPending := p.deletion[id]
	if status == Deleted {
		if !changed(k.Capture, status, normVersion, textHash) {
			p.checked[id] = k.Window
			delete(p.deletion, id)
			return Skip
		}
		if isPending && k.Window == first.window+deletionRecheck {
			if at < first.seenAt+deletionRecheck {
				return Recheck
			}
			p.checked[id] = k.Window
			return Submit
		}
		p.checked[id] = k.Window
		p.deletion[id] = pending{window: k.Window, seenAt: at}
		return Recheck
	}
	p.checked[id] = k.Window
	delete(p.deletion, id)
	if changed(k.Capture, status, normVersion, textHash) {
		return Submit
	}
	return Skip
}

func changed(c chain.Capture, status uint8, normVersion string, textHash [32]byte) bool {
	return c.LastWindow == 0 ||
		status != c.LastStatus ||
		normVersion != c.LastNormVersion ||
		c.LastTextHash == nil || textHash != *c.LastTextHash
}

// Forget undoes Observed for check k when its submission failed, so the same
// window is checked again while it is open.
func (p *Planner) Forget(k Check) {
	if p.checked[k.Capture.ID] == k.Window {
		delete(p.checked, k.Capture.ID)
	}
}
