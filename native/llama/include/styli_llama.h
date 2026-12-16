// On-device AI for the apps: one job at a time on a GGUF model with llama.cpp, the model loaded for the job and freed
// after it (docs/LOCAL-AI.md). Compiled into the Android app (android/llama, through JNI) and the iPhone app (through
// Swift), so the two run the same code.
#pragma once

#include <stddef.h>

#ifdef __cplusplus
extern "C" {
#endif

// Answers a chat of one system and one user message. image (a PNG or JPEG, may be NULL) needs mmproj, the model's
// vision part. Returns the answer, or NULL with *err set to why. Free both with styli_llama_free.
char *styli_llama_complete(const char *model, const char *mmproj, const char *system, const char *user,
                           const unsigned char *image, size_t image_len, char **err);

// The embedding of text as *n floats, or NULL with *err set. Free both with styli_llama_free.
float *styli_llama_embed(const char *model, const char *text, int *n, char **err);

void styli_llama_free(void *p);

#ifdef __cplusplus
}
#endif
