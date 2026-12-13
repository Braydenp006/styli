// Audire's transcriber on Android: whisper.cpp over a recording's raw audio (16 kHz, 16-bit, mono, as the app records
// it), called from Whisper.kt. Nothing leaves the device.

#include <jni.h>
#include <stdatomic.h>
#include <stdbool.h>
#include <stdint.h>
#include <stdio.h>
#include <stdlib.h>
#include <string.h>

#include "whisper.h"

static atomic_bool stop_asked;

struct progress {
    JNIEnv *env;
    jobject listener;
    jmethodID on_progress;
};

static void on_progress(struct whisper_context *ctx, struct whisper_state *state, int percent, void *user) {
    (void)ctx;
    (void)state;
    struct progress *p = user;
    if (p->listener != NULL) (*p->env)->CallVoidMethod(p->env, p->listener, p->on_progress, (jint)percent);
}

static bool on_abort(void *user) {
    (void)user;
    return atomic_load(&stop_asked);
}

static void fail(JNIEnv *env, const char *why) {
    jclass ex = (*env)->FindClass(env, "java/io/IOException");
    if (ex != NULL) (*env)->ThrowNew(env, ex, why);
}

// Reads a raw recording as whisper's samples (-1 to 1). Returns NULL if it can't be read.
static float *read_raw(const char *path, int *count) {
    FILE *f = fopen(path, "rb");
    if (f == NULL) return NULL;
    if (fseek(f, 0, SEEK_END) != 0) { fclose(f); return NULL; }
    long size = ftell(f);
    if (size < 0 || fseek(f, 0, SEEK_SET) != 0) { fclose(f); return NULL; }
    int n = (int)(size / 2);
    float *out = malloc(sizeof(float) * (n > 0 ? n : 1));
    int16_t buf[4096];
    int got = 0;
    while (out != NULL && got < n) {
        size_t want = (size_t)(n - got) < 4096 ? (size_t)(n - got) : 4096;
        size_t r = fread(buf, 2, want, f);
        if (r == 0) break;
        for (size_t i = 0; i < r; i++) out[got + (int)i] = (float)buf[i] / 32768.0f;
        got += (int)r;
    }
    fclose(f);
    *count = got;
    return out;
}

// Whisper.stop: asks a transcription in progress to stop (it then fails with "stopped").
JNIEXPORT void JNICALL Java_app_styli_ink_Whisper_stop(JNIEnv *env, jclass cls) {
    (void)env;
    (void)cls;
    atomic_store(&stop_asked, true);
}

// Whisper.run: each segment as UTF-8 bytes "start_ms\tend_ms\ttext"; throws IOException with the reason on failure.
JNIEXPORT jobjectArray JNICALL Java_app_styli_ink_Whisper_run(JNIEnv *env, jclass cls, jstring jmodel, jstring jraw, jint threads, jobject listener) {
    (void)cls;
    atomic_store(&stop_asked, false);
    const char *model = (*env)->GetStringUTFChars(env, jmodel, NULL);
    const char *raw = (*env)->GetStringUTFChars(env, jraw, NULL);
    jobjectArray result = NULL;
    struct whisper_context *ctx = NULL;
    int n = 0;
    float *pcm = read_raw(raw, &n);
    if (pcm == NULL) { fail(env, "the recording couldn't be read"); goto done; }

    struct whisper_context_params cp = whisper_context_default_params();
    cp.use_gpu = false;
    ctx = whisper_init_from_file_with_params(model, cp);
    if (ctx == NULL) { fail(env, "the speech model couldn't be loaded"); goto done; }

    struct progress p = {env, listener, NULL};
    if (listener != NULL) {
        jclass lc = (*env)->GetObjectClass(env, listener);
        p.on_progress = (*env)->GetMethodID(env, lc, "onProgress", "(I)V");
        if (p.on_progress == NULL) goto done; // NoSuchMethodError is pending
    }
    struct whisper_full_params wp = whisper_full_default_params(WHISPER_SAMPLING_GREEDY);
    wp.n_threads = threads > 0 ? threads : 4;
    wp.language = "auto";
    wp.translate = false;
    wp.print_progress = false;
    wp.print_realtime = false;
    wp.print_timestamps = false;
    wp.print_special = false;
    wp.progress_callback = on_progress;
    wp.progress_callback_user_data = &p;
    wp.abort_callback = on_abort;
    wp.abort_callback_user_data = NULL;
    if (whisper_full(ctx, wp, pcm, n) != 0) {
        fail(env, atomic_load(&stop_asked) ? "stopped" : "the speech model couldn't transcribe this recording");
        goto done;
    }
    if ((*env)->ExceptionCheck(env)) goto done; // thrown by the progress listener

    int segs = whisper_full_n_segments(ctx);
    jclass bytes = (*env)->FindClass(env, "[B");
    result = (*env)->NewObjectArray(env, segs, bytes, NULL);
    for (int i = 0; result != NULL && i < segs; i++) {
        const char *text = whisper_full_get_segment_text(ctx, i);
        long long t0 = (long long)whisper_full_get_segment_t0(ctx, i) * 10; // whisper counts in 10 ms steps
        long long t1 = (long long)whisper_full_get_segment_t1(ctx, i) * 10;
        size_t len = strlen(text) + 48;
        char *line = malloc(len);
        if (line == NULL) break;
        int w = snprintf(line, len, "%lld\t%lld\t%s", t0, t1, text);
        jbyteArray b = (*env)->NewByteArray(env, w);
        if (b != NULL) {
            (*env)->SetByteArrayRegion(env, b, 0, w, (const jbyte *)line);
            (*env)->SetObjectArrayElement(env, result, i, b);
            (*env)->DeleteLocalRef(env, b);
        }
        free(line);
    }

done:
    if (ctx != NULL) whisper_free(ctx);
    free(pcm);
    (*env)->ReleaseStringUTFChars(env, jmodel, model);
    (*env)->ReleaseStringUTFChars(env, jraw, raw);
    return result;
}

// ---- Live transcription while recording: the last few seconds, again and again, with a model kept loaded ----

static struct whisper_context *live_ctx;
static char *live_path;

// Whisper.liveRun: what was said in pcm (raw 16 kHz, 16-bit little-endian mono), as one line of UTF-8 bytes. The model
// stays loaded between calls (Whisper.kt calls it one at a time) until Whisper.liveFree. NULL if it can't be heard.
JNIEXPORT jbyteArray JNICALL Java_app_styli_ink_Whisper_liveRun(JNIEnv *env, jclass cls, jstring jmodel, jbyteArray jpcm, jint threads) {
    (void)cls;
    const char *model = (*env)->GetStringUTFChars(env, jmodel, NULL);
    if (live_ctx == NULL || live_path == NULL || strcmp(live_path, model) != 0) {
        if (live_ctx != NULL) whisper_free(live_ctx);
        free(live_path);
        struct whisper_context_params cp = whisper_context_default_params();
        cp.use_gpu = false;
        live_ctx = whisper_init_from_file_with_params(model, cp);
        live_path = live_ctx != NULL ? strdup(model) : NULL;
    }
    (*env)->ReleaseStringUTFChars(env, jmodel, model);
    if (live_ctx == NULL) return NULL;

    jsize bytes = (*env)->GetArrayLength(env, jpcm);
    int n = bytes / 2;
    if (n <= 0) return NULL;
    float *pcm = malloc(sizeof(float) * n);
    if (pcm == NULL) return NULL;
    jbyte *raw = (*env)->GetByteArrayElements(env, jpcm, NULL);
    for (int i = 0; i < n; i++) {
        int16_t v = (int16_t)((uint8_t)raw[2 * i] | ((uint8_t)raw[2 * i + 1] << 8));
        pcm[i] = (float)v / 32768.0f;
    }
    (*env)->ReleaseByteArrayElements(env, jpcm, raw, JNI_ABORT);

    struct whisper_full_params wp = whisper_full_default_params(WHISPER_SAMPLING_GREEDY);
    wp.n_threads = threads > 0 ? threads : 2;
    wp.language = "auto";
    wp.translate = false;
    wp.no_context = true;
    wp.no_timestamps = true;
    wp.print_progress = false;
    wp.print_realtime = false;
    wp.print_timestamps = false;
    wp.print_special = false;
    int ok = whisper_full(live_ctx, wp, pcm, n) == 0;
    free(pcm);
    if (!ok) return NULL;

    size_t len = 0;
    int segs = whisper_full_n_segments(live_ctx);
    for (int i = 0; i < segs; i++) len += strlen(whisper_full_get_segment_text(live_ctx, i));
    char *line = malloc(len + 1);
    if (line == NULL) return NULL;
    line[0] = '\0';
    for (int i = 0; i < segs; i++) strcat(line, whisper_full_get_segment_text(live_ctx, i));
    jbyteArray b = (*env)->NewByteArray(env, (jsize)len);
    if (b != NULL) (*env)->SetByteArrayRegion(env, b, 0, (jsize)len, (const jbyte *)line);
    free(line);
    return b;
}

// Whisper.liveFree: lets go of live transcription's model (the recording stopped).
JNIEXPORT void JNICALL Java_app_styli_ink_Whisper_liveFree(JNIEnv *env, jclass cls) {
    (void)env;
    (void)cls;
    if (live_ctx != NULL) whisper_free(live_ctx);
    live_ctx = NULL;
    free(live_path);
    live_path = NULL;
}
