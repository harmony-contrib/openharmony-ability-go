//go:build mygo_host && !js

package mygo

import (
	"testing"

	backend "github.com/egoist/mygo/host"
	"github.com/harmony-contrib/openharmony-ability-go/internal/host"
	"github.com/harmony-contrib/openharmony-ability-go/internal/services"
)

type navWindowRecorder struct {
	surfaceEventRecorder
	focused int
	blurred int
	popped  int
	closed  int
}

func (n *navWindowRecorder) Focused() { n.focused++ }
func (n *navWindowRecorder) Blurred() { n.blurred++ }
func (n *navWindowRecorder) Closed()  { n.closed++ }
func (n *navWindowRecorder) Popped()  { n.popped++ }

type tabsRecorder struct {
	selected []int
}

func (r *tabsRecorder) TabSelected(i int) {
	r.selected = append(r.selected, i)
}

func TestEmbeddedWebViewUsesUnderlayAndHolePunchViewport(t *testing.T) {
	a, p, _ := adapterServices()
	p.DeviceKind = "2in1"

	// 1. Native surface window with an embedded WebView -> Underlay: true, Embedded: true.
	wh := &surfaceEventRecorder{}
	win, err := a.NewWindow(&backend.WindowOptions{Title: "Native", Surface: true, Width: 800, Height: 600}, wh)
	if err != nil {
		t.Fatal(err)
	}
	w := win.(*window)
	drain(t, a)

	wv, err := w.NewWebView(&backend.WindowOptions{Width: 400, Height: 300}, &windowEvents{})
	if err != nil {
		t.Fatal(err)
	}
	embeddedView := wv.(*webView)
	spec, ok := p.Web[embeddedView.id]
	if !ok {
		t.Fatalf("expected embedded webview %q in platform registry", embeddedView.id)
	}
	if !spec.Underlay || !spec.Embedded {
		t.Fatalf("embedded webview spec Underlay=%v Embedded=%v, want true/true", spec.Underlay, spec.Embedded)
	}

	// PlaceWebViews clips the embedded WebView and subtracts native UI Covers for hit-test holes.
	w.PlaceWebViews([]backend.WebViewPlacement{{
		WebView: wv,
		Frame:   backend.RectF{X: 100, Y: 80, W: 400, H: 300},
		Clip:    backend.RectF{X: 100, Y: 80, W: 400, H: 300},
		Covers:  []backend.RectF{{X: 200, Y: 130, W: 100, H: 100}},
	}})
	if p.Viewport.Frame != (services.WebViewRect{X: 100, Y: 80, Width: 400, Height: 300}) {
		t.Fatalf("unexpected viewport frame: %+v", p.Viewport.Frame)
	}
	if len(p.Viewport.InputRegions) != 4 {
		t.Fatalf("expected 4 uncovered input regions around modal cover, got %d (%+v)", len(p.Viewport.InputRegions), p.Viewport.InputRegions)
	}

	// 2. Fullscreen page window -> Underlay: false, Embedded: false (Tauri/fullscreen parity).
	a2, p2, _ := adapterServices()
	p2.DeviceKind = "2in1"
	pageWin, err := a2.NewWindow(&backend.WindowOptions{Title: "Page", Width: 800, Height: 600}, &windowEvents{})
	if err != nil {
		t.Fatal(err)
	}
	pw := pageWin.(*window)
	if pw.page == nil {
		t.Fatal("expected page webview")
	}
	pageSpec := p2.Web[pw.page.id]
	if pageSpec.Underlay || pageSpec.Embedded {
		t.Fatalf("fullscreen page spec Underlay=%v Embedded=%v, want false/false", pageSpec.Underlay, pageSpec.Embedded)
	}
}

func TestDesktop2in1DisablesMobileNavigation(t *testing.T) {
	a, p, _ := adapterServices()
	p.DeviceKind = "2in1"

	if !a.IsDesktop() || a.IsMobile() {
		t.Fatalf("2in1 IsDesktop=%v IsMobile=%v, want true/false", a.IsDesktop(), a.IsMobile())
	}
	if _, ok := a.Backend().(backend.NavigationBackend); ok {
		t.Fatal("2in1 Backend() unexpectedly implements NavigationBackend")
	}
	win, err := a.NewWindow(&backend.WindowOptions{Title: "Desktop", Surface: true}, &surfaceEventRecorder{})
	if err != nil {
		t.Fatal(err)
	}
	ss, ok := win.Surface().(backend.StackSurface)
	if !ok {
		t.Fatal("surface does not implement StackSurface")
	}
	if ss.CanStack() {
		t.Fatal("2in1 CanStack() = true, want false")
	}
}

func TestPhoneMobileNavigationTabsPushStackAndBarItems(t *testing.T) {
	a, p, _ := adapterServices()
	a.device = &leaseDevice{t: t}
	p.DeviceKind = "phone"
	if err := a.session.Attach(a); err != nil {
		t.Fatal(err)
	}
	if err := a.session.Dispatch(host.Event{
		Kind:     host.SurfaceCreated,
		WindowID: 0,
		Surface:  host.Surface{WindowID: 0, Width: 1080, Height: 2400, Scale: 3, Generation: 1},
	}); err != nil {
		t.Fatal(err)
	}

	if a.IsDesktop() || !a.IsMobile() {
		t.Fatalf("phone IsDesktop=%v IsMobile=%v, want false/true", a.IsDesktop(), a.IsMobile())
	}
	nb, ok := a.Backend().(backend.NavigationBackend)
	if !ok {
		t.Fatal("phone Backend() does not implement NavigationBackend")
	}

	homeRec := &navWindowRecorder{}
	homeWin, err := a.NewWindow(&backend.WindowOptions{Title: "Home", Surface: true}, homeRec)
	if err != nil {
		t.Fatal(err)
	}
	home := homeWin.(*window)

	webRec := &navWindowRecorder{}
	webWin, err := a.NewWindow(&backend.WindowOptions{Title: "Web"}, webRec)
	if err != nil {
		t.Fatal(err)
	}
	web := webWin.(*window)
	if !web.logical {
		t.Fatal("expected secondary mobile window to be logical (no OS sub-window)")
	}
	if web.page == nil || p.Web[web.page.id].WindowID != 0 {
		t.Fatalf("expected logical mobile page webview to attach to host window 0, got %+v", p.Web)
	}
	drain(t, a)

	// 1. NewTabs + Select + SetBadge + SetTitle + User TabSelected.
	tabsRec := &tabsRecorder{}
	tabBar, err := nb.NewTabs([]backend.Tab{
		{Title: "Home", Symbol: "house", Icon: []byte{1, 2, 3}, Window: homeWin},
		{Title: "Web", Symbol: "globe", Icon: []byte{4, 5, 6}, Window: webWin},
	}, tabsRec)
	if err != nil {
		t.Fatal(err)
	}
	if len(p.NavTabs) != 2 || p.NavTabs[0].Title != "Home" || p.NavTabs[1].WindowID != web.id || p.NavSelected != 0 {
		t.Fatalf("unexpected SetTabs state: tabs=%+v selected=%d", p.NavTabs, p.NavSelected)
	}
	if a.activeMobileWindow() != home {
		t.Fatalf("expected home active initially, got %+v", a.activeMobileWindow())
	}
	if !home.currentSurface().Valid() || web.currentSurface().Valid() {
		t.Fatalf("expected only active tab to own surface: home=%v web=%v", home.currentSurface().Valid(), web.currentSurface().Valid())
	}

	tabBar.SetBadge(1, "9")
	tabBar.SetTitle(1, "Browser")
	if p.NavTabs[1].Badge != "9" || p.NavTabs[1].Title != "Browser" {
		t.Fatalf("SetBadge/SetTitle did not update tab 1: %+v", p.NavTabs[1])
	}

	tabBar.Select(1)
	if p.NavSelected != 1 || a.activeMobileWindow() != web {
		t.Fatalf("Select(1) failed: selected=%d active=%v", p.NavSelected, a.activeMobileWindow())
	}
	if home.currentSurface().Valid() || !web.currentSurface().Valid() {
		t.Fatalf("expected web active after Select(1): home=%v web=%v", home.currentSurface().Valid(), web.currentSurface().Valid())
	}

	p.TriggerNavTabSelected(0, 0)
	drain(t, a)
	if a.activeMobileWindow() != home || len(tabsRec.selected) != 1 || tabsRec.selected[0] != 0 {
		t.Fatalf("user TabSelected(0) failed: active=%v events=%v", a.activeMobileWindow(), tabsRec.selected)
	}

	// 2. PushWindow + input routing + user WindowPopped + programmatic PopWindow.
	detailRec := &navWindowRecorder{}
	detailWin, err := a.NewWindow(&backend.WindowOptions{Title: "Detail", Surface: true}, detailRec)
	if err != nil {
		t.Fatal(err)
	}
	detail := detailWin.(*window)
	nb.PushWindow(homeWin, detailWin, true)
	if len(p.NavPushed) != 1 || p.NavPushed[0].Parent != home.id || p.NavPushed[0].Child != detail.id || p.NavPushed[0].Title != "Detail" {
		t.Fatalf("unexpected PushWindow record: %+v", p.NavPushed)
	}
	if a.activeMobileWindow() != detail || !p.BackAvailable {
		t.Fatalf("expected detail active with BackAvailable=true, got active=%v back=%v", a.activeMobileWindow(), p.BackAvailable)
	}

	// Pointer event on WindowID=0 must route to pushed child (detail), not root (home).
	homeBefore := len(homeRec.recorded)
	detailBefore := len(detailRec.recorded)
	if err := a.session.Dispatch(host.Event{
		Kind:     host.PointerInput,
		WindowID: 0,
		Pointer:  host.Pointer{Action: host.PointerDown, X: 50, Y: 60, Touch: true},
	}); err != nil {
		t.Fatal(err)
	}
	if len(homeRec.recorded) != homeBefore || len(detailRec.recorded) <= detailBefore {
		t.Fatalf("expected input routed to detail: home=%d->%d detail=%d->%d", homeBefore, len(homeRec.recorded), detailBefore, len(detailRec.recorded))
	}

	p.TriggerNavWindowPopped(detail.id)
	drain(t, a)
	if detailRec.popped != 1 || a.activeMobileWindow() != home {
		t.Fatalf("user WindowPopped failed: popped=%d active=%v", detailRec.popped, a.activeMobileWindow())
	}

	detail2Rec := &navWindowRecorder{}
	detail2Win, err := a.NewWindow(&backend.WindowOptions{Title: "Detail 2", Surface: true}, detail2Rec)
	if err != nil {
		t.Fatal(err)
	}
	detail2 := detail2Win.(*window)
	nb.PushWindow(homeWin, detail2Win, false)
	nb.PopWindow(detail2Win, true)
	if len(p.NavPopped) != 1 || p.NavPopped[0] != detail2.id || detail2Rec.popped != 1 || a.activeMobileWindow() != home {
		t.Fatalf("programmatic PopWindow failed: popped=%v count=%d active=%v", p.NavPopped, detail2Rec.popped, a.activeMobileWindow())
	}

	// 3. StackSurface (CanStack, StackMoves, SetStack, SurfaceStackPopped).
	ss := homeWin.Surface().(backend.StackSurface)
	if !ss.CanStack() || ss.StackMoves() {
		t.Fatalf("StackSurface CanStack=%v StackMoves=%v, want true/false", ss.CanStack(), ss.StackMoves())
	}
	ss.SetStack([]backend.StackScreen{{Key: 10, Title: "Root"}, {Key: 20, Title: "Sub"}})
	ss.StackShown()
	gotStack := p.NavStacks[home.id]
	if len(gotStack) != 2 || gotStack[0].Key != "10" || gotStack[1].Title != "Sub" || !p.BackAvailable {
		t.Fatalf("unexpected SetStack state: %+v back=%v", gotStack, p.BackAvailable)
	}
	p.TriggerNavStackPopped(home.id, 1)
	drain(t, a)
	foundStackPop := false
	for _, ev := range homeRec.recorded {
		if ev.Kind == backend.SurfaceStackPopped && ev.To == 1 {
			foundStackPop = true
		}
	}
	if !foundStackPop {
		t.Fatalf("expected SurfaceStackPopped(To=1) in %+v", homeRec.recorded)
	}

	// OwnScene windows cannot stack.
	ownSceneWin, err := a.NewWindow(&backend.WindowOptions{Title: "Own", Surface: true, OwnScene: true}, &surfaceEventRecorder{})
	if err != nil {
		t.Fatal(err)
	}
	if ownSceneWin.Surface().(backend.StackSurface).CanStack() {
		t.Fatal("OwnScene window CanStack() = true, want false")
	}

	// 4. DeviceBackend.SetBarItems + BarItemClicked dispatch.
	clicked := 0
	a.SetBarItems(homeWin, []backend.BarItem{
		{Title: "Add", Symbol: "plus"},
		{Title: "Share", Icon: []byte{7, 8}, OnClick: func() { clicked++ }},
	})
	if len(p.NavBarItems[home.id]) != 2 || p.NavBarItems[home.id][1].ID != 2 || p.NavBarItems[home.id][1].Title != "Share" {
		t.Fatalf("unexpected NavBarItems: %+v", p.NavBarItems[home.id])
	}
	p.TriggerNavBarItemClicked(home.id, 2)
	drain(t, a)
	if clicked != 1 {
		t.Fatalf("bar item OnClick called %d times, want 1", clicked)
	}

	// 5. CloseTabs cleanup.
	tabBar.Close()
	if p.NavTabsClosed != 1 {
		t.Fatalf("NavTabsClosed = %d, want 1", p.NavTabsClosed)
	}
}
