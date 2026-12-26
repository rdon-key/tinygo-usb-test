package hostusb

import "testing"

func TestSupported(t *testing.T) {
	for _, tc := range []struct {
		vid, pid string
		want     bool
	}{
		{"2e8a", "000a", true},
		{"2341", "1002", true},
		{"2e8a", "0003", false},
		{"2341", "006d", false},
		{"cafe", "5a13", false},
	} {
		if got := Supported(tc.vid, tc.pid); got != tc.want {
			t.Errorf("Supported(%q, %q) = %t, want %t", tc.vid, tc.pid, got, tc.want)
		}
	}
}
