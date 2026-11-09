// go:build openharmony && cgo

#include "webview_protocol.h"
#include <oh_ability_webview_native.h>
#include <pthread.h>
#include <stdlib.h>
#include <string.h>

extern int GoAbilityWebProtocol(uint64_t, uint64_t, char *, char *);
typedef struct PendingProtocol {
  uint64_t token;
  const ArkWeb_ResourceRequest *request;
  const ArkWeb_ResourceHandler *handler;
  int stopped, refs;
  struct PendingProtocol *next;
} PendingProtocol;
static pthread_once_t once = PTHREAD_ONCE_INIT;
static pthread_mutex_t lock;
static PendingProtocol *pending;
static uint64_t next_token;
static void init_lock(void) {
  pthread_mutexattr_t attr;
  pthread_mutexattr_init(&attr);
  // ArkWeb may call on_stop synchronously while completing a response.
  pthread_mutexattr_settype(&attr, PTHREAD_MUTEX_RECURSIVE);
  pthread_mutex_init(&lock, &attr);
  pthread_mutexattr_destroy(&attr);
}
static void release(PendingProtocol *p) {
  if (--p->refs == 0)
    free(p);
}
static void protocol_stop(const char *id, const ArkWeb_ResourceRequest *request,
                          void *u) {
  (void)id;
  (void)u;
  pthread_once(&once, init_lock);
  pthread_mutex_lock(&lock);
  PendingProtocol **link = &pending;
  while (*link) {
    PendingProtocol *p = *link;
    if (p->request == request) {
      *link = p->next;
      p->stopped = 1;
      release(p);
      break;
    }
    link = &p->next;
  }
  pthread_mutex_unlock(&lock);
}
static void protocol_start(const char *id, ArkWeb_ResourceRequest *request,
                           const ArkWeb_ResourceHandler *handler,
                           bool *intercept, void *userdata) {
  (void)id;
  pthread_once(&once, init_lock);
  PendingProtocol *p = calloc(1, sizeof(*p));
  if (!p) {
    *intercept = false;
    return;
  }
  p->request = request;
  p->handler = handler;
  p->refs = 1;
  char *url = NULL, *method = NULL;
  OH_ArkWebResourceRequest_GetUrl(request, &url);
  OH_ArkWebResourceRequest_GetMethod(request, &method);
  pthread_mutex_lock(&lock);
  p->token = ++next_token;
  p->next = pending;
  pending = p;
  *intercept = true;
  // The lock prevents an executor response racing ahead of this callback.
  if (!GoAbilityWebProtocol((uintptr_t)userdata, p->token, url, method)) {
    pending = p->next;
    free(p);
    *intercept = false;
  }
  pthread_mutex_unlock(&lock);
  OH_ArkWeb_ReleaseString(url);
  OH_ArkWeb_ReleaseString(method);
}
int og_web_bind_protocol(const char *id, const char *scheme, uint64_t binding) {
  OHAbility_WebviewProtocol protocol = {.on_start = protocol_start,
                                        .on_stop = protocol_stop,
                                        .userdata = (void *)(uintptr_t)binding};
  return OHAbility_Webview_BindProtocol(id, scheme, &protocol);
}
void og_web_protocol_reply(uint64_t token, int status, const char *mime,
                           const unsigned char *data, size_t length) {
  pthread_once(&once, init_lock);
  pthread_mutex_lock(&lock);
  PendingProtocol *p = pending;
  while (p && p->token != token)
    p = p->next;
  if (!p) {
    pthread_mutex_unlock(&lock);
    return;
  }
  p->refs++;
  ArkWeb_Response *response = NULL;
  OH_ArkWeb_CreateResponse(&response);
  int rc = response ? OH_ArkWebResponse_SetStatus(response, status) : -1;
  if (!rc)
    rc = OH_ArkWebResponse_SetMimeType(
        response, mime ? mime : "application/octet-stream");
  if (!rc)
    rc = OH_ArkWebResourceHandler_DidReceiveResponse(p->handler, response);
  if (!rc && !p->stopped && length)
    rc = OH_ArkWebResourceHandler_DidReceiveData(p->handler, data,
                                                 (int64_t)length);
  if (!p->stopped) {
    if (rc)
      OH_ArkWebResourceHandler_DidFailWithError(p->handler, ARKWEB_ERR_FAILED);
    else
      OH_ArkWebResourceHandler_DidFinish(p->handler);
  }
  if (response)
    OH_ArkWeb_DestroyResponse(response);
  release(p);
  pthread_mutex_unlock(&lock);
}
void og_web_protocol_cancel_all(void) {
  pthread_once(&once, init_lock);
  pthread_mutex_lock(&lock);
  while (pending) {
    PendingProtocol *p = pending;
    pending = p->next;
    p->stopped = 1;
    OH_ArkWebResourceHandler_DidFailWithError(p->handler, ARKWEB_ERR_ABORTED);
    release(p);
  }
  pthread_mutex_unlock(&lock);
}
