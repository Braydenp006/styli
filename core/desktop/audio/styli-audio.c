/* styli-audio: what the desktop app records with, and how it writes and reads its audio files (Ogg Opus).
 *
 *   styli-audio record [--system]           writes raw 16 kHz, 16-bit mono to stdout until interrupted: the microphone,
 *                                           or with --system what goes to the speakers or headphones
 *   styli-audio encode OUT.opus IN.raw...   mixes raw 16 kHz, 16-bit mono files into one Ogg Opus file (mono, 20 kbit/s)
 *   styli-audio decode IN.opus OUT.wav      writes an Ogg Opus file as a 16 kHz, 16-bit mono WAV, for whisper.cpp
 *
 * Errors go to stderr as one line, "styli-audio: CODE: words", and the exit status is 1. Codes: usage, no-microphone,
 * no-system-sound, read, write, format, opus.
 *
 * The Go core runs it as a program (core/internal/recorder), so the core stays free of cgo. See CMakeLists.txt for the
 * libraries and their licences. */

#define MA_NO_DECODING
#define MA_NO_ENCODING
#define MA_NO_GENERATION
#define MA_NO_RESOURCE_MANAGER
#define MA_NO_NODE_GRAPH
#define MA_NO_ENGINE
#define MINIAUDIO_IMPLEMENTATION
#include "miniaudio.h"

#include <ogg/ogg.h>
#include <opus.h>

#include <signal.h>
#include <stdint.h>
#include <stdio.h>
#include <stdlib.h>
#include <string.h>
#ifdef _WIN32
#include <fcntl.h>
#include <io.h>
#endif

#define RATE 16000         /* every raw file and WAV is 16 kHz mono, as whisper.cpp wants */
#define FRAME 320          /* 20 ms at 16 kHz: one Opus packet */
#define BITRATE 20000      /* about 9 MB an hour */
#define VERSION "styli-audio 1"

static int fail(const char *code, const char *words) {
	fprintf(stderr, "styli-audio: %s: %s\n", code, words);
	return 1;
}

/* ---- record ---- */

static volatile sig_atomic_t stopping = 0;
static void on_signal(int sig) { (void)sig; stopping = 1; }

static ma_pcm_rb ring;

static void on_data(ma_device *dev, void *out, const void *in, ma_uint32 frames) {
	(void)dev; (void)out;
	while (frames > 0) {
		ma_uint32 n = frames;
		void *dst;
		if (ma_pcm_rb_acquire_write(&ring, &n, &dst) != MA_SUCCESS || n == 0) return; /* full: the writer fell behind */
		memcpy(dst, in, n * sizeof(int16_t));
		ma_pcm_rb_commit_write(&ring, n);
		in = (const int16_t *)in + n;
		frames -= n;
	}
}

static int record(int system) {
	signal(SIGINT, on_signal);
	signal(SIGTERM, on_signal);
#ifdef _WIN32
	_setmode(_fileno(stdout), _O_BINARY);
#endif
	if (ma_pcm_rb_init(ma_format_s16, 1, RATE * 4, NULL, NULL, &ring) != MA_SUCCESS) /* 4 seconds of room */
		return fail("no-microphone", "out of memory");

	ma_context ctx;
	ma_device_config cfg;
	ma_device_id id;
	const char *code = system ? "no-system-sound" : "no-microphone";
	int have_ctx = 0;

#if defined(_WIN32)
	/* Windows: WASAPI loopback records what plays on the default output. */
	cfg = ma_device_config_init(system ? ma_device_type_loopback : ma_device_type_capture);
	if (ma_context_init(NULL, 0, NULL, &ctx) != MA_SUCCESS) return fail(code, "no sound system found");
	have_ctx = 1;
#elif defined(__APPLE__)
	if (system) return fail(code, "recording this computer's sound isn't built for macOS yet");
	cfg = ma_device_config_init(ma_device_type_capture);
	if (ma_context_init(NULL, 0, NULL, &ctx) != MA_SUCCESS) return fail(code, "no sound system found");
	have_ctx = 1;
#else
	/* Linux: the computer's sound is the default output's monitor, which PulseAudio and PipeWire (through its
	 * PulseAudio service) both offer under this name. Plain ALSA has none. */
	cfg = ma_device_config_init(ma_device_type_capture);
	if (system) {
		ma_backend pulse[] = {ma_backend_pulseaudio};
		if (ma_context_init(pulse, 1, NULL, &ctx) != MA_SUCCESS)
			return fail(code, "needs PulseAudio or PipeWire, which this computer doesn't seem to run");
		have_ctx = 1;
		memset(&id, 0, sizeof id);
		strncpy(id.pulse, "@DEFAULT_MONITOR@", sizeof id.pulse - 1);
		cfg.capture.pDeviceID = &id;
	} else {
		if (ma_context_init(NULL, 0, NULL, &ctx) != MA_SUCCESS) return fail(code, "no sound system found");
		have_ctx = 1;
	}
#endif
	cfg.capture.format = ma_format_s16;
	cfg.capture.channels = 1;
	cfg.sampleRate = RATE;
	cfg.periodSizeInMilliseconds = 20;
	cfg.dataCallback = on_data;

	ma_device dev;
	if (ma_device_init(&ctx, &cfg, &dev) != MA_SUCCESS) {
		if (have_ctx) ma_context_uninit(&ctx);
		return fail(code, system ? "can't open this computer's sound" : "can't open the microphone");
	}
	if (ma_device_start(&dev) != MA_SUCCESS) {
		ma_device_uninit(&dev);
		ma_context_uninit(&ctx);
		return fail(code, "can't start recording");
	}

	/* The sound arrives on miniaudio's own thread; this one writes it out, so a slow reader never stalls the device. */
	int err = 0;
	for (;;) {
		int last = stopping;
		if (last) ma_device_stop(&dev); /* nothing more arrives; write out what's left */
		for (;;) {
			ma_uint32 n = RATE; /* up to a second at a time */
			void *src;
			if (ma_pcm_rb_acquire_read(&ring, &n, &src) != MA_SUCCESS || n == 0) break;
			size_t w = fwrite(src, sizeof(int16_t), n, stdout);
			ma_pcm_rb_commit_read(&ring, n);
			if (w != n) { err = 1; break; }
		}
		if (err || fflush(stdout) != 0) { err = 1; break; }
		if (last) break;
		ma_sleep(20);
	}
	ma_device_uninit(&dev);
	ma_context_uninit(&ctx);
	ma_pcm_rb_uninit(&ring);
	return err ? fail("write", "the app stopped reading") : 0;
}

/* ---- encode ---- */

static void put16(unsigned char *p, unsigned v) { p[0] = v & 0xff; p[1] = (v >> 8) & 0xff; }
static void put32(unsigned char *p, uint32_t v) { put16(p, v & 0xffff); put16(p + 2, v >> 16); }

static int write_pages(ogg_stream_state *os, FILE *out, int flush) {
	ogg_page pg;
	while (flush ? ogg_stream_flush(os, &pg) : ogg_stream_pageout(os, &pg)) {
		if (fwrite(pg.header, 1, pg.header_len, out) != (size_t)pg.header_len) return -1;
		if (fwrite(pg.body, 1, pg.body_len, out) != (size_t)pg.body_len) return -1;
	}
	return 0;
}

static int encode(const char *outpath, int nin, char **inpaths) {
	FILE *in[8];
	if (nin > 8) return fail("usage", "at most 8 sources");
	for (int i = 0; i < nin; i++) {
		in[i] = fopen(inpaths[i], "rb");
		if (!in[i]) return fail("read", inpaths[i]);
	}
	int oerr;
	OpusEncoder *enc = opus_encoder_create(RATE, 1, OPUS_APPLICATION_VOIP, &oerr);
	if (!enc) return fail("opus", opus_strerror(oerr));
	opus_encoder_ctl(enc, OPUS_SET_BITRATE(BITRATE));
	opus_encoder_ctl(enc, OPUS_SET_SIGNAL(OPUS_SIGNAL_VOICE));
	opus_encoder_ctl(enc, OPUS_SET_COMPLEXITY(10));
	opus_int32 lookahead = 0;
	opus_encoder_ctl(enc, OPUS_GET_LOOKAHEAD(&lookahead)); /* at 16 kHz */
	unsigned preskip = (unsigned)lookahead * 3;               /* the header counts at 48 kHz */

	FILE *out = fopen(outpath, "wb");
	if (!out) return fail("write", outpath);
	ogg_stream_state os;
	ogg_stream_init(&os, 0x5374796c); /* "Styl": one stream, so any serial number will do */

	/* RFC 7845: OpusHead alone on the first page, then OpusTags on its own page(s). */
	unsigned char head[19];
	memcpy(head, "OpusHead", 8);
	head[8] = 1;  /* version */
	head[9] = 1;  /* channels */
	put16(head + 10, preskip);
	put32(head + 12, RATE); /* the rate it was recorded at, for information */
	put16(head + 16, 0);    /* output gain */
	head[18] = 0;           /* channel mapping family */
	ogg_packet op = {head, sizeof head, 1, 0, 0, 0};
	ogg_stream_packetin(&os, &op);
	int werr = write_pages(&os, out, 1);

	const char *vendor = VERSION;
	unsigned vlen = (unsigned)strlen(vendor);
	unsigned char tags[64];
	memcpy(tags, "OpusTags", 8);
	put32(tags + 8, vlen);
	memcpy(tags + 12, vendor, vlen);
	put32(tags + 12 + vlen, 0); /* no comments */
	ogg_packet tp = {tags, 16 + vlen, 0, 0, 0, 1};
	ogg_stream_packetin(&os, &tp);
	if (!werr) werr = write_pages(&os, out, 1);

	/* Mix 20 ms at a time. A source that has ended counts as silence until all have. The encoder holds back
	 * lookahead samples, so silence is fed past the end until everything real is out; the last page's granule
	 * position then trims the decoder's output to the exact length (end trimming). */
	int16_t buf[FRAME], pcm[FRAME];
	unsigned char packet[1500];
	int64_t real = 0, fed = 0, packetno = 2;
	int ended = 0;
	while (!werr) {
		int32_t mix[FRAME] = {0};
		size_t most = 0;
		if (!ended) {
			for (int i = 0; i < nin; i++) {
				size_t n = fread(buf, sizeof(int16_t), FRAME, in[i]);
				if (ferror(in[i])) { werr = -2; break; }
				for (size_t k = 0; k < n; k++) mix[k] += buf[k];
				if (n > most) most = n;
			}
			if (werr) break;
			real += (int64_t)most;
			if (most < FRAME) ended = 1;
		}
		if (ended && fed >= real + lookahead) break;
		for (int k = 0; k < FRAME; k++) pcm[k] = (int16_t)(mix[k] > 32767 ? 32767 : mix[k] < -32768 ? -32768 : mix[k]);
		opus_int32 len = opus_encode(enc, pcm, FRAME, packet, sizeof packet);
		if (len < 0) { opus_encoder_destroy(enc); fclose(out); return fail("opus", opus_strerror(len)); }
		fed += FRAME;
		int last = ended && fed >= real + lookahead;
		ogg_int64_t granule = last ? (ogg_int64_t)preskip + real * 3 : (ogg_int64_t)fed * 3;
		ogg_packet ap = {packet, len, 0, last, granule, packetno++};
		ogg_stream_packetin(&os, &ap);
		werr = write_pages(&os, out, last);
		if (last) break;
	}
	ogg_stream_clear(&os);
	opus_encoder_destroy(enc);
	for (int i = 0; i < nin; i++) fclose(in[i]);
	if (werr == -2) { fclose(out); return fail("read", "a source couldn't be read"); }
	if (werr || fflush(out) != 0) { fclose(out); return fail("write", outpath); }
	if (fclose(out) != 0) return fail("write", outpath);
	return 0;
}

/* ---- decode ---- */

static int wav_header(FILE *f, uint32_t bytes) {
	unsigned char h[44];
	memcpy(h, "RIFF", 4);
	put32(h + 4, 36 + bytes);
	memcpy(h + 8, "WAVEfmt ", 8);
	put32(h + 16, 16);
	put16(h + 20, 1); /* PCM */
	put16(h + 22, 1); /* mono */
	put32(h + 24, RATE);
	put32(h + 28, RATE * 2);
	put16(h + 32, 2);
	put16(h + 34, 16);
	memcpy(h + 36, "data", 4);
	put32(h + 40, bytes);
	return fwrite(h, 1, sizeof h, f) == sizeof h ? 0 : -1;
}

static unsigned get16(const unsigned char *p) { return p[0] | (p[1] << 8); }

static int decode(const char *inpath, const char *outpath) {
	FILE *in = fopen(inpath, "rb");
	if (!in) return fail("read", inpath);
	FILE *out = fopen(outpath, "wb");
	if (!out) { fclose(in); return fail("write", outpath); }
	if (wav_header(out, 0)) { fclose(in); fclose(out); return fail("write", outpath); }

	ogg_sync_state oy;
	ogg_stream_state os;
	ogg_sync_init(&oy);
	int have_stream = 0, packets = 0, channels = 1, done = 0;
	const char *bad = NULL;
	OpusDecoder *dec = NULL;
	int64_t skip = 0;     /* samples (16 kHz) still to drop from the start: pre-skip */
	int64_t written = 0;  /* samples written */
	int64_t limit = -1;   /* the stream's end, from the last page's granule position, once known */
	unsigned preskip = 0;
	static opus_int16 pcm[5760 * 2]; /* 120 ms at 48 kHz, two channels: the most one packet can hold */
	static opus_int16 mono[5760];

	while (!done && !bad) {
		char *b = ogg_sync_buffer(&oy, 8192);
		size_t n = fread(b, 1, 8192, in);
		ogg_sync_wrote(&oy, (long)n);
		if (n == 0) done = 1;
		ogg_page pg;
		while (!bad && ogg_sync_pageout(&oy, &pg) == 1) {
			if (!have_stream) {
				ogg_stream_init(&os, ogg_page_serialno(&pg));
				have_stream = 1;
			}
			if (ogg_page_serialno(&pg) != os.serialno) continue; /* another stream in the file: not ours */
			ogg_stream_pagein(&os, &pg);
			if (ogg_page_eos(&pg) && ogg_page_granulepos(&pg) >= 0)
				limit = (ogg_page_granulepos(&pg) - (int64_t)preskip) / 3;
			ogg_packet op;
			while (!bad && ogg_stream_packetout(&os, &op) == 1) {
				packets++;
				if (packets == 1) {
					if (op.bytes < 19 || memcmp(op.packet, "OpusHead", 8) != 0) { bad = "not an Opus file"; break; }
					channels = op.packet[9];
					if (channels < 1 || channels > 2 || op.packet[18] != 0) { bad = "only mono and stereo Opus are read"; break; }
					preskip = get16(op.packet + 10);
					skip = preskip / 3;
					int oerr;
					dec = opus_decoder_create(RATE, channels, &oerr);
					if (!dec) { bad = opus_strerror(oerr); break; }
					continue;
				}
				if (packets == 2) continue; /* OpusTags */
				int got = opus_decode(dec, op.packet, op.bytes, pcm, 1920, 0);
				if (got < 0) { bad = opus_strerror(got); break; }
				for (int i = 0; i < got; i++)
					mono[i] = channels == 1 ? pcm[i] : (opus_int16)(((int)pcm[2 * i] + pcm[2 * i + 1]) / 2);
				int from = 0;
				if (skip > 0) { from = skip >= got ? got : (int)skip; skip -= from; }
				int count = got - from;
				if (limit >= 0 && written + count > limit) count = limit > written ? (int)(limit - written) : 0;
				if (count > 0 && fwrite(mono + from, sizeof(int16_t), count, out) != (size_t)count) { bad = "write"; break; }
				written += count > 0 ? count : 0;
			}
		}
		if (ferror(in)) bad = "read";
	}
	if (have_stream) ogg_stream_clear(&os);
	ogg_sync_clear(&oy);
	if (dec) opus_decoder_destroy(dec);
	fclose(in);
	if (!bad && packets < 1) bad = "not an Opus file";
	if (!bad && (fseek(out, 0, SEEK_SET) != 0 || wav_header(out, (uint32_t)(written * 2)) != 0)) bad = "write";
	if (fclose(out) != 0 && !bad) bad = "write";
	if (bad) {
		remove(outpath);
		if (strcmp(bad, "write") == 0) return fail("write", outpath);
		if (strcmp(bad, "read") == 0) return fail("read", inpath);
		return fail("format", bad);
	}
	return 0;
}

int main(int argc, char **argv) {
	if (argc >= 2 && strcmp(argv[1], "record") == 0) {
		if (argc == 2) return record(0);
		if (argc == 3 && strcmp(argv[2], "--system") == 0) return record(1);
	} else if (argc >= 4 && strcmp(argv[1], "encode") == 0) {
		return encode(argv[2], argc - 3, argv + 3);
	} else if (argc == 4 && strcmp(argv[1], "decode") == 0) {
		return decode(argv[2], argv[3]);
	} else if (argc == 2 && strcmp(argv[1], "version") == 0) {
		puts(VERSION);
		return 0;
	}
	return fail("usage", "styli-audio record [--system] | encode OUT.opus IN.raw... | decode IN.opus OUT.wav | version");
}
