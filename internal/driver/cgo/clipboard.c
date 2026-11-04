//go:build openharmony && cgo

#include "clipboard.h"
#include <pthread.h>
extern void GoAbilityClipboardChanged(void);
static pthread_mutex_t watch_lock = PTHREAD_MUTEX_INITIALIZER;
static OHAbility_ClipboardNativeObserver *observer;
static int watchers;
static void changed(void *userdata) {
  (void)userdata;
  GoAbilityClipboardChanged();
}
int og_clip_watch(int enable) {
  pthread_mutex_lock(&watch_lock);
  int rc = 0;
  if (enable) {
    if (!watchers)
      observer = OHAbility_ClipboardNative_Observe(changed, NULL, &rc);
    if (!rc && observer)
      watchers++;
    else if (!rc)
      rc = -1;
  } else if (watchers && !--watchers) {
    OHAbility_ClipboardNative_Unobserve(observer);
    observer = NULL;
  }
  pthread_mutex_unlock(&watch_lock);
  return rc;
}
