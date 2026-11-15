//go:build mygo_custom_backend && !js

package mygo

import (
	"sync"
	"time"

	"github.com/egoist/mygo/backend/media"
	"github.com/harmony-contrib/openharmony-ability-go/internal/host"
	"github.com/harmony-contrib/openharmony-ability-go/internal/services"
)

type videoGroup struct {
	mu      sync.Mutex
	native  services.Video
	closed  bool
	players map[*videoEngine]bool
}
type videoEngine struct {
	services.VideoPlayer
	group    *videoGroup
	sequence uint64
	once     sync.Once
	closeErr error
}

func (a *Adapter) InstallVideo() {
	if native, ok := a.session.Platform().(services.Video); ok {
		a.videos = &videoGroup{native: native, players: map[*videoEngine]bool{}}
		a.videoRelease = media.UseFactory(a.videos.open)
	}
}
func (g *videoGroup) open(source media.Source) (media.Engine, error) {
	g.mu.Lock()
	closed := g.closed
	g.mu.Unlock()
	if closed {
		return nil, host.ErrClosed
	}
	p, err := g.native.OpenVideo(services.VideoSource{URL: source.URL, Path: source.Path, Data: source.Data})
	if err != nil {
		return nil, err
	}
	v := &videoEngine{VideoPlayer: p, group: g}
	g.mu.Lock()
	closed = g.closed
	if !closed {
		g.players[v] = true
	}
	g.mu.Unlock()
	if closed {
		_ = p.Close()
		return nil, host.ErrClosed
	}
	return v, nil
}
func (v *videoEngine) State() (media.State, error) {
	state, err := v.VideoPlayer.State()
	return media.State(state), err
}
func (v *videoEngine) Interval() time.Duration { return 0 }
func (v *videoEngine) Frame(time.Time) (media.Picture, bool, bool) {
	f, ok := v.VideoPlayer.Frame()
	if !ok {
		return media.Picture{}, false, false
	}
	changed := v.sequence != f.Sequence
	v.sequence = f.Sequence
	return media.Picture{W: f.Width, H: f.Height, RGBA: func(dst []byte) []byte {
		if cap(dst) < len(f.RGBA) {
			dst = make([]byte, len(f.RGBA))
		}
		dst = dst[:len(f.RGBA)]
		copy(dst, f.RGBA)
		return dst
	}}, changed, true
}
func (v *videoEngine) Close() error {
	v.once.Do(func() {
		v.group.mu.Lock()
		delete(v.group.players, v)
		v.group.mu.Unlock()
		v.VideoPlayer.SetWake(nil)
		v.closeErr = v.VideoPlayer.Close()
	})
	return v.closeErr
}
func (g *videoGroup) close() {
	g.mu.Lock()
	g.closed = true
	var players []*videoEngine
	for v := range g.players {
		players = append(players, v)
	}
	g.mu.Unlock()
	for _, v := range players {
		_ = v.Close()
	}
}
