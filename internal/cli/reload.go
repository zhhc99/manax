package cli

import (
	"fmt"
	"os"

	"github.com/zhhc99/manax/internal/config"
	"github.com/zhhc99/manax/internal/core"
	"github.com/zhhc99/manax/internal/ipc"
	"github.com/zhhc99/manax/internal/locale"
)

func runReload(_ []string) error {
	st, err := config.LoadState()
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		// Do not overwrite an unreadable state file.
		if err := postApply(config.DirectConfigName, &config.State{}); err != nil {
			return err
		}
	} else {
		name := st.Active
		if name == "" {
			name = config.DirectConfigName
		}
		if err := loadConfig(st, name, postApply); err != nil {
			if st.Active != config.DirectConfigName || name == config.DirectConfigName {
				return err
			}
			fmt.Fprintln(os.Stderr, err)
		}
	}
	return runStatus(nil)
}

func applyConfig(name string) error {
	st, err := config.LoadState()
	if err != nil {
		return err
	}
	// A mistyped name should not replace the running config.
	if name != config.DirectConfigName {
		path, err := config.ConfigFile(name)
		if err != nil {
			return err
		}
		if _, err := os.Stat(path); err != nil {
			return fmt.Errorf(locale.T("err.config_not_found"), name)
		}
	}
	return loadConfig(st, name, postApply)
}

func loadConfig(st *config.State, name string, apply func(string, *config.State) error) error {
	loadErr := apply(name, st)
	if loadErr != nil {
		if name == config.DirectConfigName {
			return loadErr
		}
		if err := apply(config.DirectConfigName, st); err != nil {
			return err
		}
		fmt.Fprintln(os.Stderr, locale.T("msg.reload_direct_fallback"))
		name = config.DirectConfigName
	}
	if st.Active != name {
		st.Active = name
		if err := st.Save(); err != nil {
			return err
		}
	}
	return loadErr
}

func postApply(name string, st *config.State) error {
	path, err := config.ConfigFile(name)
	if name == config.DirectConfigName {
		path, err = config.DirectConfigFile()
		if err == nil {
			err = core.EnsureDirectConfig(path)
		}
	}
	if err != nil {
		return err
	}
	return withSpinner(locale.T("msg.config_loading"), func() error {
		resp, err := ipc.PostApply(ipc.ApplyRequest{
			ConfigPath:  path,
			ConfigName:  name,
			Selection:   st.Configs[name].Selection,
			Mode:        st.EffectiveMode(),
			SystemProxy: st.SystemProxy,
			TUN:         st.TUN,
			User:        config.CurrentUser(),
		})
		if err != nil {
			return err
		}
		if resp.Err != "" {
			return fmt.Errorf(locale.T("err.daemon"), resp.Err)
		}
		return nil
	})
}

// runStop stops the kernel and the system proxy without touching the recorded
// system proxy or TUN switches, so a later reload restores them.
func runStop(_ []string) error {
	resp, err := ipc.PostStop(ipc.StopRequest{})
	if err != nil {
		return err
	}
	if resp.Err != "" {
		return fmt.Errorf(locale.T("err.daemon"), resp.Err)
	}
	fmt.Println(locale.T("msg.stopped"))
	return nil
}
