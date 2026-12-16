package daemon

import (
	"context"
	"errors"
	"maps"
	"sync"
	"testing"
	"time"

	"github.com/zhhc99/manax/internal/config"
	"github.com/zhhc99/manax/internal/core"
	"github.com/zhhc99/manax/internal/ipc"
)

type fakeController struct {
	controller
	group    core.Proxy
	selected string
	probe    func(string) bool
}

func (f *fakeController) Proxies() (map[string]core.Proxy, error) {
	return map[string]core.Proxy{core.NodeGroupName: f.group}, nil
}
func (f *fakeController) Select(group, node string) error {
	if group != core.NodeGroupName {
		return errors.New("unexpected group")
	}
	f.selected = node
	return nil
}
func (f *fakeController) Delay(name string, _ int, _ string) (int, error) {
	if f.probe(name) {
		return 100, nil
	}
	return 0, errors.New("timeout")
}

func testDaemon(t *testing.T) (*Daemon, *fakeController) {
	d := New()
	d.workDir = t.TempDir()
	f := &fakeController{group: core.Proxy{Now: "US1", All: []string{"US1", "US2", "JP1", "REJECT"}}}
	d.api = f
	return d, f
}

func TestAuto(t *testing.T) {
	for _, tt := range []struct {
		name      string
		recovered int
		backup    bool
		want      map[string]int
		selected  string
		result    checkResult
	}{
		{"healthy", 1, true, map[string]int{"US1": 1}, "", healthy},
		{"transient", 2, true, map[string]int{"US1": 2}, "", healthy},
		{"switch", 0, true, map[string]int{"US1": 2, "US2": 1}, "US2", healthy},
		{"all down", 0, false, map[string]int{"US1": 2, "US2": 1}, "", exhausted},
		{"backoff", 0, true, map[string]int{"US1": 2}, "", skipped},
	} {
		t.Run(tt.name, func(t *testing.T) {
			d, f := testDaemon(t)
			seen := map[string]int{}
			var mu sync.Mutex
			f.probe = func(n string) bool {
				mu.Lock()
				defer mu.Unlock()
				seen[n]++
				return n == "US1" && seen[n] == tt.recovered || n == "US2" && tt.backup || n == "JP1"
			}
			var retry time.Time
			if tt.name == "backoff" {
				retry = time.Now().Add(time.Minute)
			}
			result := d.checkAuto(t.Context(), "US", retry)
			mu.Lock()
			defer mu.Unlock()
			if result != tt.result || f.selected != tt.selected || !maps.Equal(seen, tt.want) {
				t.Fatalf("result=%d selected=%q probes=%v", result, f.selected, seen)
			}
		})
	}
}

func TestRestoreSelection(t *testing.T) {
	d, f := testDaemon(t)
	for _, tt := range []struct {
		choice config.Selection
		want   string
	}{
		{config.Selection{Node: "JP1"}, "JP1"},
		{config.Selection{Node: "gone"}, "REJECT"},
		{config.Selection{Node: "US2", Auto: true, Region: "US"}, "US1"},
		{config.Selection{Node: "gone", Auto: true, Region: "JP"}, "JP1"},
		{config.Selection{Node: "gone", Auto: true, Region: "SG"}, "REJECT"},
	} {
		if err := d.restoreSelection(tt.choice); err != nil || f.selected != tt.want {
			t.Fatalf("restore %+v: %q, %v", tt.choice, f.selected, err)
		}
	}
}

func TestCancelInFlightSwitch(t *testing.T) {
	for _, action := range []string{"manual", "stop"} {
		t.Run(action, func(t *testing.T) {
			d, f := testDaemon(t)
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			d.cancelAuto = cancel
			ready, release := make(chan struct{}), make(chan struct{})
			f.probe = func(n string) bool {
				if n == "US1" {
					return false
				}
				close(ready)
				<-release
				return true
			}
			done := make(chan struct{})
			go func() { d.checkAuto(ctx, "US", time.Time{}); close(done) }()
			select {
			case <-ready:
			case <-time.After(time.Second):
				t.Fatal("probe did not start")
			}
			var resp ipc.SimpleResponse
			want := ""
			if action == "manual" {
				want = "JP1"
				resp = d.HandleSelect(ipc.SelectRequest{Selection: config.Selection{Node: want}})
			} else {
				resp = d.HandleStop(ipc.StopRequest{})
			}
			close(release)
			<-done
			if resp.Err != "" || ctx.Err() == nil || f.selected != want || d.cancelAuto != nil {
				t.Fatalf("selected=%q err=%q", f.selected, resp.Err)
			}
			if r := d.HandleSelect(ipc.SelectRequest{Selection: config.Selection{Node: "US1"}}); r.Err == "" {
				t.Fatal("accepted stale selection")
			}
		})
	}
}

func TestFreshDelayCache(t *testing.T) {
	d, _ := testDaemon(t)
	d.delays["US1"] = delayInfo{10, time.Now()}
	d.delays["US2"] = delayInfo{-1, time.Now().Add(-2 * time.Minute)}
	got := d.HandleNodes(ipc.NodesRequest{})
	if got.Current != "US1" || !maps.Equal(got.Delays, map[string]int{"US1": 10}) {
		t.Fatal(got)
	}
}
