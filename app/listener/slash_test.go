package listener

import "testing"

func TestBuildConsoleCommand(t *testing.T) {
	cases := map[string]string{
		"base tags add foo": "; base tags add foo",
		"  ping  ":          "; ping",
		"":                  "; --help",
		"   ":               "; --help",
	}
	for input, want := range cases {
		if got := BuildConsoleCommand(";", input); got != want {
			t.Errorf("BuildConsoleCommand(%q) = %q, want %q", input, got, want)
		}
	}
}
