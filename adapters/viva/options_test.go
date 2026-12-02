package viva

import "testing"

func TestWithSurfaceTextureOption(t *testing.T) {
	var o options
	if o.surfaceTexture != nil {
		t.Fatal("default option should leave surfaceTexture unset")
	}
	WithSurfaceTexture(false)(&o)
	if o.surfaceTexture == nil || *o.surfaceTexture {
		t.Fatalf("surfaceTexture = %v, want false", o.surfaceTexture)
	}
	WithSurfaceTexture(true)(&o)
	if o.surfaceTexture == nil || !*o.surfaceTexture {
		t.Fatalf("surfaceTexture = %v, want true", o.surfaceTexture)
	}
}
