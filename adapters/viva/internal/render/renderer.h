#ifndef VIVA_ABILITY_GLES_H
#define VIVA_ABILITY_GLES_H
const char *vr_error(void);
void vr_target(int, int, double);
int vr_clear(float, float, float, float);
int vr_clear_region(float, float, float, float);
int vr_shapes(const float *, int, int, float, float, float, float);
unsigned int vr_upload(const unsigned char *, int, int, int, int);
unsigned int vr_create_texture(void);
int vr_texture(unsigned int, float, float, float, float, int, float, float,
               float, float);
int vr_texture_styled(unsigned int, float, float, float, float, int, float,
                      float, float, float, float, float);
void vr_delete(unsigned int);
void vr_release(void);
#endif
