//go:build openharmony && cgo && ability_go_validate

package cgo

/*
#include <GLES3/gl3.h>
#include <GLES2/gl2ext.h>

static GLuint og_video_probe_texture(int width, int height) {
    GLint previous = 0;
    GLuint texture = 0;
    glGetIntegerv(GL_TEXTURE_BINDING_2D, &previous);
    glGenTextures(1, &texture);
    glBindTexture(GL_TEXTURE_2D, texture);
    glTexStorage2D(GL_TEXTURE_2D, 1, GL_RGBA8, width, height);
    glBindTexture(GL_TEXTURE_2D, (GLuint)previous);
    if (glGetError() != GL_NO_ERROR) {
        glDeleteTextures(1, &texture);
        return 0;
    }
    return texture;
}

static GLenum og_video_probe_read(GLuint texture, int x, int y, GLubyte *pixel) {
    GLint previous, pack, alignment, row_length, skip_rows, skip_pixels;
    GLuint framebuffer = 0;
    glGetIntegerv(GL_READ_FRAMEBUFFER_BINDING, &previous);
    glGetIntegerv(GL_PIXEL_PACK_BUFFER_BINDING, &pack);
    glGetIntegerv(GL_PACK_ALIGNMENT, &alignment);
    glGetIntegerv(GL_PACK_ROW_LENGTH, &row_length);
    glGetIntegerv(GL_PACK_SKIP_ROWS, &skip_rows);
    glGetIntegerv(GL_PACK_SKIP_PIXELS, &skip_pixels);
    glGenFramebuffers(1, &framebuffer);
    glBindFramebuffer(GL_READ_FRAMEBUFFER, framebuffer);
    glFramebufferTexture2D(GL_READ_FRAMEBUFFER, GL_COLOR_ATTACHMENT0, GL_TEXTURE_2D, texture, 0);
    GLenum status = glCheckFramebufferStatus(GL_READ_FRAMEBUFFER);
    if (status == GL_FRAMEBUFFER_COMPLETE) {
        glBindBuffer(GL_PIXEL_PACK_BUFFER, 0);
        glPixelStorei(GL_PACK_ALIGNMENT, 1);
        glPixelStorei(GL_PACK_ROW_LENGTH, 0);
        glPixelStorei(GL_PACK_SKIP_ROWS, 0);
        glPixelStorei(GL_PACK_SKIP_PIXELS, 0);
        glReadPixels(x, y, 1, 1, GL_RGBA, GL_UNSIGNED_BYTE, pixel);
        status = glGetError();
    }
    glBindFramebuffer(GL_READ_FRAMEBUFFER, (GLuint)previous);
    glDeleteFramebuffers(1, &framebuffer);
    glBindBuffer(GL_PIXEL_PACK_BUFFER, (GLuint)pack);
    glPixelStorei(GL_PACK_ALIGNMENT, alignment);
    glPixelStorei(GL_PACK_ROW_LENGTH, row_length);
    glPixelStorei(GL_PACK_SKIP_ROWS, skip_rows);
    glPixelStorei(GL_PACK_SKIP_PIXELS, skip_pixels);
    return status;
}

static GLuint og_video_probe_shader(GLenum kind, const char *source) {
    GLuint shader = glCreateShader(kind);
    glShaderSource(shader, 1, &source, NULL);
    glCompileShader(shader);
    GLint ok = 0;
    glGetShaderiv(shader, GL_COMPILE_STATUS, &ok);
    if (!ok) { glDeleteShader(shader); return 0; }
    return shader;
}

// Isolate external texture sampling from the framework's scene shader. The
// first mode uses normalized coordinates, the second uses integer texel fetch.
static GLenum og_video_probe_sample(GLuint source, int fetch, GLuint unit, GLubyte *pixel) {
    const char *vs = "#version 300 es\nvoid main(){vec2 p=vec2((gl_VertexID<<1)&2,gl_VertexID&2);gl_Position=vec4(p*2.-1.,0.,1.);}";
    const char *fs = "#version 300 es\n#extension GL_OES_EGL_image_external_essl3 : require\n"
        "precision highp float; uniform highp samplerExternalOES source; uniform int fetchMode; out vec4 color;"
        "void main(){if(fetchMode==0)color=texture(source,vec2(.5));"
        "else color=texelFetch(source,textureSize(source,0)/2,0);}";
    GLint program, vao, draw, read, viewport[4], active, external, sampler;
    GLint mask[4];
    const GLenum caps[] = {GL_BLEND, GL_SCISSOR_TEST, GL_DEPTH_TEST, GL_STENCIL_TEST,
        GL_CULL_FACE, GL_RASTERIZER_DISCARD, GL_SAMPLE_ALPHA_TO_COVERAGE, GL_SAMPLE_COVERAGE, GL_DITHER};
    GLboolean enabled[sizeof(caps)/sizeof(caps[0])];
    glGetIntegerv(GL_CURRENT_PROGRAM, &program);
    glGetIntegerv(GL_VERTEX_ARRAY_BINDING, &vao);
    glGetIntegerv(GL_DRAW_FRAMEBUFFER_BINDING, &draw);
    glGetIntegerv(GL_READ_FRAMEBUFFER_BINDING, &read);
    glGetIntegerv(GL_VIEWPORT, viewport);
    glGetIntegerv(GL_ACTIVE_TEXTURE, &active);
    glGetIntegerv(GL_COLOR_WRITEMASK, mask);
    glActiveTexture(GL_TEXTURE0+unit);
    glGetIntegerv(GL_TEXTURE_BINDING_EXTERNAL_OES, &external);
    glGetIntegerv(GL_SAMPLER_BINDING, &sampler);
    for (unsigned i=0; i<sizeof(caps)/sizeof(caps[0]); ++i) {
        enabled[i]=glIsEnabled(caps[i]); glDisable(caps[i]);
    }
    glColorMask(GL_TRUE,GL_TRUE,GL_TRUE,GL_TRUE);
    GLuint vertex=og_video_probe_shader(GL_VERTEX_SHADER,vs), fragment=og_video_probe_shader(GL_FRAGMENT_SHADER,fs);
    GLuint pipeline=0, framebuffer=0, quad=0, target=0;
    GLenum result=GL_INVALID_OPERATION;
    if (!vertex || !fragment) goto cleanup;
    pipeline=glCreateProgram(); glAttachShader(pipeline,vertex); glAttachShader(pipeline,fragment); glLinkProgram(pipeline);
    GLint linked=0; glGetProgramiv(pipeline,GL_LINK_STATUS,&linked);
    if (!linked) goto cleanup;
    target=og_video_probe_texture(1,1);
    if (!target) goto cleanup;
    glGenFramebuffers(1,&framebuffer); glBindFramebuffer(GL_FRAMEBUFFER,framebuffer);
    glFramebufferTexture2D(GL_FRAMEBUFFER,GL_COLOR_ATTACHMENT0,GL_TEXTURE_2D,target,0);
    if (glCheckFramebufferStatus(GL_FRAMEBUFFER)!=GL_FRAMEBUFFER_COMPLETE) goto cleanup;
    glGenVertexArrays(1,&quad); glBindVertexArray(quad);
    glBindSampler(unit,0); glBindTexture(GL_TEXTURE_EXTERNAL_OES,source);
    glUseProgram(pipeline); glUniform1i(glGetUniformLocation(pipeline,"source"),unit);
    glUniform1i(glGetUniformLocation(pipeline,"fetchMode"),fetch);
    glViewport(0,0,1,1); glDrawArrays(GL_TRIANGLES,0,3);
    result=glGetError();
    if (!result) result=og_video_probe_read(target,0,0,pixel);
cleanup:
    glUseProgram(program); glBindVertexArray(vao);
    glBindFramebuffer(GL_DRAW_FRAMEBUFFER,draw); glBindFramebuffer(GL_READ_FRAMEBUFFER,read);
    glViewport(viewport[0],viewport[1],viewport[2],viewport[3]);
    glColorMask(mask[0],mask[1],mask[2],mask[3]);
    for (unsigned i=0; i<sizeof(caps)/sizeof(caps[0]); ++i) if (enabled[i]) glEnable(caps[i]);
    glBindTexture(GL_TEXTURE_EXTERNAL_OES,external); glBindSampler(unit,sampler); glActiveTexture(active);
    if (quad) glDeleteVertexArrays(1,&quad);
    if (framebuffer) glDeleteFramebuffers(1,&framebuffer);
    if (target) glDeleteTextures(1,&target);
    if (pipeline) glDeleteProgram(pipeline);
    if (vertex) glDeleteShader(vertex);
    if (fragment) glDeleteShader(fragment);
    return result;
}

*/
import "C"

import (
	"errors"
	"fmt"
	"runtime"

	"github.com/harmony-contrib/openharmony-ability-go/internal/services"
)

// ValidateVideoFrame compares the CPU and GLES paths on the same owned decoder
// frame. It is linked only by the device validation examples; host GL doubles
// cannot detect allocator/import failures on the selected device.
func (p *Platform) ValidateVideoFrame(frame services.VideoFrame) (rgba []byte, err error) {
	if frame.Native == nil || frame.Width < 1 || frame.Height < 1 {
		return nil, fmt.Errorf("video GPU probe requires an owned frame")
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	if err = p.BeginGLESResources(); err != nil {
		return nil, err
	}
	defer func() { err = errors.Join(err, p.EndGLES(false)) }()
	var originalMask [4]C.GLint
	C.glGetIntegerv(C.GL_COLOR_WRITEMASK, &originalMask[0])
	// A nonuniform mask catches both lost state and an unconditional reset.
	C.glColorMask(C.GL_TRUE, C.GL_FALSE, C.GL_TRUE, C.GL_FALSE)
	defer func() {
		var mask [4]C.GLint
		C.glGetIntegerv(C.GL_COLOR_WRITEMASK, &mask[0])
		C.glColorMask(C.GLboolean(originalMask[0]), C.GLboolean(originalMask[1]), C.GLboolean(originalMask[2]), C.GLboolean(originalMask[3]))
		if mask != [4]C.GLint{1, 0, 1, 0} {
			err = errors.Join(err, fmt.Errorf("video GPU probe changed color mask: %v", mask))
		}
	}()
	texture := C.og_video_probe_texture(C.int(frame.Width), C.int(frame.Height))
	if texture == 0 {
		return nil, fmt.Errorf("video GPU probe texture allocation failed")
	}
	defer C.glDeleteTextures(1, &texture)
	importer, ok := frame.Native.(services.VideoGLImporter)
	if !ok {
		return nil, fmt.Errorf("video GPU probe importer missing")
	}
	view, err := importer.ImportGL()
	if err != nil {
		return nil, err
	}
	var normalized, fetched [4]C.GLubyte
	normalCode := C.og_video_probe_sample(C.GLuint(view.Info().Texture), 0, 0, &normalized[0])
	fetchCode := C.og_video_probe_sample(C.GLuint(view.Info().Texture), 1, 0, &fetched[0])
	if err = view.Release(); err != nil {
		return nil, err
	}
	if !frame.Native.UploadGL(uint32(texture)) {
		return nil, fmt.Errorf("video GPU probe upload failed")
	}
	var pixel [4]C.GLubyte
	if code := C.og_video_probe_read(texture, C.int(frame.Width/2), C.int(frame.Height/2), &pixel[0]); code != 0 {
		return nil, fmt.Errorf("video GPU probe readback failed: %#x", uint32(code))
	}
	// GPU sampling happens before any CPU map of this frame, matching rendering.
	rgba = frame.Native.CopyRGBA(nil)
	if len(rgba) != frame.Width*frame.Height*4 {
		return rgba, fmt.Errorf("video GPU probe CPU pixels missing")
	}
	at := (frame.Height/2*frame.Width + frame.Width/2) * 4
	for _, sample := range [][4]C.GLubyte{pixel, normalized, fetched} {
		for i := range sample {
			delta := int(sample[i]) - int(rgba[at+i])
			if normalCode != 0 || fetchCode != 0 || delta < -8 || delta > 8 {
				return rgba, fmt.Errorf("video GPU probe mismatch: CPU=%v upload=%v texture=%v/%#x texelFetch=%v/%#x", rgba[at:at+4], pixel, normalized, uint32(normalCode), fetched, uint32(fetchCode))
			}
		}
	}
	return rgba, nil
}
