package services

import "testing"

func TestParseShortcut(t *testing.T) {
	for _, input := range []string{"ctrl+shift+a", "Shift + Control + A"} {
		name, mods, key, err := ParseShortcut(input)
		if err != nil || name != "Control+Shift+A" || len(mods) != 2 || key != "A" {
			t.Fatalf("%s: %s %v %s %v", input, name, mods, key, err)
		}
	}
	for _, input := range []string{"A", "Control+Ctrl+A", "Bogus+A", "Ctrl+", "Ctrl+Thing"} {
		if _, _, _, err := ParseShortcut(input); err == nil {
			t.Fatalf("accepted %q", input)
		}
	}
}
