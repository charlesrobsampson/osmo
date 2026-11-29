package keys

import "testing"

func TestLabelKeys(t *testing.T) {
	tests := []struct {
		name   string
		preset string
		bind   map[string][]string
		key    string
		want   Action
		gone   string
	}{
		{"home right", "home", nil, "c", LabelRight, ""},
		{"home wrong", "home", nil, "x", LabelWrong, ""},
		{"vim right", "vim", nil, "c", LabelRight, ""},
		{"vim wrong", "vim", nil, "x", LabelWrong, ""},
		{"rebound", "home", map[string][]string{"label_wrong": {"u"}}, "u", LabelWrong, "x"},
		{"the reply key is untouched", "home", nil, "a", Reply, ""},
		{"taken key is a clash", "home", map[string][]string{"label_right": {"a"}}, "", "", ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			km, err := FromConfig(tt.preset, tt.bind)
			if tt.key == "" {
				if err == nil {
					t.Fatal("binding a label to the reply key was accepted")
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if km[tt.key] != tt.want {
				t.Errorf("%q does %q, want %q", tt.key, km[tt.key], tt.want)
			}
			if tt.gone != "" && km[tt.gone] != "" {
				t.Errorf("%q still does %q", tt.gone, km[tt.gone])
			}
		})
	}
	if c := Clashes(); len(c) > 0 {
		t.Errorf("clashes: %v", c)
	}
}
