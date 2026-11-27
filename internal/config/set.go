package config

import (
	"encoding/json"
	"fmt"
	"slices"
	"strconv"
	"strings"
)

func find(key string) (option, error) {
	if i := slices.IndexFunc(options, func(o option) bool { return o.key == key }); i >= 0 {
		return options[i], nil
	}
	hint := ""
	if near := nearest(key); near != "" {
		hint = "; did you mean " + near + "?"
	}
	return option{}, fmt.Errorf("unknown setting %q%s", key, hint)
}

// nearest is the setting a mistyped name most likely meant, or "".
func nearest(key string) string {
	best, bestDist := "", 3
	for _, name := range Names() {
		if strings.HasSuffix(name, "."+key) {
			return name
		}
		if d := distance(key, name); d < bestDist {
			best, bestDist = name, d
		}
	}
	return best
}

func distance(a, b string) int {
	prev := make([]int, len(b)+1)
	for j := range prev {
		prev[j] = j
	}
	for i := 1; i <= len(a); i++ {
		cur := make([]int, len(b)+1)
		cur[0] = i
		for j := 1; j <= len(b); j++ {
			cost := 1
			if a[i-1] == b[j-1] {
				cost = 0
			}
			cur[j] = min(prev[j]+1, cur[j-1]+1, prev[j-1]+cost)
		}
		prev = cur
	}
	return prev[len(b)]
}

// Names lists every setting that can be set by name, in the order of the file.
func Names() []string {
	names := make([]string, len(options))
	for i, o := range options {
		names[i] = o.key
	}
	return names
}

// Set returns cfg with the setting key changed to value, checked by the same
// limits as the file. cfg is not changed, and on an error neither is the copy
// returned.
func Set(cfg Config, key, value string) (Config, error) {
	o, err := find(key)
	if err != nil {
		return cfg, err
	}
	switch {
	case key == "layout" && value == "":
		cfg.Layout = ""
		return cfg, nil
	case key == "theme" && value == "":
		cfg.Theme = ""
		return cfg, nil
	case key == "layout":
		return cfg.UseLayout(value)
	case key == "theme":
		return cfg.UseTheme(value)
	}
	next := cfg
	raw := json.RawMessage(value)
	if _, text := o.ptr(&next).(*string); text {
		raw, _ = json.Marshal(value)
	}
	if msg := o.set(&next, raw); msg != "" {
		return cfg, fmt.Errorf("%s: %s", key, msg)
	}
	switch {
	case key == "preset":
		next.Layout = ""
	case strings.HasPrefix(key, colorsGroup+"."):
		next.Theme = ""
	}
	return next, nil
}

// Get is the value of the setting key as Set takes it.
func Get(cfg Config, key string) (string, error) {
	o, err := find(key)
	if err != nil {
		return "", err
	}
	if key == "layout" && cfg.Layout == "" {
		return cfg.Preset, nil
	}
	switch p := o.ptr(&cfg).(type) {
	case *string:
		return *p, nil
	case *int:
		return strconv.Itoa(*p), nil
	default:
		return strconv.FormatFloat(*p.(*float64), 'g', -1, 64), nil
	}
}

// Doc is the one-line description of a setting, with what it takes.
func Doc(key string) (string, error) {
	o, err := find(key)
	if err != nil {
		return "", err
	}
	switch {
	case o.enum != nil:
		return o.doc + " One of " + strings.Join(o.enum, ", ") + ".", nil
	case o.max > 1e9:
		return fmt.Sprintf("%s At least %v.", o.doc, o.min), nil
	}
	return fmt.Sprintf("%s From %v to %v.", o.doc, o.min, o.max), nil
}
