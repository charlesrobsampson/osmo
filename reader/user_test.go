package reader

import (
	"errors"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/charlesrobsampson/osmo/internal/config"
	"github.com/charlesrobsampson/osmo/internal/state"
)

func writeConfig(t *testing.T, text string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "config.json")
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestOptionsFromConfig(t *testing.T) {
	const full = `{
	// comments are fine
	"wpm": 420,
	"mode": "ticker",
	"preset": "dash",
	"color": "always",
	"save_seconds": 5,
	"comma_mult": 2.5,
	"clause_mult": 3,
	"block_seconds": 20,
	"blocks": {"table": "skip"},
	"colors": {"pivot": 9, "word": 7},
	"keys": {"preset": "home", "bind": {"quit": ["Q"]}}
}`
	got, err := OptionsFromConfig(writeConfig(t, full))
	if err != nil {
		t.Fatal(err)
	}
	if got.WPM != 420 || got.Mode != "ticker" || got.Preset != "dash" || !got.Color || got.SaveEvery != 5*time.Second {
		t.Errorf("settings %+v", got)
	}
	if got.Pacing == nil || got.Pacing.CommaMult != 2.5 || got.Pacing.ClauseMult != 3 || got.Pacing.BlockSeconds != 20 {
		t.Errorf("pacing %+v", got.Pacing)
	}
	if got.Pacing.SentenceMult != 2 {
		t.Errorf("a setting the file leaves out keeps osmo's default, got %+v", got.Pacing)
	}
	if want := map[string]string{"table": "skip", "code": "pause", "image": "pause", "diagram": "pause"}; !reflect.DeepEqual(got.Blocks, want) {
		t.Errorf("blocks %v, want %v", got.Blocks, want)
	}
	if got.Theme == nil || got.Theme.Pivot != 9 || got.Theme.Word != 7 {
		t.Errorf("theme %+v", got.Theme)
	}
	if got.KeyPreset != "home" || !reflect.DeepEqual(got.Keys, map[string][]string{"quit": {"Q"}}) {
		t.Errorf("keys %q %v", got.KeyPreset, got.Keys)
	}
}

func TestOptionsFromConfigMissingFileIsTheDefaults(t *testing.T) {
	got, err := OptionsFromConfig(filepath.Join(t.TempDir(), "none.json"))
	if err != nil {
		t.Fatal(err)
	}
	def := config.Default()
	if got.WPM != def.WPM || got.Mode != def.Mode || got.Preset != def.Preset || got.Color || len(got.Keys) != 0 {
		t.Errorf("defaults %+v", got)
	}
	if _, err := FromString(guide, got); err != nil {
		t.Errorf("the defaults do not build a reader: %v", err)
	}
}

func TestOptionsFromConfigErrors(t *testing.T) {
	tests := []struct {
		name, text string
		want       []string
	}{
		{"unknown key", "{\n\"wpm\": 300,\n\"wmp\": 5\n}", []string{"config.json:3", "wmp"}},
		{"bad value", "{\n\"wpm\": \"fast\"\n}", []string{"config.json:2", "wpm"}},
		{"syntax", "{\n\"wpm\": 300,,\n}", []string{"config.json:2"}},
		{"unknown action", `{"keys": {"bind": {"fly": ["f"]}}}`, []string{"config file: keys", "fly"}},
		{"key clash", `{"keys": {"bind": {"quit": ["space"]}}}`, []string{"config file: keys"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := OptionsFromConfig(writeConfig(t, tt.text))
			if err == nil {
				t.Fatal("no error")
			}
			for _, w := range tt.want {
				if !strings.Contains(err.Error(), w) {
					t.Errorf("error %q lacks %q", err, w)
				}
			}
			var e *config.Error
			if tt.want[0] != "config file: keys" && !errors.As(err, &e) {
				t.Errorf("error %T is not the config error osmo prints", err)
			}
		})
	}
}

func TestOptionsFromEnv(t *testing.T) {
	home, xdg := t.TempDir(), t.TempDir()
	put := func(dir, text string) {
		t.Helper()
		if err := os.MkdirAll(filepath.Join(dir, "osmo"), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "osmo", "config.json"), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.MkdirAll(filepath.Join(home, ".config"), 0o755); err != nil {
		t.Fatal(err)
	}
	put(filepath.Join(home, ".config"), `{"wpm": 111}`)
	put(xdg, `{"wpm": 222, "color": "auto"}`)
	okHome := func() (string, error) { return home, nil }
	noHome := func() (string, error) { return "", errors.New("no home") }
	env := func(m map[string]string) func(string) string { return func(k string) string { return m[k] } }

	tests := []struct {
		name  string
		env   map[string]string
		home  func() (string, error)
		wpm   int
		color bool
	}{
		{"home fallback", nil, okHome, 111, false},
		{"xdg wins", map[string]string{"XDG_CONFIG_HOME": xdg, "TERM": "xterm"}, okHome, 222, true},
		{"unset TERM is plain", map[string]string{"XDG_CONFIG_HOME": xdg}, okHome, 222, false},
		{"relative xdg is ignored", map[string]string{"XDG_CONFIG_HOME": "rel"}, okHome, 111, false},
		{"xdg without home", map[string]string{"XDG_CONFIG_HOME": xdg, "TERM": "xterm"}, noHome, 222, true},
		{"no home and no xdg is the defaults", nil, noHome, 300, false},
		{"NO_COLOR turns auto off", map[string]string{"XDG_CONFIG_HOME": xdg, "TERM": "xterm", "NO_COLOR": "1"}, okHome, 222, false},
		{"dumb terminal turns auto off", map[string]string{"XDG_CONFIG_HOME": xdg, "TERM": "dumb"}, okHome, 222, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := OptionsFromEnv(env(tt.env), tt.home)
			if err != nil {
				t.Fatal(err)
			}
			if got.WPM != tt.wpm || got.Color != tt.color {
				t.Errorf("wpm %d color %v, want %d %v", got.WPM, got.Color, tt.wpm, tt.color)
			}
		})
	}

	t.Run("color setting beats the environment", func(t *testing.T) {
		for setting, want := range map[string]bool{"always": true, "never": false} {
			put(xdg, `{"color": "`+setting+`"}`)
			got, err := OptionsFromEnv(env(map[string]string{"XDG_CONFIG_HOME": xdg, "NO_COLOR": "1", "TERM": "dumb"}), okHome)
			if err != nil || got.Color != want {
				t.Errorf("%s: color %v err %v", setting, got.Color, err)
			}
		}
	})
}

func TestOverHostWinsWhatItSets(t *testing.T) {
	clk := newClock()
	store := &memStore{}
	user := Options{
		WPM: 400, Mode: "ticker", Preset: "dash", KeyPreset: "home", SaveEvery: 9 * time.Second,
		Keys:   map[string][]string{"quit": {"Q"}, "play": {"p"}},
		Theme:  &Theme{Pivot: 9},
		Pacing: &Pacing{CommaMult: 2},
		Blocks: map[string]string{"table": "skip", "code": "skip"},
		Color:  true,
	}
	t.Run("every field the host sets survives", func(t *testing.T) {
		host := reflect.New(reflect.TypeFor[Options]()).Elem()
		for i := range host.NumField() {
			f := host.Field(i)
			switch f.Kind() {
			case reflect.String:
				f.SetString("x")
			case reflect.Bool:
				f.SetBool(true)
			case reflect.Int, reflect.Int64:
				f.SetInt(7)
			case reflect.Map:
				f.Set(reflect.MakeMap(f.Type()))
				f.SetMapIndex(reflect.ValueOf("a"), reflect.Zero(f.Type().Elem()))
				if f.Type().Elem().Kind() == reflect.String {
					f.SetMapIndex(reflect.ValueOf("a"), reflect.ValueOf("b"))
				} else {
					f.SetMapIndex(reflect.ValueOf("a"), reflect.ValueOf([]string{"b"}))
				}
			case reflect.Pointer:
				f.Set(reflect.New(f.Type().Elem()))
			case reflect.Func:
				f.Set(reflect.MakeFunc(f.Type(), func([]reflect.Value) []reflect.Value {
					out := make([]reflect.Value, f.Type().NumOut())
					for i := range out {
						out[i] = reflect.Zero(f.Type().Out(i))
					}
					return out
				}))
			case reflect.Interface:
				f.Set(reflect.ValueOf(map[string]any{"Store": &memStore{}, "Clock": newClock()}[host.Type().Field(i).Name]))
			}
		}
		h := host.Interface().(Options)
		got := h.Over(Options{})
		for i := range host.NumField() {
			name := host.Type().Field(i).Name
			switch name {
			case "Color", "Plain": // Plain wins over Color
				continue
			case "Store", "Clock", "OsmoProgramTune", "Clipboard", "Viewer", "ImageResolver":
				if reflect.ValueOf(got).Field(i).IsNil() {
					t.Errorf("%s lost", name)
				}
				continue
			}
			if !reflect.DeepEqual(reflect.ValueOf(got).Field(i).Interface(), reflect.ValueOf(h).Field(i).Interface()) {
				t.Errorf("%s lost", name)
			}
		}
	})

	tests := []struct {
		name  string
		host  Options
		check func(Options) string
	}{
		{"nothing set keeps the user's", Options{}, func(o Options) string {
			if !reflect.DeepEqual(o, user) {
				return "differs from the user's options"
			}
			return ""
		}},
		{"scalars", Options{WPM: 100, Mode: "page", Preset: "bare", ID: "x", Key: "k", SaveEvery: time.Second}, func(o Options) string {
			if o.WPM != 100 || o.Mode != "page" || o.Preset != "bare" || o.ID != "x" || o.Key != "k" || o.SaveEvery != time.Second {
				return "host scalars lost"
			}
			if o.KeyPreset != "home" {
				return "unset preset not taken from the user"
			}
			return ""
		}},
		{"key preset", Options{KeyPreset: "vim"}, func(o Options) string {
			if o.KeyPreset != "vim" || o.Keys["quit"][0] != "Q" {
				return "host preset must win and the user's overrides stay"
			}
			return ""
		}},
		{"keys per action", Options{Keys: map[string][]string{"quit": {"x"}}}, func(o Options) string {
			if !reflect.DeepEqual(o.Keys, map[string][]string{"quit": {"x"}, "play": {"p"}}) {
				return "keys not merged per action"
			}
			return ""
		}},
		{"empty list unbinds", Options{Keys: map[string][]string{"play": {}}}, func(o Options) string {
			if v, ok := o.Keys["play"]; !ok || len(v) != 0 {
				return "the host's empty list must unbind"
			}
			return ""
		}},
		{"theme and pacing replace whole", Options{Theme: &Theme{Word: 3}, Pacing: &Pacing{ClauseMult: 4}}, func(o Options) string {
			if *o.Theme != (Theme{Word: 3}) || *o.Pacing != (Pacing{ClauseMult: 4}) {
				return "theme or pacing merged field by field"
			}
			return ""
		}},
		{"blocks per kind", Options{Blocks: map[string]string{"table": "pause"}}, func(o Options) string {
			if !reflect.DeepEqual(o.Blocks, map[string]string{"table": "pause", "code": "skip"}) {
				return "blocks not merged per kind"
			}
			return ""
		}},
		{"color on stays on", Options{Color: true}, func(o Options) string {
			if !o.Color {
				return "color lost"
			}
			return ""
		}},
		{"plain beats the user's color", Options{Plain: true}, func(o Options) string {
			if o.Color || !o.Plain {
				return "plain did not turn color off"
			}
			return ""
		}},
		{"plain beats the host's own color", Options{Color: true, Plain: true}, func(o Options) string {
			if o.Color {
				return "plain lost to color"
			}
			return ""
		}},
		{"host-only fields", Options{Clock: clk, Store: store, Mouse: true, KeyRelease: true}, func(o Options) string {
			if o.Clock != clk || o.Store != store || !o.Mouse || !o.KeyRelease {
				return "host-only fields lost"
			}
			return ""
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			before := reflect.ValueOf(user).Interface()
			got := tt.host.Over(user)
			if msg := tt.check(got); msg != "" {
				t.Error(msg)
			}
			if !reflect.DeepEqual(user, before) || user.Keys["quit"][0] != "Q" || len(user.Blocks) != 2 {
				t.Error("Over changed the user's options")
			}
		})
	}
}

func TestOverWorksOnACopyOfTheMaps(t *testing.T) {
	user := Options{Keys: map[string][]string{"quit": {"Q"}}}
	got := Options{}.Over(user)
	got.Keys["quit"] = []string{"z"}
	if user.Keys["quit"][0] != "Q" {
		t.Error("the merged map is the user's own")
	}
}

func TestPlainTurnsColorOff(t *testing.T) {
	user := Options{Color: true}
	r := sized(t, Options{Plain: true}.Over(user), guide)
	if strings.Contains(r.Render(), "\x1b[") {
		t.Error("escape sequences in a plain reader")
	}
	if !strings.Contains(sized(t, user, guide).Render(), "\x1b[") {
		t.Error("the user's color is not drawn")
	}
}

// A reader built from the user's file does what the file says, and a key the
// host rebinds beats the user's.
func TestUserConfigInEffect(t *testing.T) {
	user, err := OptionsFromConfig(writeConfig(t, `{"wpm": 600, "comma_mult": 5, "keys": {"bind": {"quit": ["Q"]}}}`))
	if err != nil {
		t.Fatal(err)
	}
	play := func(t *testing.T, o Options) time.Duration {
		t.Helper()
		clk := newClock()
		o.Clock = clk
		r := sized(t, o, "one, two three")
		r.Focus()
		h := newHost(t, r)
		h.press(" ")
		waitTimer(t, clk)
		return clk.Pending()[0]
	}
	if got, want := play(t, user), time.Minute/600*5; got != want {
		t.Errorf("first word shown for %v, want %v", got, want)
	}

	quitKey := func(o Options, key string) []string {
		r := sized(t, o, guide)
		r.Focus()
		h := newHost(t, r)
		h.press(key)
		var reasons []string
		for _, m := range h.got(DoneMsg{}) {
			reasons = append(reasons, fmt.Sprint(m.(DoneMsg).Reason))
		}
		return reasons
	}
	if got := quitKey(user, "Q"); len(got) != 1 {
		t.Errorf("the user's quit key sent %d done messages, want 1", len(got))
	}
	host := Options{Keys: map[string][]string{"quit": {"u"}}}.Over(user)
	if got := quitKey(host, "Q"); len(got) != 0 {
		t.Error("the user's quit key still works after the host rebound it")
	}
	if got := quitKey(host, "u"); len(got) != 1 {
		t.Error("the host's quit key does not work")
	}
}

func TestUserStoreIsTheStoreOsmoUses(t *testing.T) {
	dir := t.TempDir()
	get := func(m map[string]string) func(string) string { return func(k string) string { return m[k] } }
	state := filepath.Join(dir, "state")
	osmoDir := filepath.Join(state, "osmo")
	store := UserStoreFrom(get(map[string]string{"XDG_STATE_HOME": state}), nil)
	if store == nil {
		t.Fatal("no store")
	}

	doc := filepath.Join(dir, "plan.md")
	if err := os.WriteFile(doc, []byte(guide), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := store.Save(doc, Position{Pos: 3, WPM: 250}); err != nil {
		t.Fatal(err)
	}
	if got, ok := store.Load(doc, 100); !ok || got != (Position{3, 250}) {
		t.Errorf("round trip gave %+v %v", got, ok)
	}
	// What osmo reads: a state.Store on the same directory.
	if r := (&osmoStore{osmoDir}).load(doc); r.Pos != 3 || r.WPM != 250 {
		t.Errorf("osmo's store reads %+v", r)
	}
	// And what osmo wrote is read back.
	if err := (&osmoStore{osmoDir}).save(doc, 7, 300); err != nil {
		t.Fatal(err)
	}
	if got, _ := store.Load(doc, 100); got.Pos != 7 {
		t.Errorf("osmo's position not read, got %+v", got)
	}

	t.Run("another spelling of the path is the same entry", func(t *testing.T) {
		link := filepath.Join(dir, "link.md")
		if err := os.Symlink(doc, link); err != nil {
			t.Skip("no symlinks")
		}
		if got, _ := store.Load(link, 100); got.Pos != 7 {
			t.Errorf("symlink read %+v", got)
		}
		t.Chdir(dir)
		if got, _ := store.Load("plan.md", 100); got.Pos != 7 {
			t.Errorf("relative path read %+v", got)
		}
	})
	t.Run("a reader opened from a path shares the place", func(t *testing.T) {
		r, err := FromPath(doc, Options{Store: store})
		if err != nil {
			t.Fatal(err)
		}
		if r.Pos() != 7 {
			t.Errorf("opened at %d, want 7", r.Pos())
		}
	})
}

func TestUserStoreWithoutAHome(t *testing.T) {
	none := func() (string, error) { return "", errors.New("no home") }
	get := func(string) string { return "" }
	if s := UserStoreFrom(get, none); s != nil {
		t.Errorf("got a store %v with no place to keep it", s)
	}
	home := t.TempDir()
	s := UserStoreFrom(get, func() (string, error) { return home, nil })
	if err := s.Save("k", Position{Pos: 1}); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(home, ".local", "state", "osmo")); err != nil {
		t.Errorf("not under the home's state directory: %v", err)
	}
	if rel := UserStoreFrom(func(string) string { return "rel" }, none); rel != nil {
		t.Error("a relative XDG_STATE_HOME was used")
	}
}

func TestNewReadsNeitherHomeNorEnvironment(t *testing.T) {
	t.Setenv("HOME", filepath.Join(t.TempDir(), "unused"))
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	r := sized(t, Options{}, guide)
	if !strings.Contains(r.Render(), "300 wpm") {
		t.Error("a reader built without user options is not the plain default")
	}
}

// osmoStore is what cmd/osmo does with the same directory.
type osmoStore struct{ dir string }

func (o *osmoStore) load(path string) state.Resume {
	return (&state.Store{Dir: o.dir}).Load(path, 100)
}

func (o *osmoStore) save(path string, pos, wpm int) error {
	return (&state.Store{Dir: o.dir}).Save(path, state.Resume{Pos: pos, WPM: wpm})
}

// The environment and the home directory are read in UserOptions and
// UserStore only, never in New or anywhere else in the component.
func TestEnvironmentIsReadOnlyInTheUserFunctions(t *testing.T) {
	files, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatal(err)
	}
	reads := map[string]bool{"Getenv": true, "LookupEnv": true, "Environ": true, "UserHomeDir": true, "UserConfigDir": true, "UserCacheDir": true, "Getwd": true}
	for _, f := range files {
		if strings.HasSuffix(f, "_test.go") {
			continue
		}
		parsed, err := parser.ParseFile(token.NewFileSet(), f, nil, 0)
		if err != nil {
			t.Fatal(err)
		}
		for _, decl := range parsed.Decls {
			fn, ok := decl.(*ast.FuncDecl)
			if !ok {
				continue
			}
			ast.Inspect(fn, func(n ast.Node) bool {
				sel, ok := n.(*ast.SelectorExpr)
				if !ok {
					return true
				}
				if pkg, ok := sel.X.(*ast.Ident); ok && pkg.Name == "os" && reads[sel.Sel.Name] && fn.Name.Name != "UserOptions" && fn.Name.Name != "UserStore" {
					t.Errorf("%s: %s uses os.%s", f, fn.Name.Name, sel.Sel.Name)
				}
				return true
			})
		}
	}
}
