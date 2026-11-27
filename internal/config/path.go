package config

import (
	"errors"
	"path/filepath"
)

// Path is where the config file lives: $XDG_CONFIG_HOME/osmo/config.json, else
// <home>/.config/osmo/config.json on every OS. os.UserConfigDir is not used on
// purpose: macOS and Windows would put the file somewhere a terminal user does
// not look. A relative XDG_CONFIG_HOME is ignored, as the XDG rules say.
func Path(getenv func(string) string, home func() (string, error)) (string, error) {
	if x := getenv("XDG_CONFIG_HOME"); filepath.IsAbs(x) {
		return filepath.Join(x, "osmo", "config.json"), nil
	}
	h, err := home()
	if err != nil || h == "" {
		return "", errors.New("no home directory to keep the config file in; set XDG_CONFIG_HOME")
	}
	return filepath.Join(h, ".config", "osmo", "config.json"), nil
}
