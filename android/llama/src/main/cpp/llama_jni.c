// The JNI side of LocalLlamaEngine.kt: hands its calls to native/llama/styli_llama.cpp and turns a failure into an
// IOException carrying the reason, for the person to read.
#include <jni.h>
#include <stdlib.h>

#include "styli_llama.h"

static void fail(JNIEnv *env, const char *why) {
    jclass ex = (*env)->FindClass(env, "java/io/IOException");
    if (ex != NULL) (*env)->ThrowNew(env, ex, why ? why : "On-device AI failed.");
}

static const char *chars(JNIEnv *env, jstring s) { return s ? (*env)->GetStringUTFChars(env, s, NULL) : ""; }
static void release(JNIEnv *env, jstring s, const char *c) { if (s) (*env)->ReleaseStringUTFChars(env, s, c); }

JNIEXPORT jstring JNICALL Java_app_styli_ink_LocalLlamaEngine_nativeComplete(JNIEnv *env, jobject self, jstring model,
        jstring mmproj, jstring system, jstring user, jbyteArray image) {
    (void)self;
    const char *m = chars(env, model), *p = chars(env, mmproj), *s = chars(env, system), *u = chars(env, user);
    jbyte *img = NULL;
    jsize len = 0;
    if (image != NULL && (len = (*env)->GetArrayLength(env, image)) > 0) img = (*env)->GetByteArrayElements(env, image, NULL);
    char *err = NULL;
    char *out = styli_llama_complete(m, p, s, u, (const unsigned char *)img, (size_t)len, &err);
    if (img) (*env)->ReleaseByteArrayElements(env, image, img, JNI_ABORT);
    release(env, model, m); release(env, mmproj, p); release(env, system, s); release(env, user, u);
    if (out == NULL) { fail(env, err); styli_llama_free(err); return NULL; }
    jstring r = (*env)->NewStringUTF(env, out);
    styli_llama_free(out);
    return r;
}

JNIEXPORT jfloatArray JNICALL Java_app_styli_ink_LocalLlamaEngine_nativeEmbed(JNIEnv *env, jobject self, jstring model, jstring text) {
    (void)self;
    const char *m = chars(env, model), *t = chars(env, text);
    char *err = NULL;
    int n = 0;
    float *v = styli_llama_embed(m, t, &n, &err);
    release(env, model, m); release(env, text, t);
    if (v == NULL) { fail(env, err); styli_llama_free(err); return NULL; }
    jfloatArray r = (*env)->NewFloatArray(env, n);
    if (r != NULL) (*env)->SetFloatArrayRegion(env, r, 0, n, v);
    styli_llama_free(v);
    return r;
}
