//go:build openharmony && cgo
#include "webview_protocol.h"
extern int GoAbilityWebDuplex(uint64_t, uint64_t, char *, char *,
                              OHAbility_WebHeader *, size_t);
extern void GoAbilityWebProtocolStop(uint64_t);
static int request(uint64_t token, const char *url, const char *method,
                   const OHAbility_WebHeader *headers, size_t count,
                   void *userdata) {
  return GoAbilityWebDuplex((uintptr_t)userdata, token, (char *)url,
                            (char *)method, (OHAbility_WebHeader *)headers,
                            count);
}
static void stop(uint64_t token, void *userdata) {
  (void)userdata;
  GoAbilityWebProtocolStop(token);
}
int og_web_bind_protocol(const char *id, const char *scheme, uint64_t binding) {
  OHAbility_WebDuplexCallbacks callbacks = {request, stop,
                                            (void *)(uintptr_t)binding};
  return OHAbility_Webview_BindDuplex(id, scheme, &callbacks);
}
