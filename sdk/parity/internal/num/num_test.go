package num

import "testing"

func TestEqual(t *testing.T) {
	for _, p := range [][2]string{
		{"1", "1.0"}, {"1", "10e-1"}, {"1200", "1.2E+3"}, {"0", "0.00"}, {"0", "0e9"}, {"-0.0", "-0"}, {"0.05", "5e-2"},
		{"1e100000000000000000000", "10e99999999999999999999"}, {"123456789012345678901234567890", "123456789012345678901234567890.0"},
	} {
		if !Equal(p[0], p[1]) {
			t.Errorf("%s and %s: %s, %s, want equal", p[0], p[1], Canonical(p[0]), Canonical(p[1]))
		}
	}
	for _, p := range [][2]string{
		{"9007199254740993", "9007199254740992"}, {"0.1", "0.10000000000000001"}, {"-0.0", "0"}, {"1", "-1"}, {"5e-324", "0"},
		{"1e400", "1e401"}, {"NaN", "0"}, {"12", "1.2"}, {"0.05", "0.5"}, {"1e41", "1e40"},
	} {
		if Equal(p[0], p[1]) {
			t.Errorf("%s and %s are both %s, want different", p[0], p[1], Canonical(p[0]))
		}
	}
	for in, want := range map[string]string{"800.0": "800", "0.0500": "0.05", "-12.50": "-12.5", "1e-3": "0.001", "2e50": "2e50"} {
		if got := Canonical(in); got != want {
			t.Errorf("Canonical(%s) = %s, want %s", in, got, want)
		}
	}
}
