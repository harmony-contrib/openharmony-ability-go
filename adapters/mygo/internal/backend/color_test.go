//go:build mygo_custom_backend && !js

package mygo

import (
	"errors"
	"reflect"
	"sync/atomic"
	"testing"

	"github.com/egoist/mygo/backend/gles"
	"github.com/egoist/mygo/backend/render"
	"github.com/egoist/mygo/backend/scene"
	"github.com/harmony-contrib/openharmony-ability-go/internal/gpu"
	"github.com/harmony-contrib/openharmony-ability-go/internal/host"
	"github.com/harmony-contrib/openharmony-ability-go/internal/services"
)

type colorDevice struct {
	*leaseDevice
	identity           uintptr
	shared             bool
	attempts           []gpu.ColorSpace
	contexts, released []uintptr
	failColor          gpu.ColorSpace
	failDraw           bool
}

func (d *colorDevice) BeginColorGLES(s host.Surface, color gpu.ColorSpace) error {
	d.attempts = append(d.attempts, color)
	if color != gpu.ColorSRGB && color == d.failColor {
		return gpu.ErrColorUnavailable
	}
	if err := d.leaseDevice.BeginGLES(s); err != nil {
		return err
	}
	d.identity = 1
	if !d.shared && color == gpu.ColorBT2020PQ {
		d.identity = 2
	}
	return nil
}
func (d *colorDevice) BeginGLES(s host.Surface) error { return d.BeginColorGLES(s, gpu.ColorSRGB) }
func (d *colorDevice) GLESIdentity() uintptr {
	if d.active {
		return d.identity
	}
	return 0
}
func (d *colorDevice) BeginGLESContext(id uintptr) error {
	if d.active || (id != 1 && id != 2) {
		d.t.Fatal("invalid resource context", id)
	}
	d.active, d.identity = true, id
	d.contexts = append(d.contexts, id)
	return nil
}

type colorTarget struct {
	d      *colorDevice
	id     uintptr
	output gles.ColorOutput
}

func (c *colorTarget) SetOutput(output gles.ColorOutput) error { c.output = output; return nil }
func (c *colorTarget) Render(*render.Scene) error {
	if !c.d.active || c.d.identity != c.id {
		c.d.t.Fatal("draw in wrong context")
	}
	if c.d.failDraw && c.output.Encoding != gles.ColorSRGB {
		return errors.New("float upload failed")
	}
	return nil
}
func (c *colorTarget) Release() {
	if !c.d.active || c.d.identity != c.id {
		c.d.t.Fatal("release in wrong context")
	}
	c.d.released = append(c.d.released, c.id)
}
func (c *colorTarget) Capture(*render.Scene) (int, int, []byte, error) {
	if !c.d.active || c.d.identity != c.id {
		c.d.t.Fatal("capture in wrong context")
	}
	return 1, 1, []byte{10, 20, 30, 255}, nil
}

type colorPlatform struct {
	*ratePlatform
	d            *colorDevice
	info         map[int64]services.DisplayColorInfo
	colorQueries []int64
}

func (p *colorPlatform) Displays() ([]services.Display, error) {
	if p.d.active {
		p.d.t.Fatal("display IPC under GL lease")
	}
	return p.ratePlatform.Displays()
}
func (p *colorPlatform) DisplayColor(id int64) (services.DisplayColorInfo, error) {
	if p.d.active {
		p.d.t.Fatal("color IPC under GL lease")
	}
	p.colorQueries = append(p.colorQueries, id)
	return p.info[id], nil
}
func colorFixture(t *testing.T) (*window, *colorPlatform, *colorDevice, *leasedRenderer) {
	t.Helper()
	a, base, w := desktopAdapter()
	d := &colorDevice{leaseDevice: &leaseDevice{t: t}}
	p := &colorPlatform{ratePlatform: &ratePlatform{desktopPlatform: base, ids: map[int]int64{0: 2}}, d: d, info: map[int64]services.DisplayColorInfo{}}
	a.device, a.session = d, host.New(p)
	w.surface = host.Surface{Width: 16, Height: 16, Generation: 1, Scale: 1}
	w.handler = &rateWindowEvents{}
	rr, err := newLeasedRenderer(w, func() (render.Renderer, error) { return &colorTarget{d: d, id: d.GLESIdentity()}, nil })
	if err != nil {
		t.Fatal(err)
	}
	r := rr.(*leasedRenderer)
	t.Cleanup(r.Release)
	return w, p, d, r
}
func wideScene() *render.Scene {
	return &render.Scene{Width: 16, Height: 16, Wide: []scene.WideColors{{}}}
}
func fullColor() services.DisplayColorInfo {
	return services.DisplayColorInfo{ColorSpacesKnown: true, HDRFormatsKnown: true, ColorSpaces: []uint32{3, 9, 10}, HDRFormats: []uint32{2}}
}

func TestColorWindowContextSwitchCaptureAndRelease(t *testing.T) {
	for _, shared := range []bool{false, true} {
		t.Run(map[bool]string{false: "separate", true: "shared"}[shared], func(t *testing.T) {
			w, p, d, r := colorFixture(t)
			d.shared = shared
			info := fullColor()
			info.ColorSpaces = []uint32{3}
			p.info[2] = info
			if err := r.Render(wideScene()); err != nil {
				t.Fatal(err)
			}
			if d.active || d.presents != 1 {
				t.Fatal("render lease", d)
			}
			expected := uintptr(2)
			if shared {
				expected = 1
			}
			if r.contextID != expected {
				t.Fatal(r.contextID)
			}
			before := len(d.attempts)
			_, _, rgba, err := r.Capture(wideScene())
			if err != nil || !reflect.DeepEqual(rgba, []byte{10, 20, 30, 255}) || len(d.attempts) != before || d.presents != 1 || d.active {
				t.Fatal("capture reconfigured window", rgba, err, d)
			}
			if err := r.Render(&render.Scene{}); err != nil {
				t.Fatal(err)
			}
			if r.contextID != 1 || d.presents != 2 {
				t.Fatal("SDR restore", d)
			}
			wantReleased := []uintptr{1, 2}
			if shared {
				wantReleased = nil
			}
			if !reflect.DeepEqual(d.released, wantReleased) {
				t.Fatal("old resources", d.released)
			}
			if len(p.colorQueries) != 1 || p.colorQueries[0] != 2 {
				t.Fatal("display query caching", p.colorQueries)
			}
			r.Release()
			if r.Render(wideScene()) != host.ErrClosed || d.active {
				t.Fatal("closed renderer")
			}
			w.closed = true
		})
	}
}
func TestColorNativeFailureCachesUntilDisplayChange(t *testing.T) {
	w, p, d, r := colorFixture(t)
	p.info[2] = fullColor()
	d.failColor = gpu.ColorDisplayP3
	for range 2 {
		if err := r.Render(wideScene()); err != nil {
			t.Fatal(err)
		}
	}
	// First unsupported P3 falls back to SDR; the next frame may try supported
	// PQ. The rejected P3 must not be retried until display state changes.
	if !reflect.DeepEqual(d.attempts, []gpu.ColorSpace{0, 1, 0, 2, 2}) {
		t.Fatal(d.attempts)
	}
	d.failColor = 0
	if err := w.a.Event(w.a.session, host.Event{Kind: host.DisplaysChanged}); err != nil {
		t.Fatal(err)
	}
	if err := r.Render(wideScene()); err != nil {
		t.Fatal(err)
	}
	if d.attempts[len(d.attempts)-1] != gpu.ColorDisplayP3 || len(p.colorQueries) != 2 {
		t.Fatal(d.attempts, p.colorQueries)
	}
}
func TestColorFailedDrawRetriesSDRWithoutDisablingFutureHDR(t *testing.T) {
	w, p, d, r := colorFixture(t)
	p.info[2] = fullColor()
	d.failDraw = true
	if err := r.Render(wideScene()); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(d.attempts, []gpu.ColorSpace{0, 1, 0}) || d.presents != 1 || d.active || w.colorUnavailable != 0 {
		t.Fatal(d.attempts, d.presents)
	}
	d.failDraw = false
	if err := r.Render(wideScene()); err != nil {
		t.Fatal(err)
	}
	if d.attempts[len(d.attempts)-1] != gpu.ColorDisplayP3 || d.presents != 2 {
		t.Fatal(d.attempts)
	}
	d.failDraw = true
	d.endError = errors.New("unbind failed")
	before := len(d.attempts)
	if err := r.Render(wideScene()); !errors.Is(err, d.endError) || len(d.attempts) != before+1 {
		t.Fatal("retried after failed end", err, d.attempts)
	}
	d.endError = nil
}
func TestColorCapabilityIdentityAndInvalidation(t *testing.T) {
	w, p, d, _ := colorFixture(t)
	_ = d
	for _, tc := range []struct {
		info services.DisplayColorInfo
		want gpu.ColorSpace
	}{
		{services.DisplayColorInfo{ColorSpaces: []uint32{3, 9}, HDRFormats: []uint32{2}}, gpu.ColorSRGB},
		{services.DisplayColorInfo{ColorSpacesKnown: true, ColorSpaces: []uint32{3}}, gpu.ColorSRGB},
		{services.DisplayColorInfo{ColorSpacesKnown: true, ColorSpaces: []uint32{9}}, gpu.ColorDisplayP3},
		{services.DisplayColorInfo{ColorSpacesKnown: true, HDRFormatsKnown: true, ColorSpaces: []uint32{3}, HDRFormats: []uint32{2}}, gpu.ColorBT2020PQ},
	} {
		p.info[2] = tc.info
		w.invalidateDisplay()
		if got := w.outputColor(wideScene(), false); got != tc.want {
			t.Fatal(got, tc.want)
		}
	}
	p.info[1] = services.DisplayColorInfo{}
	p.ids[0] = 1
	if err := w.a.Event(w.a.session, host.Event{Kind: host.SurfaceMoved, Surface: w.surface}); err != nil {
		t.Fatal(err)
	}
	if w.WideGamut() {
		t.Fatal("retained old monitor gamut")
	}
	p.ids[0] = 99
	w.invalidateDisplay()
	before := len(p.colorQueries)
	if w.WideGamut() || len(p.colorQueries) != before {
		t.Fatal("queried disconnected display")
	}
	p.ids[0] = 2
	w.invalidateDisplay()
	w.closed = true
	if w.WideGamut() {
		t.Fatal("closed window")
	}
}

type colorVideoLease struct {
	*videoLease
	info services.VideoColorInfo
	err  error
	d    *colorDevice
}

func (v *colorVideoLease) Retain() services.VideoNativeFrame {
	return &colorVideoLease{videoLease: v.videoLease.Retain().(*videoLease), info: v.info, err: v.err, d: v.d}
}
func (v *colorVideoLease) ColorInfo() (services.VideoColorInfo, error) {
	if v.d.active {
		v.d.t.Fatal("video color queried under GL lease")
	}
	return v.info, v.err
}
func (v *colorVideoLease) UploadExtendedGL(texture uint32, white, peak float32) error {
	if v.released || !v.d.active || texture != 7 || white != 203 || peak != 1000 {
		v.d.t.Fatal("invalid extended upload")
	}
	v.uploads.Add(1)
	return v.err
}
func TestHDRVideoSelectionAndFloatUploadLeases(t *testing.T) {
	w, p, d, _ := colorFixture(t)
	p.info[2] = fullColor()
	refs := new(atomic.Int32)
	refs.Store(1)
	v := &colorVideoLease{videoLease: &videoLease{refs: refs, uploads: new(atomic.Int32), copies: new(atomic.Int32)}, info: services.VideoColorInfo{Transfer: 1, Gamut: 1}, d: d}
	w.a.videos = &videoGroup{frames: map[uintptr]services.VideoNativeFrame{42: v}}
	img := new(scene.Image)
	img.Scene = nil
	img.Surface = &scene.Surface{Native: 42}
	s := wideScene()
	s.Ops = []scene.Op{{Image: img}}
	if got := w.outputColor(s, false); got != gpu.ColorBT2020PQ || refs.Load() != 1 {
		t.Fatal(got, refs.Load())
	}
	// A P3-only screen needs the SDR tone map for HDR video, even with wide UI.
	p.info[2] = services.DisplayColorInfo{ColorSpacesKnown: true, ColorSpaces: []uint32{9}}
	w.invalidateDisplay()
	if got := w.outputColor(s, true); got != gpu.ColorSRGB {
		t.Fatal("HDR clipped to P3", got)
	}
	v.info = services.VideoColorInfo{Transfer: 3, Gamut: 2}
	nested := new(scene.Image)
	nested.Scene = s
	outer := &scene.Scene{Effects: []scene.EffectOp{{Images: [4]*scene.Image{nested}}}}
	if got := w.outputColor(outer, false); got != gpu.ColorDisplayP3 {
		t.Fatal("nested video", got)
	}
	if err := d.BeginGLESContext(1); err != nil {
		t.Fatal(err)
	}
	if err := w.a.videos.uploadExtended(42, 7, 203, 1000); err != nil {
		t.Fatal(err)
	}
	_ = d.EndGLES(false)
	if refs.Load() != 1 || v.uploads.Load() != 1 || v.copies.Load() != 0 {
		t.Fatal("frame lifetime", refs.Load())
	}
	v.err = errors.New("metadata failed")
	if got := w.outputColor(s, true); got != gpu.ColorSRGB || refs.Load() != 1 {
		t.Fatal(got)
	}
	w.a.videos.closed = true
	if err := w.a.videos.uploadExtended(42, 7, 203, 1000); !errors.Is(err, host.ErrClosed) {
		t.Fatal(err)
	}
	v.Release()
	if refs.Load() != 0 {
		t.Fatal("leaked video lease")
	}
}
