package config

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
)

// Part is a group of settings that can be saved without the others.
type Part uint8

const (
	PartLayout   Part = 1 << iota // the preset
	PartColors                    // the colors
	PartKeys                      // the keys section
	PartSettings                  // every other setting
	PartAll      = PartLayout | PartColors | PartKeys | PartSettings
)

func partOf(o option) Part {
	switch {
	case o.key == "preset", o.key == "layout":
		return PartLayout
	case o.key == "theme", strings.HasPrefix(o.key, colorsGroup+"."):
		return PartColors
	}
	return PartSettings
}

// Snapshot is what the reader holds now, to be saved.
type Snapshot struct {
	Config Config

	// Panes are the panes shown, for a layout saved by name. nil leaves the
	// preset's own panes.
	Panes []string
}

var errNameWantsOnePart = errors.New("a name goes with exactly one of -l or -c: a layout or a theme")

type edit struct {
	path   []string
	value  string // a JSON text
	remove bool
}

// Take returns c with the parts of from in place of its own.
func (c Config) Take(from Config, parts Part) Config {
	for _, o := range options {
		if partOf(o)&parts != 0 {
			reflect.ValueOf(o.ptr(&c)).Elem().Set(reflect.ValueOf(o.ptr(&from)).Elem())
		}
	}
	if parts&PartKeys != 0 {
		c.Keys = from.Keys
	}
	if parts&PartLayout != 0 {
		c.Arrange = from.Arrange
	}
	return c
}

// Save writes the parts of snap to the config file at path and reports whether
// the file changed. Only keys whose value differs from the file's are touched,
// and the rest of the file, comments included, is kept as it is. With a name,
// part is exactly one of PartLayout or PartColors and snap is saved as the
// layout or theme of that name, and nothing else changes. A missing file is
// started from Template. The values are checked by the same limits as Load
// before anything is written, and the file is replaced all at once, so a
// failure leaves what was there.
func Save(path string, snap Snapshot, parts Part, name string) (bool, error) {
	return saveTo(path, snap, parts, name, osFiles())
}

func saveTo(path string, snap Snapshot, parts Part, name string, fsys files) (bool, error) {
	switch {
	case name != "" && parts != PartLayout && parts != PartColors:
		return false, errNameWantsOnePart
	case name != "" && !validName.MatchString(name):
		return false, fmt.Errorf("name %q: a name is letters, digits, - and _", name)
	case parts == 0:
		return false, errors.New("nothing to save")
	}
	if real, err := filepath.EvalSymlinks(path); err == nil {
		path = real
	}
	src, err := os.ReadFile(path)
	exists := err == nil
	switch {
	case errors.Is(err, fs.ErrNotExist):
		src = []byte(Template())
	case err != nil:
		return false, fmt.Errorf("read config %s: %w", path, err)
	}
	cur, err := parseAt(path, src)
	if err != nil {
		return false, fmt.Errorf("not saved, the file has a problem: %w", err)
	}
	edits, err := plan(cur, snap, parts, name)
	if err != nil {
		return false, fmt.Errorf("not saved: %w", err)
	}
	if len(edits) == 0 && exists {
		return false, nil
	}
	for _, e := range edits {
		if e.remove {
			src, err = removeKey(src, e.path)
		} else {
			src, err = setKey(src, e.path, e.value)
		}
		if err != nil {
			return false, fmt.Errorf("save config %s: %w", path, err)
		}
	}
	saved, err := parseAt(path, src)
	if err != nil {
		return false, fmt.Errorf("save config %s: the result does not load: %w", path, err)
	}
	if again, _ := plan(saved, snap, parts, name); len(again) > 0 {
		return false, fmt.Errorf("save config %s: the result does not read back as saved", path)
	}
	if err := replaceFile(path, src, fsys); err != nil {
		return false, fmt.Errorf("save config %s: %w", path, err)
	}
	return true, nil
}

func parseAt(path string, src []byte) (Config, error) {
	cfg, err := Parse(src)
	var e *Error
	if errors.As(err, &e) {
		e.File = filepath.Base(path) // the reader's status row is short
	}
	return cfg, err
}

// plan lists the edits that make the file, as cur loaded it, hold the parts of
// snap. It fails on a value the loader would refuse.
func plan(cur Config, snap Snapshot, parts Part, name string) ([]edit, error) {
	if name != "" {
		return planNamed(cur, snap, parts, name)
	}
	var edits []edit
	// A name that is dropped or changed stops covering what the file's own
	// preset, arrangement and colors left unsaid because they matched it, so
	// those are written out in full.
	layoutNameChanges := parts&PartLayout != 0 && cur.Layout != snap.Config.Layout
	themeNameChanges := parts&PartColors != 0 && cur.Theme != snap.Config.Theme
	if parts&PartLayout != 0 {
		if msg := snap.Config.Arrange.problem(); msg != "" {
			return nil, fmt.Errorf("%s: %s", arrangeKey, msg)
		}
		want, have := snap.Config.Arrange.normal(), cur.Arrange.normal()
		switch {
		case reflect.DeepEqual(want, have) && !layoutNameChanges:
		case want == nil:
			edits = append(edits, edit{path: []string{arrangeKey}, remove: true})
		default:
			edits = append(edits, edit{path: []string{arrangeKey}, value: want.jsonText()})
		}
	}
	for _, o := range options {
		if partOf(o)&parts == 0 {
			continue
		}
		want, err := checked(o, &snap.Config)
		if err != nil {
			return nil, err
		}
		force := layoutNameChanges && o.key == "preset" || themeNameChanges && strings.HasPrefix(o.key, colorsGroup+".")
		if have, _ := json.Marshal(o.ptr(&cur)); force || !bytes.Equal(want, have) {
			edits = append(edits, edit{path: strings.Split(o.key, "."), value: string(want)})
		}
	}
	if parts&PartKeys == 0 {
		return edits, nil
	}
	wantPreset, wantBind := snap.Config.KeyBindings()
	havePreset, haveBind := cur.KeyBindings()
	if wantPreset == "" {
		return nil, errors.New("keys.preset: want a preset name")
	}
	if wantPreset != havePreset {
		value, _ := json.Marshal(wantPreset)
		edits = append(edits, edit{path: []string{keysGroup, "preset"}, value: string(value)})
	}
	actions := map[string]bool{}
	for a := range wantBind {
		actions[a] = true
	}
	for a := range haveBind {
		actions[a] = true
	}
	for _, a := range slices.Sorted(maps.Keys(actions)) {
		path := []string{keysGroup, "bind", a}
		want, wanted := wantBind[a]
		have, had := haveBind[a]
		switch {
		case !wanted:
			edits = append(edits, edit{path: path, remove: true})
		case !had || !slices.Equal(want, have):
			edits = append(edits, edit{path: path, value: jsonList(want)})
		}
	}
	return edits, nil
}

// jsonList is items as a JSON list written the way the template writes one.
func jsonList(items []string) string {
	quoted := make([]string, len(items))
	for i, item := range items {
		b, _ := json.Marshal(item)
		quoted[i] = string(b)
	}
	return "[" + strings.Join(quoted, ", ") + "]"
}

// checked is the JSON text of option o in cfg, or the loader's complaint about it.
func checked(o option, cfg *Config) ([]byte, error) {
	raw, err := json.Marshal(o.ptr(cfg))
	if err != nil {
		return nil, fmt.Errorf("%s: %w", o.key, err)
	}
	var scratch Config
	if msg := o.set(&scratch, raw); msg != "" {
		return nil, fmt.Errorf("%s: %s", o.key, msg)
	}
	return raw, nil
}

func planNamed(cur Config, snap Snapshot, parts Part, name string) ([]edit, error) {
	if parts == PartLayout {
		if slices.Contains(Presets(), name) {
			return nil, fmt.Errorf("%q is a preset: a saved layout needs another name, or %s could never select it", name, name)
		}
		o, _ := find("preset")
		preset, err := checked(o, &snap.Config)
		if err != nil {
			return nil, err
		}
		if msg := paneProblem(snap.Panes); msg != "" {
			return nil, fmt.Errorf("%s.%s.panes: %s", layoutsGroup, name, msg)
		}
		if msg := snap.Config.Arrange.problem(); msg != "" {
			return nil, fmt.Errorf("%s.%s.%s: %s", layoutsGroup, name, arrangeKey, msg)
		}
		arrange := snap.Config.Arrange.normal()
		value := `{"preset": ` + string(preset)
		if snap.Panes != nil {
			value += `, "panes": ` + jsonList(snap.Panes)
		}
		if arrange != nil {
			value += `, "arrange": ` + arrange.jsonText()
		}
		value += "}"
		if cur.Named != nil {
			if have, ok := cur.Named.Layouts[name]; ok && reflect.DeepEqual(have, Layout{snap.Config.Preset, snap.Panes, arrange}) {
				return nil, nil
			}
		}
		return []edit{{path: []string{layoutsGroup, name}, value: value}}, nil
	}
	var roles []string
	for _, o := range colorOptions {
		raw, err := checked(o, &snap.Config)
		if err != nil {
			return nil, err
		}
		roles = append(roles, fmt.Sprintf("%q: %s", strings.TrimPrefix(o.key, colorsGroup+"."), raw))
	}
	if cur.Named != nil {
		if have, ok := cur.Named.Themes[name]; ok && have == snap.Config.Colors {
			return nil, nil
		}
	}
	return []edit{{path: []string{themesGroup, name}, value: "{" + strings.Join(roles, ", ") + "}"}}, nil
}

// replaceFile replaces path with data: it writes a temporary file beside it,
// syncs it, and renames it over the old one. The temporary file is removed on
// every failure.
func replaceFile(path string, data []byte, fsys files) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	perm := os.FileMode(0o644)
	if info, err := os.Stat(path); err == nil {
		perm = info.Mode().Perm()
	}
	tmp, err := os.CreateTemp(dir, ".config-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	_, err = tmp.Write(data)
	if err == nil {
		err = fsys.sync(tmp)
	}
	if cerr := tmp.Close(); err == nil {
		err = cerr
	}
	if err == nil {
		err = os.Chmod(tmp.Name(), perm)
	}
	if err == nil {
		err = fsys.rename(tmp.Name(), path)
	}
	return err
}
