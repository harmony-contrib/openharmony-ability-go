package services

import (
	"fmt"
	"strings"
)

// ParseShortcut normalizes modifier aliases and validates the native key names.
// The canonical string is also the identity used for registration and callbacks.
func ParseShortcut(shortcut string) (canonical string, modifiers []string, key string, err error) {
	parts := strings.Split(shortcut, "+")
	if len(parts) < 2 {
		return "", nil, "", fmt.Errorf("ability: shortcut requires a modifier and key")
	}
	seen := make(map[string]bool)
	for _, raw := range parts[:len(parts)-1] {
		var m string
		switch strings.ToLower(strings.TrimSpace(raw)) {
		case "ctrl", "control":
			m = "Control"
		case "shift":
			m = "Shift"
		case "alt", "option":
			m = "Alt"
		case "super", "meta", "cmd", "command":
			m = "Super"
		default:
			return "", nil, "", fmt.Errorf("ability: invalid shortcut modifier %q", raw)
		}
		if seen[m] {
			return "", nil, "", fmt.Errorf("ability: duplicate shortcut modifier %q", m)
		}
		seen[m] = true
	}
	for _, m := range []string{"Control", "Shift", "Alt", "Super"} {
		if seen[m] {
			modifiers = append(modifiers, m)
		}
	}
	key = strings.TrimSpace(parts[len(parts)-1])
	if len(key) == 1 {
		key = strings.ToUpper(key)
	}
	valid := len(key) == 1 && ((key[0] >= 'A' && key[0] <= 'Z') || (key[0] >= '0' && key[0] <= '9'))
	for i := 1; i <= 24; i++ {
		if strings.EqualFold(key, fmt.Sprintf("F%d", i)) {
			key = fmt.Sprintf("F%d", i)
			valid = true
		}
	}
	for _, k := range []string{"Space", "Enter", "Tab", "Escape", "Backspace", "Delete", "Insert", "Home", "End", "PageUp", "PageDown", "ArrowUp", "ArrowDown", "ArrowLeft", "ArrowRight"} {
		if strings.EqualFold(key, k) {
			key, valid = k, true
		}
	}
	if !valid {
		return "", nil, "", fmt.Errorf("ability: invalid shortcut key %q", key)
	}
	return strings.Join(append(append([]string{}, modifiers...), key), "+"), modifiers, key, nil
}
