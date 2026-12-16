package cli

import (
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/zhhc99/manax/internal/config"
	"github.com/zhhc99/manax/internal/locale"
)

func initCLI(t *testing.T, lang string) {
	dir := t.TempDir()
	for _, key := range []string{"XDG_CONFIG_HOME", "HOME", "AppData"} {
		t.Setenv(key, dir)
	}
	t.Setenv("LC_ALL", lang)
	locale.Init()
}

func output(t *testing.T, fn func()) string {
	t.Helper()
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	prev := os.Stdout
	os.Stdout = w
	defer func() { os.Stdout = prev }()
	fn()
	w.Close()
	data, err := io.ReadAll(r)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func run(t *testing.T, args ...string) string {
	t.Helper()
	return output(t, func() {
		if err := Run(args); err != nil {
			t.Fatal(err)
		}
	})
}

func TestHelp(t *testing.T) {
	for _, lang := range []string{"zh", "en"} {
		initCLI(t, lang)
		root := run(t, "help")
		for _, old := range []string{"node list", "node use", "node test", "conf use", "conf list", "manax status", "manax help <"} {
			if strings.Contains(root, old) {
				t.Errorf("stale help %q", old)
			}
		}
		for _, cmd := range []string{"conf", "node", "stop", "reload", "mode", "system", "tun", "version", "install", "uninstall"} {
			help := run(t, cmd, "help")
			if !strings.Contains(help, "manax "+cmd) || strings.Contains(help, "help."+cmd) {
				t.Errorf("bad help: %q", help)
			}
		}
		if help := run(t, "node", "auto", "help"); help != run(t, "node", "help") || !strings.Contains(help, "node auto [region]") {
			t.Error(help)
		}
		if run(t, "conf", "rm", "help") != run(t, "conf", "help") {
			t.Fatal("nested help")
		}
	}
}

func TestInvalidCommands(t *testing.T) {
	initCLI(t, "zh")
	for _, cmd := range []string{"status", "help node", "conf use demo", "conf list", "node list", "node test", "node use 1", "node us", "node auto usa", "node auto us sg", "node 1 2"} {
		if err := Run(strings.Fields(cmd)); err == nil {
			t.Errorf("accepted %q", cmd)
		}
	}
}

func TestConf(t *testing.T) {
	initCLI(t, "zh")
	file := filepath.Join(t.TempDir(), "demo.yaml")
	if err := os.WriteFile(file, []byte("mixed-port: 7890"), 0600); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"add", "rm", "update", "help"} {
		if err := Run([]string{"conf", "add", name, file}); err == nil || !strings.Contains(err.Error(), name) {
			t.Errorf("reserved name %s: %v", name, err)
		}
	}
	run(t, "conf", "add", "Update", file)
	st, err := config.LoadState()
	if err != nil {
		t.Fatal(err)
	}
	if st.Configs["Update"].Selection != (config.Selection{}) {
		t.Fatal("unexpected default selection")
	}
	choice := config.Selection{Node: "US01", Auto: true, Region: "US"}
	st.Active = "demo"
	st.Configs["demo"] = config.Source{URL: true, Location: "https://example.org/secret", Selection: choice}
	if err := st.Save(); err != nil {
		t.Fatal(err)
	}
	listing := run(t, "conf")
	path, _ := config.StatePath()
	if strings.Contains(listing, "secret") || !strings.Contains(listing, "******") || !strings.Contains(listing, path) || !strings.Contains(listing, "* demo") || !strings.Contains(listing, file) {
		t.Fatal(listing)
	}
	run(t, "conf", "update", "Update")
	st, err = config.LoadState()
	if err != nil || st.Configs["demo"].Selection != choice {
		t.Fatalf("selection lost: %v", err)
	}
}

func TestNodeDisplay(t *testing.T) {
	initCLI(t, "zh")
	got := output(t, func() {
		printNodes([]string{"🇺🇸 美国1", "特殊线路"}, map[string]int{"🇺🇸 美国1": 233, "特殊线路": -1}, "🇺🇸 美国1")
	})
	for _, s := range []string{"* 1. [US] 🇺🇸 美国1", "233 ms", "  2. [--] 特殊线路", "超时"} {
		if !strings.Contains(got, s) {
			t.Fatal(got)
		}
	}
}

func TestFailedLoadFallsBackToDirect(t *testing.T) {
	initCLI(t, "zh")
	choice := config.Selection{Node: "US1", Region: "US", Auto: true}
	st := &config.State{Active: "demo", Configs: map[string]config.Source{"demo": {Selection: choice}}}
	var names []string
	err := loadConfig(st, "demo", func(name string, st *config.State) error {
		names = append(names, name)
		if name == "demo" {
			return os.ErrInvalid
		}
		if st.Configs[name].Selection.Auto {
			t.Fatal("DIRECT inherited auto selection")
		}
		return nil
	})
	if err != os.ErrInvalid || strings.Join(names, ",") != "demo,DIRECT" {
		t.Fatalf("requests %v, err %v", names, err)
	}
	saved, err := config.LoadState()
	if err != nil || saved.Active != "DIRECT" || saved.Configs["demo"].Selection != choice {
		t.Fatalf("saved=%+v err=%v", saved, err)
	}
}

func TestAutoPicksLowestSuccessfulDelay(t *testing.T) {
	nodes := []string{"US1", "US2", "US3", "US4"}
	delays := map[string]int{"US1": delayTimeout, "US2": 190, "US3": 120, "JP1": 5}
	if got := fastest(nodes, delays); got != "US3" {
		t.Fatal(got)
	}
	if got := fastest(nodes, map[string]int{"US1": delayTimeout, "US2": delayError}); got != "" {
		t.Fatal(got)
	}
}

func TestCorruptStateDoesNotOverwriteConfig(t *testing.T) {
	initCLI(t, "zh")
	dir, err := config.ConfigsDir()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(dir, 0700); err != nil {
		t.Fatal(err)
	}
	state, _ := config.StatePath()
	path, _ := config.ConfigFile("demo")
	if err := os.WriteFile(state, []byte("{"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("original"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := Run([]string{"conf", "add", "demo", state}); err == nil {
		t.Fatal("accepted corrupt state")
	}
	if data, err := os.ReadFile(path); err != nil || string(data) != "original" {
		t.Fatalf("config changed: %s, %v", data, err)
	}
}
