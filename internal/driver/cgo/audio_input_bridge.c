//go:build openharmony && cgo

#ifndef _POSIX_C_SOURCE
#define _POSIX_C_SOURCE 200809L
#endif

#include "audio_input_bridge.h"
#include <oh_ability_error.h>
#include <ohaudio/native_audiocapturer.h>
#include <ohaudio/native_audiostreambuilder.h>
#include <pthread.h>
#include <stdbool.h>
#include <stdlib.h>
#include <string.h>

struct OGAudioInput {
  pthread_mutex_t lock;
  pthread_cond_t ready;
  uint8_t *ring;
  size_t capacity;
  size_t head;
  size_t used;
  size_t align;
  bool stopped;
  bool failed;
  bool started;
  OH_AudioCapturer *capturer;
};

static int32_t capturer_on_read(OH_AudioCapturer *capturer, void *userdata,
                                void *buffer, int32_t length) {
  (void)capturer;
  if (!userdata || !buffer || length <= 0)
    return 0;
  OGAudioInput *in = userdata;
  const uint8_t *src = buffer;
  size_t n = (size_t)length;
  n -= n % in->align;
  if (n == 0)
    return 0;
  /* Never stall the real-time audio callback thread on lock contention. */
  if (pthread_mutex_trylock(&in->lock) != 0)
    return 0;
  if (!in->stopped && !in->failed) {
    if (n >= in->capacity) {
      src += n - in->capacity;
      n = in->capacity;
      in->head = 0;
      in->used = 0;
    } else if (in->used + n > in->capacity) {
      size_t overflow = in->used + n - in->capacity;
      in->head = (in->head + overflow) % in->capacity;
      in->used -= overflow;
    }
    size_t write_pos = (in->head + in->used) % in->capacity;
    size_t first = in->capacity - write_pos;
    if (first > n)
      first = n;
    memcpy(in->ring + write_pos, src, first);
    if (first < n)
      memcpy(in->ring, src + first, n - first);
    in->used += n;
    pthread_cond_signal(&in->ready);
  }
  pthread_mutex_unlock(&in->lock);
  return 0;
}

static int32_t capturer_on_error(OH_AudioCapturer *capturer, void *userdata,
                                 OH_AudioStream_Result error) {
  (void)capturer;
  (void)error;
  if (!userdata)
    return 0;
  OGAudioInput *in = userdata;
  pthread_mutex_lock(&in->lock);
  in->failed = true;
  pthread_cond_broadcast(&in->ready);
  pthread_mutex_unlock(&in->lock);
  return 0;
}

int og_audio_input_open(int32_t sample_rate, int32_t channels,
                        OGAudioInput **out) {
  if (!out)
    return OH_ABILITY_ERROR_INVALID_ARG;
  *out = NULL;
  if (sample_rate < 8000 || sample_rate > 192000 || channels < 1 ||
      channels > 2)
    return OH_ABILITY_ERROR_INVALID_ARG;

  OGAudioInput *in = calloc(1, sizeof(*in));
  if (!in)
    return OH_ABILITY_ERROR_BRIDGE;

  in->align = (size_t)channels * 2;
  in->capacity = (size_t)(sample_rate / 2) * in->align;
  if (in->capacity < 8192)
    in->capacity = 8192;
  in->capacity -= in->capacity % in->align;
  if (in->capacity < in->align)
    in->capacity = in->align;

  in->ring = malloc(in->capacity);
  if (!in->ring) {
    free(in);
    return OH_ABILITY_ERROR_BRIDGE;
  }
  if (pthread_mutex_init(&in->lock, NULL) != 0) {
    free(in->ring);
    free(in);
    return OH_ABILITY_ERROR_BRIDGE;
  }
  if (pthread_cond_init(&in->ready, NULL) != 0) {
    pthread_mutex_destroy(&in->lock);
    free(in->ring);
    free(in);
    return OH_ABILITY_ERROR_BRIDGE;
  }

  OH_AudioStreamBuilder *builder = NULL;
  OH_AudioCapturer_Callbacks callbacks = {0};
  callbacks.OH_AudioCapturer_OnReadData = capturer_on_read;
  callbacks.OH_AudioCapturer_OnError = capturer_on_error;

  OH_AudioStream_Result rc =
      OH_AudioStreamBuilder_Create(&builder, AUDIOSTREAM_TYPE_CAPTURER);
  if (rc == AUDIOSTREAM_SUCCESS)
    rc = OH_AudioStreamBuilder_SetSamplingRate(builder, sample_rate);
  if (rc == AUDIOSTREAM_SUCCESS)
    rc = OH_AudioStreamBuilder_SetChannelCount(builder, channels);
  if (rc == AUDIOSTREAM_SUCCESS)
    rc = OH_AudioStreamBuilder_SetSampleFormat(builder,
                                               AUDIOSTREAM_SAMPLE_S16LE);
  if (rc == AUDIOSTREAM_SUCCESS)
    rc = OH_AudioStreamBuilder_SetEncodingType(builder,
                                               AUDIOSTREAM_ENCODING_TYPE_RAW);
  if (rc == AUDIOSTREAM_SUCCESS)
    rc = OH_AudioStreamBuilder_SetCapturerInfo(builder,
                                               AUDIOSTREAM_SOURCE_TYPE_MIC);
  if (rc == AUDIOSTREAM_SUCCESS)
    rc = OH_AudioStreamBuilder_SetCapturerCallback(builder, callbacks, in);
  if (rc == AUDIOSTREAM_SUCCESS)
    rc = OH_AudioStreamBuilder_GenerateCapturer(builder, &in->capturer);
  if (builder)
    OH_AudioStreamBuilder_Destroy(builder);

  if (rc != AUDIOSTREAM_SUCCESS || !in->capturer) {
    og_audio_input_close(in);
    return rc == AUDIOSTREAM_ERROR_UNSUPPORTED_FORMAT
               ? OH_ABILITY_ERROR_UNSUPPORTED
               : OH_ABILITY_ERROR_NOT_READY;
  }

  rc = OH_AudioCapturer_Start(in->capturer);
  if (rc != AUDIOSTREAM_SUCCESS) {
    og_audio_input_close(in);
    return OH_ABILITY_ERROR_NOT_READY;
  }
  in->started = true;
  *out = in;
  return OH_ABILITY_ERROR_OK;
}

int og_audio_input_read(OGAudioInput *in, uint8_t *dst, size_t max_bytes,
                        size_t *out_bytes) {
  if (!in || !out_bytes || (max_bytes > 0 && !dst))
    return OH_ABILITY_ERROR_INVALID_ARG;
  *out_bytes = 0;
  if (max_bytes == 0)
    return OH_ABILITY_ERROR_OK;

  pthread_mutex_lock(&in->lock);
  while (in->used == 0 && !in->stopped && !in->failed) {
    pthread_cond_wait(&in->ready, &in->lock);
  }
  if (in->stopped) {
    pthread_mutex_unlock(&in->lock);
    return OH_ABILITY_ERROR_CANCELLED;
  }
  if (in->used == 0 && in->failed) {
    pthread_mutex_unlock(&in->lock);
    return OH_ABILITY_ERROR_NOT_READY;
  }

  size_t take = in->used < max_bytes ? in->used : max_bytes;
  if (max_bytes >= in->align && take >= in->align)
    take -= take % in->align;
  size_t first = in->capacity - in->head;
  if (first > take)
    first = take;
  memcpy(dst, in->ring + in->head, first);
  if (first < take)
    memcpy(dst + first, in->ring, take - first);
  in->head = (in->head + take) % in->capacity;
  in->used -= take;
  *out_bytes = take;
  pthread_mutex_unlock(&in->lock);
  return OH_ABILITY_ERROR_OK;
}

void og_audio_input_stop(OGAudioInput *in) {
  if (!in)
    return;
  pthread_mutex_lock(&in->lock);
  in->stopped = true;
  pthread_cond_broadcast(&in->ready);
  pthread_mutex_unlock(&in->lock);
}

void og_audio_input_close(OGAudioInput *in) {
  if (!in)
    return;
  pthread_mutex_lock(&in->lock);
  in->stopped = true;
  pthread_cond_broadcast(&in->ready);
  pthread_mutex_unlock(&in->lock);

  if (in->capturer) {
    if (in->started)
      OH_AudioCapturer_Stop(in->capturer);
    OH_AudioCapturer_Release(in->capturer);
    in->capturer = NULL;
  }
  pthread_cond_destroy(&in->ready);
  pthread_mutex_destroy(&in->lock);
  free(in->ring);
  free(in);
}
