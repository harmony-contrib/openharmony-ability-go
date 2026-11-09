#ifndef ABILITY_GO_WEBVIEW_PROTOCOL_H
#define ABILITY_GO_WEBVIEW_PROTOCOL_H
#include <stddef.h>
#include <stdint.h>
int og_web_bind_protocol(const char *id, const char *scheme, uint64_t binding);
void og_web_protocol_reply(uint64_t request, int status, const char *mime,
                           const unsigned char *data, size_t length);
void og_web_protocol_cancel_all(void);
#endif
