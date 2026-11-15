package services

// CursorState changes global visibility only after this application hid the
// pointer. Ordinary cursor styles do not require global visibility support.
// Apply is serialized on the host application thread, like window operations.
type CursorState struct {
	hidden   bool
	style    int
	hasStyle bool
}

func (s *CursorState) Apply(system interface{ WindowOperation(WindowRequest) error }, hidden bool, style int) error {
	if hidden != s.hidden {
		if err := system.WindowOperation(WindowRequest{Action: WindowCursorVisible, On: !hidden}); err != nil {
			return err
		}
		s.hidden = hidden
	}
	if hidden || s.hasStyle && s.style == style {
		return nil
	}
	if err := system.WindowOperation(WindowRequest{Action: WindowCursor, A: style}); err != nil {
		return err
	}
	s.style, s.hasStyle = style, true
	return nil
}

// InvalidateStyle forces the next preset after a custom cursor to be applied.
func (s *CursorState) InvalidateStyle() { s.hasStyle = false }
