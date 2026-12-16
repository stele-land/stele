package plan

import (
	"errors"
	"testing"

	"github.com/stele-land/stele/witness/chain"
)

const W = 300

var (
	hashA = [32]byte{1}
	hashB = [32]byte{2}
	zero  = [32]byte{}
)

func planner(schedule ...int64) *Planner {
	return &Planner{Window: W, PostSchedule: func(string) ([]int64, error) { return schedule, nil }}
}

func certified(c chain.Capture, window int64, status uint8, h [32]byte) chain.Capture {
	c.LastWindow, c.LastStatus, c.LastNormVersion, c.LastTextHash = window, status, "1", &h
	return c
}

func due(t *testing.T, p *Planner, c chain.Capture, now int64) int64 {
	t.Helper()
	k, ok, err := p.Due(c, now)
	if err != nil {
		t.Fatalf("Due(%d): %v", now, err)
	}
	if !ok {
		return 0
	}
	return k.Window
}

func TestFirstReceipt(t *testing.T) {
	p := planner()
	c := chain.Capture{ID: 1, Kind: "once", StartWindow: 6000}
	for now, want := range map[int64]int64{
		5999:                 0,
		6000:                 6000,
		6000 + 599:           6000,
		6000 + 600:           0,
		6000 + 3600:          9600,
		6000 + 3900:          9600,
		6000 + 23*3600:       6000 + 23*3600,
		6000 + 23*3600 + 599: 6000 + 23*3600,
		6000 + 24*3600:       0,
		6000 + 30*3600 + 100: 0,
	} {
		if got := due(t, p, c, now); got != want {
			t.Errorf("now %d: window %d, want %d", now, got, want)
		}
	}
	k, _, _ := p.Due(c, 6100)
	if d := p.Observed(k, k.Window, Available, "1", hashA); d != Submit {
		t.Fatalf("first observation: %v, want Submit", d)
	}
	if got := due(t, p, c, 6200); got != 0 {
		t.Errorf("window checked twice")
	}
	p.Forget(k)
	if got := due(t, p, c, 6200); got != 6000 {
		t.Errorf("after Forget: window %d, want 6000", got)
	}
	if got := due(t, p, certified(c, 6000, Available, hashA), 9700); got != 0 {
		t.Errorf("once capture checked again after its receipt")
	}
}

func TestWatchlistFirstReceiptHasNoDeadline(t *testing.T) {
	p := planner()
	c := chain.Capture{ID: 2, Kind: "page", EveryMinutes: 60, StartWindow: 6000}
	if got := due(t, p, c, 6000+30*3600+100); got != 6000+30*3600 {
		t.Errorf("page first receipt after a day: window %d, want %d", got, 6000+30*3600)
	}
}

func TestPageWindows(t *testing.T) {
	p := planner()
	c := certified(chain.Capture{ID: 2, Kind: "page", EveryMinutes: 60, StartWindow: 6000}, 6000, Available, hashA)
	if got := due(t, p, c, 7100); got != 0 {
		t.Errorf("before the next hour: window %d", got)
	}
	if got := due(t, p, c, 7300); got != 7200 {
		t.Errorf("window %d, want 7200", got)
	}
	bad := c
	bad.EveryMinutes = 7
	if _, _, err := p.Due(bad, 7300); err == nil {
		t.Error("everyMinutes not a multiple of the window accepted")
	}
}

func TestPostWindows(t *testing.T) {
	p := planner(9000, 30000, 90000)
	c := certified(chain.Capture{ID: 3, Kind: "post", StartWindow: 6000, URL: "https://x.com/a/status/1"}, 6000, Available, hashA)
	for now, want := range map[int64]int64{8999: 0, 9000: 9000, 9599: 9000, 9600: 0, 30100: 30000} {
		if got := due(t, p, c, now); got != want {
			t.Errorf("now %d: window %d, want %d", now, got, want)
		}
	}
	p.PostSchedule = func(string) ([]int64, error) { return nil, errors.New("bad url") }
	if _, _, err := p.Due(c, 9000); err == nil {
		t.Error("schedule error ignored")
	}
}

func TestSubmitOnlyOnChange(t *testing.T) {
	c := certified(chain.Capture{ID: 4, Kind: "page", EveryMinutes: 60}, 3600, Available, hashA)
	k := Check{Capture: c, Window: 7200}
	cases := []struct {
		name   string
		status uint8
		norm   string
		hash   [32]byte
		want   Decision
	}{
		{"same", Available, "1", hashA, Skip},
		{"modified", Available, "1", hashB, Submit},
		{"new normVersion", Available, "2", hashA, Submit},
		{"account unavailable", 3, "1", zero, Submit},
	}
	for _, tc := range cases {
		if got := planner().Observed(k, k.Window, tc.status, tc.norm, tc.hash); got != tc.want {
			t.Errorf("%s: %v, want %v", tc.name, got, tc.want)
		}
	}
}

func TestDeletionIsRechecked(t *testing.T) {
	p := planner(9000, 30000)
	c := certified(chain.Capture{ID: 5, Kind: "post", URL: "u"}, 6000, Available, hashA)

	k, _, _ := p.Due(c, 9000)
	if d := p.Observed(k, k.Window, Deleted, "1", zero); d != Recheck {
		t.Fatalf("first deletion: %v, want Recheck", d)
	}
	if got := due(t, p, c, 9300); got != 0 {
		t.Errorf("recheck before 600 s: window %d", got)
	}
	k, ok, _ := p.Due(c, 9600)
	if !ok || k.Window != 9600 {
		t.Fatalf("recheck: %+v %v, want window 9600", k, ok)
	}
	if d := p.Observed(k, k.Window, Deleted, "1", zero); d != Submit {
		t.Fatalf("confirmed deletion: %v, want Submit", d)
	}

	p = planner(9000, 30000)
	k, _, _ = p.Due(c, 9000)
	p.Observed(k, k.Window, Deleted, "1", zero)
	k, _, _ = p.Due(c, 9600)
	if d := p.Observed(k, k.Window, Available, "1", hashA); d != Skip {
		t.Errorf("post back at recheck: %v, want Skip", d)
	}
	if got := due(t, p, c, 9700); got != 0 {
		t.Errorf("deletion still pending after the post came back: window %d", got)
	}

	p = planner(9000, 30000)
	k, _, _ = p.Due(c, 9000)
	p.Observed(k, k.Window, Deleted, "1", zero)
	if got := due(t, p, c, 9600+2*W); got != 0 {
		t.Errorf("missed recheck: window %d, want none", got)
	}
	if got := due(t, p, c, 30000); got != 30000 {
		t.Errorf("after a missed recheck: window %d, want the next scheduled 30000", got)
	}

	already := certified(c, 9600, Deleted, zero)
	p = planner(9000, 30000)
	k, _, _ = p.Due(already, 30000)
	if d := p.Observed(k, k.Window, Deleted, "1", zero); d != Skip {
		t.Errorf("already certified deletion: %v, want Skip", d)
	}
}

func TestFailedConfirmationIsRetried(t *testing.T) {
	p := planner(9000, 30000)
	c := certified(chain.Capture{ID: 7, Kind: "post", URL: "u"}, 6000, Available, hashA)
	k, _, _ := p.Due(c, 9000)
	p.Observed(k, 9000, Deleted, "1", zero)
	k, _, _ = p.Due(c, 9600)
	if d := p.Observed(k, 9600, Deleted, "1", zero); d != Submit {
		t.Fatalf("confirmed deletion: %v, want Submit", d)
	}
	p.Forget(k)
	k, ok, _ := p.Due(c, 9601)
	if !ok || k.Window != 9600 {
		t.Fatalf("retry after a failed submission: %+v %v, want window 9600", k, ok)
	}
	if d := p.Observed(k, 9601, Deleted, "1", zero); d != Submit {
		t.Fatalf("retried confirmation: %v, want Submit", d)
	}
	if got := due(t, p, c, 9700); got != 0 {
		t.Errorf("submitted confirmation checked again: window %d", got)
	}
	if got := due(t, p, certified(c, 9600, Deleted, zero), 9700); got != 0 {
		t.Errorf("certified deletion checked again: window %d", got)
	}
}

func TestConfirmationWaits600Seconds(t *testing.T) {
	p := planner(9000, 30000)
	c := certified(chain.Capture{ID: 8, Kind: "post", URL: "u"}, 6000, Available, hashA)
	k, ok, _ := p.Due(c, 9599)
	if !ok || k.Window != 9000 {
		t.Fatalf("late first check: %+v %v, want window 9000", k, ok)
	}
	p.Observed(k, 9599, Deleted, "1", zero)
	for _, now := range []int64{9600, 10198} {
		if got := due(t, p, c, now); got != 0 {
			t.Errorf("now %d: window %d, want none before 600 s", now, got)
		}
	}
	early := Check{Capture: c, Window: 9600}
	if d := p.Observed(early, 10000, Deleted, "1", zero); d != Recheck {
		t.Errorf("confirmation observed after 401 s: %v, want Recheck", d)
	}
	k, ok, _ = p.Due(c, 10199)
	if !ok || k.Window != 9600 {
		t.Fatalf("now 10199: %+v %v, want window 9600", k, ok)
	}
	if d := p.Observed(k, 10199, Deleted, "1", zero); d != Submit {
		t.Errorf("confirmation after 600 s: %v, want Submit", d)
	}

	p = planner(9000, 30000)
	k, _, _ = p.Due(c, 9599)
	p.Observed(k, 9599, Deleted, "1", zero)
	if got := due(t, p, c, 10200); got != 0 {
		t.Errorf("confirming window closed: window %d", got)
	}
}

func TestUnknownKind(t *testing.T) {
	c := certified(chain.Capture{ID: 6, Kind: "daily"}, 6000, Available, hashA)
	if _, _, err := planner().Due(c, 9000); err == nil {
		t.Error("unknown kind accepted")
	}
}
