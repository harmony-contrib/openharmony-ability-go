#ifndef ABILITY_GO_SYSTEMAUTH_BRIDGE_H
#define ABILITY_GO_SYSTEMAUTH_BRIDGE_H

#include <stdint.h>

enum {
  OG_AUTH_METHOD_UNAVAILABLE = 0,
  OG_AUTH_METHOD_BIOMETRIC = 1,
  OG_AUTH_METHOD_DEVICE_PASSWORD = 2,
};

enum {
  OG_AUTH_RESULT_OK = 0,
  OG_AUTH_RESULT_UNAVAILABLE = 1,
  OG_AUTH_RESULT_CANCELED = 2,
  OG_AUTH_RESULT_FOREGROUND_REQUIRED = 3,
  OG_AUTH_RESULT_FAILED = 4,
};

int og_systemauth_method(uint64_t token);
int og_systemauth_verify(uint64_t token, const char *reason);
int og_systemauth_cancel(uint64_t token);

#endif
