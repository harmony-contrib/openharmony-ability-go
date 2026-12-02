package viva

import (
	"crypto/sha256"
	"encoding/binary"
	"fmt"
	backend "github.com/vivaui/viva/host"
	"math"
	"slices"

	gpu "github.com/harmony-contrib/openharmony-ability-go/adapters/viva/internal/render"
	"github.com/harmony-contrib/openharmony-ability-go/internal/host"
	"github.com/harmony-contrib/openharmony-ability-go/internal/typography"
)

// Content keys exclude placement and clipping. Scrolling and hover redraws
// reuse the native text picture and its GPU texture. Bitmap IDs/versions are
// the immutable identities produced by the ordinary Viva painter.
type pictureKey struct {
	text, family          string
	size, weight          float32
	r, g, b, a            float64
	scale                 float64
	generation            uint32
	bitmapID              uint64
	version               uint32
	width, height, stride int
	grid, italic          bool
	monoFace              uint16
	cellWidth, baseline   float32
	digest                [32]byte
}
type picture struct {
	pix                   []byte
	width, height, stride int
	texture               gpu.Texture
	used                  uint64
}

func cloneSourceLabels(labels []backend.TextLabel) []backend.TextLabel {
	if len(labels) == 0 {
		return nil
	}
	out := make([]backend.TextLabel, len(labels))
	for i, l := range labels {
		if len(l.Runs) > 0 {
			l.Runs = slices.Clone(l.Runs)
		}
		// Named bitmaps are retained in a.pictures by (BitmapID, BitmapVersion);
		// keep bytes only for anonymous bitmaps so scale resyncs never read borrowed memory.
		if l.BitmapID == 0 && len(l.Bitmap) > 0 {
			l.Bitmap = slices.Clone(l.Bitmap)
		} else {
			l.Bitmap = nil
		}
		out[i] = l
	}
	return out
}

func (a *Adapter) setLabels(labels []backend.TextLabel, scale float64) error {
	if scale <= 0 {
		scale = 1
	}
	built, err := a.buildLabels(labels, scale)
	if err != nil {
		return err
	}
	a.labels = built
	a.sourceLabels = cloneSourceLabels(labels)
	a.labelScale = scale
	return nil
}

func (a *Adapter) resyncLabels(scale float64) error {
	if scale <= 0 {
		scale = 1
	}
	if a.labelScale == scale || len(a.sourceLabels) == 0 {
		return nil
	}
	built, err := a.buildLabels(a.sourceLabels, scale)
	if err != nil {
		return err
	}
	a.labels = built
	a.labelScale = scale
	return nil
}

func (a *Adapter) buildLabels(labels []backend.TextLabel, scale float64) ([]label, error) {
	if scale <= 0 {
		scale = 1
	}
	if a.pictures == nil {
		a.pictures = make(map[pictureKey]*picture)
	}
	a.pictureClock++
	built := make([]label, 0, len(labels))
	for _, l := range labels {
		if l.TextureID != 0 {
			if l.Width <= 0 || l.Height <= 0 {
				continue
			}
			built = append(built, label{
				x:              l.X + l.OriginX,
				y:              l.Y + l.OriginY,
				width:          l.Width,
				height:         l.Height,
				layer:          l.Layer,
				shapesBefore:   l.ShapesBefore,
				clipped:        l.Clipped,
				clip:           gpu.Rect(l.Clip),
				radius:         l.ImageRadius,
				fade:           l.ImageFade,
				textureID:      l.TextureID,
				textureHandle:  l.TextureHandle,
				textureVersion: l.TextureVersion,
				textureW:       l.TextureWidth,
				textureH:       l.TextureHeight,
			})
			continue
		}
		bitmap := l.BitmapID != 0 || l.BitmapWidth > 0 || len(l.Bitmap) > 0
		if l.Width <= 0 || l.Height <= 0 || l.Value == "" && !bitmap {
			continue
		}

		key := pictureKey{text: l.Value, family: a.text.family, size: l.FontSize, weight: l.Weight, italic: l.Italic, r: l.Color.Red, g: l.Color.Green, b: l.Color.Blue, a: l.Color.Alpha, scale: scale, generation: l.FontGeneration}

		grid := l.Mono || len(l.Runs) > 0
		if grid {
			key.grid = true
			key.monoFace = uint16(l.MonoFace)
			key.cellWidth = l.CellWidth
			key.baseline = l.Baseline
			key.width, key.height = int(math.Ceil(float64(l.Width)*scale)), int(math.Ceil(float64(l.Height)*scale))
			var data []byte
			for _, run := range l.Runs {
				for _, v := range []int32{run.Column, run.Bytes, run.Cells} {
					data = binary.LittleEndian.AppendUint32(data, uint32(v))
				}
				for _, v := range []float32{run.Color.Red, run.Color.Green, run.Color.Blue, run.Color.Alpha, run.Weight} {
					data = binary.LittleEndian.AppendUint32(data, math.Float32bits(v))
				}
				for _, v := range []bool{run.Italic, run.Underline, run.Strike, run.Ligatures} {
					if v {
						data = append(data, 1)
					} else {
						data = append(data, 0)
					}
				}
			}
			key.digest = sha256.Sum256(data)
		}
		if bitmap {
			key = pictureKey{bitmapID: l.BitmapID, version: l.BitmapVersion, width: l.BitmapWidth, height: l.BitmapHeight, stride: l.BitmapStride}
			if l.BitmapID == 0 {
				key.digest = sha256.Sum256(l.Bitmap)
			}
		}
		p := a.pictures[key]
		if p == nil {
			p = &picture{}
			if bitmap {
				pixels := host.Pixels{Bytes: l.Bitmap, Width: l.BitmapWidth, Height: l.BitmapHeight, Stride: l.BitmapStride, Format: host.BGRA}
				if err := pixels.Validate(); err != nil {
					return nil, fmt.Errorf("viva bitmap %d/%d: %w", l.BitmapID, l.BitmapVersion, err)
				}
				p.width, p.height, p.stride = l.BitmapWidth, l.BitmapHeight, l.BitmapStride
				p.pix = slices.Clone(l.Bitmap[:(p.height-1)*p.stride+p.width*4])
			} else {
				channel := func(v float64) uint32 { return uint32(min(max(v, 0), 1)*255 + .5) }
				color := channel(l.Color.Alpha)<<24 | channel(l.Color.Red)<<16 | channel(l.Color.Green)<<8 | channel(l.Color.Blue)
				var image typography.Image
				var err error
				if grid {
					image, err = a.rasterGrid(l, scale)
				} else {
					image, err = a.text.provider.Rasterize(l.Value, typography.Style{Family: a.text.family, Size: float64(l.FontSize), Weight: float64(l.Weight), Italic: l.Italic, TextColor: color, HasTextColor: true}, scale)
				}
				if err != nil {
					return nil, err
				}
				if image.Pixels == nil {
					return nil, fmt.Errorf("viva: native text rasterizer returned no pixels")
				}
				rgba := image.Pixels
				p.width, p.height, p.stride = rgba.Rect.Dx(), rgba.Rect.Dy(), rgba.Stride
				p.pix = make([]byte, len(rgba.Pix))
				// Native text paint applies the requested foreground while
				// leaving intrinsic emoji colors intact. Only channel order
				// changes for the renderer's premultiplied BGRA upload.
				for i := 0; i < len(p.pix); i += 4 {
					p.pix[i], p.pix[i+1], p.pix[i+2], p.pix[i+3] = rgba.Pix[i+2], rgba.Pix[i+1], rgba.Pix[i], rgba.Pix[i+3]
				}

			}
			a.pictures[key] = p
		}
		p.used = a.pictureClock
		x, y := l.X+l.OriginX, l.Y+l.OriginY
		w, h := l.Width, l.Height
		if !bitmap && !grid {
			w, h = float32(float64(p.width)/scale), float32(float64(p.height)/scale)
			y += (l.Height - h) / 2
		}
		built = append(built, label{
			picture:      p,
			x:            x,
			y:            y,
			width:        w,
			height:       h,
			layer:        l.Layer,
			shapesBefore: l.ShapesBefore,
			clipped:      l.Clipped,
			clip:         gpu.Rect(l.Clip),
			radius:       l.ImageRadius,
			fade:         l.ImageFade,
		})
	}
	return built, nil
}

func (a *Adapter) trimPictures() {
	live := make(map[*picture]bool, len(a.labels))
	for _, l := range a.labels {
		live[l.picture] = true
	}
	bytes := 0
	for _, p := range a.pictures {
		bytes += len(p.pix)
	}
	for key, p := range a.pictures {
		if !live[p] && (len(a.pictures) > 256 || bytes > 64<<20) && p.used < a.pictureClock {
			if p.texture != 0 {
				a.discarded = append(a.discarded, p.texture)
			}
			bytes -= len(p.pix)
			delete(a.pictures, key)
		}
	}
	a.trimVideoTextures()
}
func (a *Adapter) releasePictures() {
	// Resource deletion uses the retained EGL context even after XComponent
	// detach. The native driver destroys the context only after Handler.Close.
	if a.device == nil {
		return
	}
	leased := a.device.BeginGLES(a.currentSurface()) == nil
	if !leased {
		if d, ok := a.device.(gpu.ResourceGLES); ok {
			leased = d.BeginGLESResources() == nil
		}
	}
	if leased {
		for _, p := range a.pictures {
			if p.texture != 0 {
				a.device.DeleteGLES(p.texture)
			}
		}
		for _, vt := range a.videoTextures {
			if vt.texture != 0 {
				a.device.DeleteGLES(vt.texture)
			}
		}
		for _, t := range a.discarded {
			a.device.DeleteGLES(t)
		}
		if r, ok := a.device.(interface{ Release() }); ok && a.parent == nil {
			r.Release()
		}
		_ = a.device.EndGLES(false)
	}
	a.pictures = nil
	a.videoTextures = nil
	a.discarded = nil
}
