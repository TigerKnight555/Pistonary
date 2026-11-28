package selfupdate

import "testing"

func TestValidTag(t *testing.T) {
	ok := []string{"v2.0.0", "v10.20.30", "v0.0.1"}
	bad := []string{"", "2.0.0", "v2.0", "v2.0.0-rc1", "v1-legacy", "v02.0.0", "v2.0.0;rm -rf", "v2.0.0\n", "v1234567.0.0"}
	for _, s := range ok {
		if !ValidTag(s) {
			t.Errorf("%q sollte gültig sein", s)
		}
	}
	for _, s := range bad {
		if ValidTag(s) {
			t.Errorf("%q sollte ungültig sein", s)
		}
	}
}

func TestNewer(t *testing.T) {
	cases := []struct {
		cand, cur string
		want      bool
	}{
		{"v2.0.1", "v2.0.0", true},
		{"v2.1.0", "v2.0.9", true},
		{"v10.0.0", "v9.9.9", true},
		{"v2.0.0", "v2.0.0", false},
		{"v1.9.0", "v2.0.0", false},
		{"v2.0.0", "dev", true},
		{"v1-legacy", "v2.0.0", false},
		{"v2.0.0-rc1", "dev", false},
	}
	for _, c := range cases {
		if got := Newer(c.cand, c.cur); got != c.want {
			t.Errorf("Newer(%q, %q) = %v, erwartet %v", c.cand, c.cur, got, c.want)
		}
	}
}
