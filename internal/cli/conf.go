package cli

import (
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/zhhc99/manax/internal/config"
	"github.com/zhhc99/manax/internal/locale"
)

func runConf(args []string) error {
	if len(args) == 0 {
		return runConfList()
	}
	sub, rest := args[0], args[1:]
	switch sub {
	case "add":
		if len(rest) == 2 {
			return runConfAdd(rest)
		}
	case "update":
		if len(rest) <= 1 {
			return runConfUpdate(rest)
		}
	case "rm":
		if len(rest) == 1 {
			return runConfRm(rest)
		}
	default:
		if len(rest) == 0 {
			if err := validateName(sub); err != nil && sub != config.DirectConfigName {
				return err
			}
			if err := applyConfig(sub); err != nil {
				return err
			}
			fmt.Println(locale.T("msg.config_using", sub))
			return nil
		}
	}
	return fmt.Errorf("%s", subcommandHelp("conf"))
}

func runConfAdd(args []string) error {
	name, location := args[0], args[1]
	if err := validateName(name); err != nil {
		return err
	}
	st, err := config.LoadState()
	if err != nil {
		return err
	}
	isURL := strings.HasPrefix(location, "http://") || strings.HasPrefix(location, "https://")

	path, err := config.ConfigFile(name)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		return err
	}
	if isURL {
		if err := downloadConfig(name, location, path); err != nil {
			return err
		}
	} else {
		abs, err := filepath.Abs(location)
		if err != nil {
			return err
		}
		if err := copyTo(abs, path); err != nil {
			return err
		}
		location = abs
	}

	src := st.Configs[name]
	src.Location, src.URL, src.Updated = location, isURL, config.NowStamp()
	st.Configs[name] = src
	if err := st.Save(); err != nil {
		return err
	}
	fmt.Printf(locale.T("msg.config_added")+"\n", name)
	return nil
}

func runConfList() error {
	st, err := config.LoadState()
	if err != nil {
		return err
	}
	names := map[string]bool{config.DirectConfigName: true}
	for name := range st.Configs {
		names[name] = true
	}
	if dir, err := config.ConfigsDir(); err == nil {
		if entries, err := os.ReadDir(dir); err == nil {
			for _, e := range entries {
				if strings.HasSuffix(e.Name(), ".yaml") && !strings.HasPrefix(e.Name(), ".") {
					names[strings.TrimSuffix(e.Name(), ".yaml")] = true
				}
			}
		}
	}
	sorted := make([]string, 0, len(names))
	for name := range names {
		sorted = append(sorted, name)
	}
	sort.Strings(sorted)
	for _, name := range sorted {
		marker := " "
		if name == st.Active {
			marker = "*"
		}
		src := st.Configs[name]
		if name == config.DirectConfigName {
			src.Location = locale.T("msg.direct_config_source")
		} else if src.URL {
			src.Location = "******"
		}
		fmt.Printf("%s %-16s %s\n", marker, name, src.Location)
	}
	path, err := config.StatePath()
	if err != nil {
		return err
	}
	fmt.Println(locale.T("msg.config_path", path))
	return nil
}

func runConfUpdate(args []string) error {
	st, err := config.LoadState()
	if err != nil {
		return err
	}
	var names []string
	if len(args) > 0 {
		name := args[0]
		if _, ok := st.Configs[name]; !ok {
			return fmt.Errorf(locale.T("err.config_not_found"), name)
		}
		names = append(names, name)
	} else {
		for name := range st.Configs {
			names = append(names, name)
		}
		sort.Strings(names)
	}
	if len(names) == 0 {
		fmt.Println(locale.T("msg.no_configs"))
		return nil
	}

	activeUpdated := false
	for _, name := range names {
		src := st.Configs[name]
		if src.Location == "" {
			fmt.Printf(locale.T("msg.config_update_skip")+"\n", name)
			continue
		}
		path, err := config.ConfigFile(name)
		if err != nil {
			return err
		}
		var uerr error
		if src.URL {
			uerr = downloadConfig(name, src.Location, path)
		} else {
			uerr = copyTo(src.Location, path)
		}
		if uerr != nil {
			return uerr
		}
		src.Updated = config.NowStamp()
		st.Configs[name] = src
		fmt.Printf(locale.T("msg.config_updated")+"\n", name)
		if name == st.Active {
			activeUpdated = true
		}
	}
	if err := st.Save(); err != nil {
		return err
	}
	if activeUpdated {
		return applyConfig(st.Active)
	}
	return nil
}

func runConfRm(args []string) error {
	name := args[0]
	if err := validateName(name); err != nil {
		return err
	}
	st, err := config.LoadState()
	if err != nil {
		return err
	}
	delete(st.Configs, name)
	path, err := config.ConfigFile(name)
	if err != nil {
		return err
	}
	if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
		return err
	}
	wasActive := st.Active == name
	if wasActive {
		st.Active = ""
	}
	if err := st.Save(); err != nil {
		return err
	}
	fmt.Printf(locale.T("msg.config_removed")+"\n", name)
	if wasActive {
		return runReload(nil)
	}
	return nil
}

func validateName(name string) error {
	switch name {
	case "add", "update", "rm", "help":
		return fmt.Errorf(locale.T("err.reserved_config"), name)
	}
	if name == "" || strings.EqualFold(name, config.DirectConfigName) || strings.ContainsAny(name, `/\`) || strings.HasPrefix(name, ".") {
		return fmt.Errorf(locale.T("err.invalid_arg"), name)
	}
	return nil
}

func downloadConfig(name, url, dst string) error {
	return withSpinner(fmt.Sprintf(locale.T("msg.config_downloading"), name), func() error {
		return downloadTo(url, dst)
	})
}

func downloadTo(url, dst string) error {
	req, err := http.NewRequest(http.MethodGet, url, nil)
	if err != nil {
		return fmt.Errorf(locale.T("err.download"), err)
	}
	// Airports may serve a base64 node list to generic clients and a full Clash
	// config, with real rules and groups, to a Clash client. Identify as one to
	// get the richer config; genuinely node-only subscriptions still fall back
	// to the wrapper in BuildRuntimeConfig.
	req.Header.Set("User-Agent", "Clash.Meta")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return fmt.Errorf(locale.T("err.download"), err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf(locale.T("err.download"), fmt.Sprintf("http %d", resp.StatusCode))
	}
	data, err := io.ReadAll(resp.Body)
	if err != nil {
		return fmt.Errorf(locale.T("err.download"), err)
	}
	return config.WriteFile(dst, data)
}

func copyTo(src, dst string) error {
	data, err := os.ReadFile(src)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(dst), 0700); err != nil {
		return err
	}
	return config.WriteFile(dst, data)
}
