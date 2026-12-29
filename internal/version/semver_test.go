package version

import "testing"

func TestCompare(t *testing.T) {
	cases := []struct {
		a, b       string
		devIsOlder bool
		want       int
	}{
		{"v1.2.3", "v1.2.3", true, 0},
		{"1.2.3", "v1.2.3", true, 0},
		{"v1.2.3", "v1.2.4", true, -1},
		{"v1.2.10", "v1.2.9", true, 1},
		{"v2.0.0", "v1.9.9", true, 1},
		{"v1.2.3-7-gabc1234", "v1.2.3", true, 1},
		{"v1.2.3-7-gabc1234-dirty", "v1.2.4", false, -1},
		{"v1.2.3-rc.1", "v1.2.3", true, -1},
		{"v1.2.3-rc.2", "v1.2.3-rc.10", false, -1},
		{"v1.2.3-alpha.1", "v1.2.3-beta.1", true, -1},
		{"dev", "v0.1.0", true, -1},
		{"v0.1.0", "dev", true, 1},
		{"dev", "v1.2.0", false, 0},
		{"dev-dirty", "v1.2.0", false, 0},
		{"v1.1.0", "dev", false, 0},
		{"", "v1.0.0", true, -1},
		{"", "v1.0.0", false, 0},
	}
	for _, tc := range cases {
		if got := Compare(tc.a, tc.b, tc.devIsOlder); got != tc.want {
			t.Errorf("Compare(%q, %q, devIsOlder=%v) = %d, want %d", tc.a, tc.b, tc.devIsOlder, got, tc.want)
		}
	}
}
