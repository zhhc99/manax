package daemon

import (
	"context"
	"slices"
	"time"

	"github.com/zhhc99/manax/internal/config"
	"github.com/zhhc99/manax/internal/core"
	"github.com/zhhc99/manax/internal/ipc"
)

const autoInterval = time.Minute

func (d *Daemon) restoreSelection(choice config.Selection) error {
	proxies, err := d.api.Proxies()
	if err != nil {
		return err
	}
	group := proxies[core.NodeGroupName]
	nodes := core.Candidates(group.All, choice.Region)
	node := choice.Node
	if choice.Auto && slices.Contains(nodes, group.Now) {
		node = group.Now
	} else if !slices.Contains(nodes, node) {
		node = "REJECT"
		if choice.Auto && len(nodes) > 0 {
			node = nodes[0]
		}
	}
	return d.selectNode(proxies, node)
}

// startAuto and stopAuto run under applyMu. Only the final switch takes the
// lock; manual changes never wait for a slow probe to finish.
func (d *Daemon) stopAuto() {
	if d.cancelAuto != nil {
		d.cancelAuto()
		d.cancelAuto = nil
	}
}

func (d *Daemon) startAuto(choice config.Selection, checkNow bool) {
	if !choice.Auto {
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	d.cancelAuto = cancel
	go func() {
		wait := autoInterval
		if checkNow {
			wait = 0
		}
		timer := time.NewTimer(wait)
		defer timer.Stop()
		var retry time.Time
		backoff := autoInterval
		for {
			select {
			case <-ctx.Done():
				return
			case <-timer.C:
				if d.kernel.Running() {
					switch d.checkAuto(ctx, choice.Region, retry) {
					case healthy:
						retry = time.Time{}
						backoff = autoInterval
					case exhausted:
						backoff = min(2*backoff, 15*time.Minute)
						retry = time.Now().Add(backoff)
					}
				}
				timer.Reset(autoInterval)
			}
		}
	}()
}

type checkResult int

const (
	skipped checkResult = iota
	healthy
	exhausted
)

func (d *Daemon) checkAuto(ctx context.Context, region string, retry time.Time) checkResult {
	proxies, err := d.api.Proxies()
	if err != nil || ctx.Err() != nil {
		return skipped
	}
	group := proxies[core.NodeGroupName]
	nodes := core.Candidates(group.All, region)
	if i := slices.Index(nodes, group.Now); i >= 0 {
		for range 2 {
			if ctx.Err() != nil {
				return skipped
			}
			if d.measure(ipc.DelayRequest{Name: group.Now}).Err == "" {
				return healthy
			}
		}
		nodes = slices.Delete(nodes, i, i+1)
	}
	if time.Now().Before(retry) || ctx.Err() != nil {
		return skipped
	}
	node := d.firstAvailable(ctx, nodes)
	if node == "" {
		return exhausted
	}

	d.applyMu.Lock()
	defer d.applyMu.Unlock()
	if ctx.Err() != nil {
		return skipped
	}
	if err := d.api.Select(core.NodeGroupName, node); err != nil {
		return skipped
	}
	return healthy
}

// Return on the first success, without waiting for timeouts on other nodes.
func (d *Daemon) firstAvailable(ctx context.Context, nodes []string) string {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	results := make(chan string, 32)
	active := 0
	for len(nodes) > 0 || active > 0 {
		for len(nodes) > 0 && active < cap(results) && ctx.Err() == nil {
			name := nodes[0]
			nodes = nodes[1:]
			active++
			go func() {
				if ctx.Err() != nil || d.measure(ipc.DelayRequest{Name: name}).Err != "" {
					results <- ""
				} else {
					results <- name
				}
			}()
		}
		select {
		case <-ctx.Done():
			return ""
		case name := <-results:
			if name != "" {
				return name
			}
			active--
		}
	}
	return ""
}
