package keys

import "testing"

func TestReplyKey(t *testing.T) {
	tests := []struct {
		name   string
		preset string
		bind   map[string][]string
		key    string
		want   Action
		gone   string
	}{
		{"home", "home", nil, "a", Reply, ""},
		{"vim", "vim", nil, "a", Reply, ""},
		{"rebound", "home", map[string][]string{"reply": {"u"}}, "u", Reply, "a"},
		{"taken key is a clash, not a silent steal", "home", map[string][]string{"reply": {"r"}}, "", "", ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			km, err := FromConfig(tt.preset, tt.bind)
			if tt.key == "" {
				if err == nil {
					t.Fatal("binding reply to the key of mode was accepted")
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
}
