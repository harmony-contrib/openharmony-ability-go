package services

// NavigationTab describes one tab in a mobile bottom tab bar.
type NavigationTab struct {
	Title    string
	Symbol   string
	IconPNG  []byte
	Badge    string
	WindowID int
}

// NavigationBarItem describes a trailing button in the mobile top navigation bar.
type NavigationBarItem struct {
	ID      int
	Title   string
	Symbol  string
	IconPNG []byte
}

// NavigationStackScreen describes one page in a router's native navigation stack.
type NavigationStackScreen struct {
	Key   string
	Title string
}

// NavigationCallbacks receives user-driven navigation events from the host UI.
type NavigationCallbacks struct {
	TabSelected    func(windowID, index int)
	WindowPopped   func(windowID int)
	StackPopped    func(windowID, toDepth int)
	BarItemClicked func(windowID, itemID int)
}

// Navigation controls the mobile bottom tab bar and top navigation bar (`ohos.navigation`).
type Navigation interface {
	SetTabs(windowID int, tabs []NavigationTab, selected int) error
	SelectTab(windowID, index int) error
	SetTabBadge(windowID, index int, badge string) error
	SetTabTitle(windowID, index int, title string) error
	CloseTabs(windowID int) error
	SetBarItems(windowID int, items []NavigationBarItem) error
	SetStack(windowID int, screens []NavigationStackScreen, showRootBar bool) error
	PushWindow(parentWindowID, childWindowID int, title string, animated bool) error
	PopWindow(windowID int, animated bool) error
	WatchNavigation(callbacks NavigationCallbacks)
}
