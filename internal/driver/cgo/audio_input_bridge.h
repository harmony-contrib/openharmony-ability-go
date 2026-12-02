#ifndef ABILITY_GO_AUDIO_INPUT_BRIDGE_H
#define ABILITY_GO_AUDIO_INPUT_BRIDGE_H

#include <stddef.h>
#include <stdint.h>

typedef struct OGAudioInput OGAudioInput;

int og_audio_input_open(int32_t sample_rate, int32_t channels,
                        OGAudioInput **out);
int og_audio_input_read(OGAudioInput *in, uint8_t *dst, size_t max_bytes,
                        size_t *out_bytes);
void og_audio_input_stop(OGAudioInput *in);
void og_audio_input_close(OGAudioInput *in);

#endif
