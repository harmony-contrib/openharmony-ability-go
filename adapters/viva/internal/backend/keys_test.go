package viva

import (
	"github.com/harmony-contrib/openharmony-ability-go/internal/host"
	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/gfx"
	"testing"
)

type inputPlatform struct{}

func (inputPlatform) Wake() error                       { return nil }
func (inputPlatform) SetTextInput(host.TextState) error { return nil }
func (inputPlatform) Capabilities() host.Capabilities   { return host.Capabilities{} }
func TestShortcutConsumesPressButPreservesRelease(t *testing.T) {
	s := host.New(inputPlatform{})
	var keys []app.BackendKeyEvent
	shortcuts := 0
	a := &Adapter{session: s, config: &app.BackendConfig{
		OnShortcut: func(e app.BackendKeyEvent) (app.BackendFrame, bool, error) {
			if e.Text != "a" {
				return app.BackendFrame{}, false, nil
			}
			shortcuts++
			if e.Modifiers&gfx.ModifierControl == 0 {
				t.Fatal("shortcut lost control modifier")
			}
			return app.BackendFrame{}, true, nil
		},
		OnKey: func(e app.BackendKeyEvent) (app.BackendFrame, error) {
			keys = append(keys, e)
			return app.BackendFrame{}, nil
		},
	}}
	for _, k := range []host.Key{{Code: 2072, Down: true}, {Code: 2017, Down: true}, {Code: 2017}, {Code: 2072}} {
		if err := a.Event(s, host.Event{Kind: host.KeyInput, Key: k}); err != nil {
			t.Fatal(err)
		}
	}
	if shortcuts != 1 || len(keys) != 3 || !keys[1].Release || keys[1].Text != "a" || keys[2].Modifiers != 0 {
		t.Fatalf("shortcuts=%d keys=%+v", shortcuts, keys)
	}
}
func TestNativeVerticalCaretUsesFrameworkLayout(t *testing.T) {
	s := host.New(inputPlatform{})
	var keys []gfx.Key
	var commands []app.BackendTextCommand
	a := &Adapter{session: s, config: &app.BackendConfig{OnKey: func(e app.BackendKeyEvent) (app.BackendFrame, error) {
		keys = append(keys, e.Key)
		return app.BackendFrame{}, nil
	}}, input: &app.BackendTextInput{OnEvent: func(e app.BackendTextEvent) (app.BackendTextState, error) {
		commands = append(commands, e.Command)
		return app.BackendTextState{}, nil
	}}}
	for _, direction := range []int{1, 2, 3, 4, 99} {
		if err := a.Event(s, host.Event{Kind: host.MoveCaret, Command: direction}); err != nil {
			t.Fatal(err)
		}
	}
	if len(keys) != 2 || keys[0] != gfx.KeyUp || keys[1] != gfx.KeyDown {
		t.Fatalf("vertical movement=%+v", keys)
	}
	if len(commands) != 2 || commands[0] != app.BackendTextMoveLeft || commands[1] != app.BackendTextMoveRight {
		t.Fatalf("horizontal movement=%+v", commands)
	}
}
