package cli

import (
	"context"
	"fmt"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/zhhc99/manax/internal/config"
	"github.com/zhhc99/manax/internal/core"
	"github.com/zhhc99/manax/internal/ipc"
	"github.com/zhhc99/manax/internal/locale"
)

const (
	delayTimeout = -1
	delayError   = -2

	delayTimeoutMS = 5000
	delayWorkers   = 32
)

func runNode(args []string) error {
	var choice config.Selection
	var index int
	if len(args) > 0 {
		if args[0] == "auto" && len(args) <= 2 {
			choice.Auto = true
			if len(args) == 2 {
				code := strings.ToUpper(args[1])
				if len(code) != 2 || strings.Trim(code, "ABCDEFGHIJKLMNOPQRSTUVWXYZ") != "" {
					return fmt.Errorf(locale.T("err.invalid_arg"), args[1])
				}
				choice.Region = code
			}
		} else {
			n, err := strconv.Atoi(args[0])
			if err != nil || len(args) != 1 {
				return fmt.Errorf("%s", subcommandHelp("node"))
			}
			index = n
		}
	}
	resp, err := ipc.PostNodes()
	if err != nil {
		return err
	}
	if resp.Err != "" {
		return fmt.Errorf(locale.T("err.daemon"), resp.Err)
	}
	nodes := core.Candidates(resp.Nodes, choice.Region)
	if len(nodes) == 0 {
		if choice.Region != "" {
			return fmt.Errorf(locale.T("err.no_region"), choice.Region)
		}
		return fmt.Errorf("%s", locale.T("err.no_nodes"))
	}
	switch {
	case len(args) == 0:
		printNodes(nodes, refreshDelays(nodes, resp.Delays), resp.Current)
		return nil
	case choice.Auto:
		choice.Node = fastest(nodes, testNodes(nodes))
		if choice.Node == "" {
			return fmt.Errorf("%s", locale.T("err.no_nodes"))
		}
	default:
		if index < 1 || index > len(nodes) {
			return fmt.Errorf(locale.T("err.node_index"), index)
		}
		choice.Node = nodes[index-1]
	}
	st, err := config.LoadState()
	if err != nil {
		return err
	}
	sel, err := ipc.PostSelect(ipc.SelectRequest{Selection: choice, Revision: resp.Revision})
	if err != nil {
		return err
	}
	if sel.Err != "" {
		return fmt.Errorf(locale.T("err.daemon"), sel.Err)
	}
	src := st.Configs[resp.ConfigName]
	src.Selection = choice
	st.Configs[resp.ConfigName] = src
	if err := st.Save(); err != nil {
		return err
	}
	if choice.Auto {
		fmt.Println(locale.T("msg.auto", autoLabel(choice), len(nodes)))
	}
	fmt.Println(locale.T("msg.node_selected", choice.Node))
	return nil
}

func fastest(nodes []string, delays map[string]int) string {
	var best string
	for _, name := range nodes {
		if ms, ok := delays[name]; ok && ms >= 0 && (best == "" || ms < delays[best]) {
			best = name
		}
	}
	return best
}

func refreshDelays(nodes []string, delays map[string]int) map[string]int {
	if len(delays) == 0 {
		return testNodes(nodes)
	}
	var missing []string
	for _, name := range nodes {
		if _, ok := delays[name]; !ok {
			missing = append(missing, name)
		}
	}
	if len(missing) > 0 {
		for name, ms := range testNodes(missing) {
			delays[name] = ms
		}
	}
	return delays
}

func autoLabel(s config.Selection) string {
	if s.Region != "" {
		return "[Auto · " + s.Region + "]"
	}
	return "[Auto]"
}

func regionLabel(name string) string {
	code := core.Region(name)
	if code == "" {
		return "[--]"
	}
	return "[" + code + "]"
}

// testNodes tests all nodes in parallel and returns name -> latency. A single
// status line is drawn on stderr while testing, so stdout stays clean.
func testNodes(nodes []string) map[string]int {
	results := make([]int, len(nodes))
	for i := range results {
		results[i] = delayError
	}

	var mu sync.Mutex
	done := 0
	tty := isTerminal(os.Stderr)
	frames := []string{"⠋", "⠙", "⠹", "⠸", "⠼", "⠴", "⠦", "⠧", "⠇", "⠏"}
	frame := 0
	stop, stopped := make(chan struct{}), make(chan struct{})
	if tty {
		go func() {
			defer close(stopped)
			ticker := time.NewTicker(100 * time.Millisecond)
			defer ticker.Stop()
			for {
				select {
				case <-stop:
					return
				case <-ticker.C:
					mu.Lock()
					frame++
					footer(frames[frame%len(frames)], done, len(nodes))
					mu.Unlock()
				}
			}
		}()
	}

	sem := make(chan struct{}, delayWorkers)
	var wg sync.WaitGroup
	for i, name := range nodes {
		wg.Add(1)
		go func(i int, name string) {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()
			r, err := ipc.PostDelay(context.Background(), ipc.DelayRequest{Name: name, Timeout: delayTimeoutMS})
			mu.Lock()
			switch {
			case err != nil:
				results[i] = delayError
			case r.Err != "":
				results[i] = delayTimeout
			default:
				results[i] = r.Delay
			}
			done++
			mu.Unlock()
		}(i, name)
	}
	wg.Wait()

	if tty {
		close(stop)
		<-stopped
		footer("", 0, 0)
	}
	delays := make(map[string]int, len(nodes))
	for i, name := range nodes {
		delays[name] = results[i]
	}
	return delays
}

// footer redraws the single status line; an empty spinner clears it.
func footer(spinner string, done, total int) {
	if spinner == "" {
		fmt.Fprint(os.Stderr, "\r\x1b[2K")
		return
	}
	fmt.Fprintf(os.Stderr, "\r\x1b[2K%s %s %d/%d", spinner, locale.T("msg.node_testing"), done, total)
}

func printNodes(nodes []string, delays map[string]int, current string) {
	nums := len(strconv.Itoa(len(nodes)))
	nameW := 0
	for _, n := range nodes {
		if w := cellWidth(n); w > nameW {
			nameW = w
		}
	}
	for i, name := range nodes {
		marker := " "
		if name == current {
			marker = "*"
		}
		fmt.Printf("%s %0*d. %s %s%s  %s\n", marker, nums, i+1, regionLabel(name), name, strings.Repeat(" ", nameW-cellWidth(name)), formatResult(delays[name]))
	}
}

func formatResult(v int) string {
	switch v {
	case delayTimeout:
		return paint(locale.T("msg.node_timeout"), colorError)
	case delayError:
		return paint(locale.T("msg.node_error"), colorError)
	default:
		role := colorSuccess
		if v >= 1000 {
			role = colorWarning
		}
		return paint(fmt.Sprintf(locale.T("msg.node_delay"), v), role)
	}
}

func isTerminal(f *os.File) bool {
	fi, err := f.Stat()
	if err != nil {
		return false
	}
	return fi.Mode()&os.ModeCharDevice != 0
}
