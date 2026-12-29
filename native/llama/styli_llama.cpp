// See styli_llama.h. Written against llama.cpp b13358 (its batch_ext and llama_process API).
#include "include/styli_llama.h"

#include <algorithm>
#include <cstdlib>
#include <cstring>
#include <memory>
#include <mutex>
#include <string>
#include <vector>

#if __APPLE__ // the iPhone app takes llama.cpp as its released llama.framework
#include <llama/llama.h>
#include <llama/mtmd.h>
#include <llama/mtmd-helper.h>
#else
#include "llama.h"
#include "mtmd.h"
#include "mtmd-helper.h"
#endif

namespace {

constexpr int kMaxAnswer = 2048;   // tokens; a page of handwriting or a filled-out note fits
constexpr int kMaxContext = 8192;  // prompt and answer together; more would not fit a phone's memory

std::once_flag backend_once;

void init_backend() {
    std::call_once(backend_once, [] {
        llama_backend_init();
        llama_log_set([](ggml_log_level, const char *, void *) {}, nullptr); // its chatter has no reader on a phone
        mtmd_helper_log_set([](ggml_log_level, const char *, void *) {}, nullptr);
    });
}

char *dup(const std::string &s) {
    char *p = static_cast<char *>(std::malloc(s.size() + 1));
    if (p) std::memcpy(p, s.c_str(), s.size() + 1);
    return p;
}

void *fail(char **err, const std::string &why) {
    if (err) *err = dup(why);
    return nullptr;
}

struct ModelFree { void operator()(llama_model *m) const { llama_model_free(m); } };
struct ContextFree { void operator()(llama_context *c) const { llama_free(c); } };
struct BatchFree { void operator()(llama_batch_ext *b) const { llama_batch_ext_free(b); } };
struct SamplerFree { void operator()(llama_sampler *s) const { llama_sampler_free(s); } };
struct MtmdFree { void operator()(mtmd_context *m) const { mtmd_free(m); } };
struct ChunksFree { void operator()(mtmd_input_chunks *c) const { mtmd_input_chunks_free(c); } };
struct BitmapFree { void operator()(mtmd_bitmap *b) const { mtmd_bitmap_free(b); } };

std::unique_ptr<llama_model, ModelFree> load(const char *path) {
    llama_model_params p = llama_model_default_params();
    return std::unique_ptr<llama_model, ModelFree>(llama_model_load_from_file(path, p));
}

std::vector<llama_token> tokenize(const llama_vocab *vocab, const std::string &text, bool special) {
    int n = -llama_tokenize(vocab, text.c_str(), (int32_t)text.size(), nullptr, 0, true, special);
    if (n <= 0) return {};
    std::vector<llama_token> out(n);
    if (llama_tokenize(vocab, text.c_str(), (int32_t)text.size(), out.data(), n, true, special) < 0) return {};
    return out;
}

// The chat as the model's own template writes it, ending where the answer starts.
bool chat_prompt(const llama_model *model, const std::string &system, const std::string &user, std::string &out) {
    std::vector<llama_chat_message> msgs;
    if (!system.empty()) msgs.push_back({"system", system.c_str()});
    msgs.push_back({"user", user.c_str()});
    const char *tmpl = llama_model_chat_template(model, nullptr);
    std::vector<char> buf(2 * (system.size() + user.size()) + 512);
    int n = llama_chat_apply_template(tmpl, msgs.data(), msgs.size(), true, buf.data(), (int32_t)buf.size());
    if (n > (int)buf.size()) {
        buf.resize(n);
        n = llama_chat_apply_template(tmpl, msgs.data(), msgs.size(), true, buf.data(), (int32_t)buf.size());
    }
    if (n < 0) return false;
    out.assign(buf.data(), n);
    return true;
}

// Puts tokens in the batch at positions from pos, the last one giving the next token's odds.
void fill(llama_batch_ext *batch, const llama_token *tokens, int n, llama_pos pos) {
    llama_batch_ext_clear(batch);
    for (int i = 0; i < n; i++) {
        int idx = llama_batch_ext_add_token(batch, 0, tokens[i]);
        llama_pos p = pos + i;
        llama_batch_ext_set_pos(batch, idx, &p);
    }
    llama_batch_ext_set_output_logits(batch, n - 1, true);
}

} // namespace

extern "C" char *styli_llama_complete(const char *model_path, const char *mmproj, const char *system, const char *user,
                                      const unsigned char *image, size_t image_len, char **err) {
    init_backend();
    auto model = load(model_path);
    if (!model) return static_cast<char *>(fail(err, "Could not load the model. The file may be damaged; delete it and download it again."));
    const llama_vocab *vocab = llama_model_get_vocab(model.get());
    bool vision = image != nullptr && image_len > 0;

    std::unique_ptr<mtmd_context, MtmdFree> mctx;
    std::string user_text = user ? user : "";
    if (vision) {
        if (!mmproj || !*mmproj) return static_cast<char *>(fail(err, "This model can't read pictures: its vision part is not downloaded."));
        mtmd_context_params mp = mtmd_context_params_default();
        mp.print_timings = false;
        mp.warmup = false;
        mctx.reset(mtmd_init_from_file(mmproj, model.get(), mp));
        if (!mctx) return static_cast<char *>(fail(err, "Could not load the model's vision part."));
        user_text = std::string(mtmd_default_marker()) + "\n" + user_text;
    }
    std::string prompt;
    if (!chat_prompt(model.get(), system ? system : "", user_text, prompt))
        return static_cast<char *>(fail(err, "This model has no chat template Styli can use."));

    llama_context_params cp = llama_context_default_params();
    cp.n_ctx = kMaxContext;
    cp.n_batch = 512;
    cp.no_perf = true;
    std::unique_ptr<llama_context, ContextFree> ctx(llama_init_from_model(model.get(), cp));
    if (!ctx) return static_cast<char *>(fail(err, "Not enough memory to run this model on this device."));
    std::unique_ptr<llama_batch_ext, BatchFree> batch(llama_batch_ext_init(ctx.get()));

    llama_pos pos = 0;
    if (vision) {
        mtmd_helper_bitmap_wrapper bw = mtmd_helper_bitmap_init_from_buf(mctx.get(), image, image_len, false, mtmd_helper_init_opt_default());
        std::unique_ptr<mtmd_bitmap, BitmapFree> bitmap(bw.bitmap);
        if (!bitmap) return static_cast<char *>(fail(err, "Could not read the picture."));
        std::unique_ptr<mtmd_input_chunks, ChunksFree> chunks(mtmd_input_chunks_init());
        mtmd_input_text text{prompt.c_str(), prompt.size(), true, true};
        const mtmd_bitmap *bitmaps[] = {bitmap.get()};
        if (mtmd_tokenize(mctx.get(), chunks.get(), &text, bitmaps, 1) != 0)
            return static_cast<char *>(fail(err, "Could not prepare the picture for the model."));
        if ((int)mtmd_helper_get_n_tokens(chunks.get()) + kMaxAnswer > kMaxContext)
            return static_cast<char *>(fail(err, "The page is too large for this model on this device."));
        if (mtmd_helper_eval_chunks(mctx.get(), ctx.get(), chunks.get(), 0, 0, (int32_t)cp.n_batch, true, &pos) != 0)
            return static_cast<char *>(fail(err, "The model could not read the picture."));
    } else {
        std::vector<llama_token> tokens = tokenize(vocab, prompt, true);
        if (tokens.empty()) return static_cast<char *>(fail(err, "Could not read the request."));
        if ((int)tokens.size() + kMaxAnswer > kMaxContext)
            return static_cast<char *>(fail(err, "The note is too long for this model on this device."));
        for (size_t at = 0; at < tokens.size(); at += cp.n_batch) { // the prompt in pieces of n_batch
            int n = (int)std::min<size_t>(cp.n_batch, tokens.size() - at);
            fill(batch.get(), tokens.data() + at, n, pos);
            if (llama_process(ctx.get(), LLAMA_PROCESS_TYPE_DECODE, batch.get()) != 0)
                return static_cast<char *>(fail(err, "The model stopped while reading the request."));
            pos += n;
        }
    }

    // Low temperature: these jobs want the faithful reading, not a creative one.
    std::unique_ptr<llama_sampler, SamplerFree> smpl(llama_sampler_chain_init(llama_sampler_chain_default_params()));
    llama_sampler_chain_add(smpl.get(), llama_sampler_init_top_p(0.9f, 1));
    llama_sampler_chain_add(smpl.get(), llama_sampler_init_temp(0.2f));
    llama_sampler_chain_add(smpl.get(), llama_sampler_init_dist(LLAMA_DEFAULT_SEED));

    std::string answer;
    bool ended = false;
    for (int i = 0; i < kMaxAnswer; i++) {
        llama_token t = llama_sampler_sample(smpl.get(), ctx.get(), -1);
        if (llama_vocab_is_eog(vocab, t)) { ended = true; break; }
        char piece[256];
        int n = llama_token_to_piece(vocab, t, piece, sizeof piece, 0, false);
        if (n > 0) answer.append(piece, n);
        fill(batch.get(), &t, 1, pos++);
        if (llama_process(ctx.get(), LLAMA_PROCESS_TYPE_DECODE, batch.get()) != 0)
            return static_cast<char *>(fail(err, "The model stopped partway through its answer."));
    }
    if (!ended) answer += '\x03'; // cut off: the core (localai.CutOff) takes this off again and flags the reading
    return dup(answer);
}

extern "C" float *styli_llama_embed(const char *model_path, const char *text, int *n_out, char **err) {
    init_backend();
    auto model = load(model_path);
    if (!model) return static_cast<float *>(fail(err, "Could not load the linking model. The file may be damaged; delete it and download it again."));
    std::vector<llama_token> tokens = tokenize(llama_model_get_vocab(model.get()), text ? text : "", true);
    if (tokens.empty()) return static_cast<float *>(fail(err, "Nothing to link: the note is empty."));
    int limit = llama_model_n_ctx_train(model.get());
    if (limit > 0 && (int)tokens.size() > limit) tokens.resize(limit); // the start of a long note stands for it

    llama_context_params cp = llama_context_default_params();
    cp.embeddings = true;
    cp.n_ctx = cp.n_batch = cp.n_ubatch = (uint32_t)tokens.size(); // an encoder reads the whole text in one piece
    cp.no_perf = true;
    std::unique_ptr<llama_context, ContextFree> ctx(llama_init_from_model(model.get(), cp));
    if (!ctx) return static_cast<float *>(fail(err, "Not enough memory to run the linking model on this device."));
    std::unique_ptr<llama_batch_ext, BatchFree> batch(llama_batch_ext_init(ctx.get()));
    llama_batch_ext_clear(batch.get());
    for (size_t i = 0; i < tokens.size(); i++) {
        int idx = llama_batch_ext_add_token(batch.get(), 0, tokens[i]);
        llama_pos p = (llama_pos)i;
        llama_batch_ext_set_pos(batch.get(), idx, &p);
        llama_batch_ext_set_output_embd(batch.get(), idx, true);
    }
    if (llama_process(ctx.get(), LLAMA_PROCESS_TYPE_DECODE, batch.get()) < 0)
        return static_cast<float *>(fail(err, "The linking model stopped partway."));

    int dim = llama_model_n_embd_out(model.get());
    if (dim <= 0) dim = llama_model_n_embd(model.get());
    float *out = static_cast<float *>(std::calloc(dim, sizeof(float)));
    if (!out) return static_cast<float *>(fail(err, "Out of memory."));
    if (llama_pooling_type(ctx.get()) != LLAMA_POOLING_TYPE_NONE) {
        const float *e = llama_get_embeddings_seq(ctx.get(), 0);
        if (!e) { std::free(out); return static_cast<float *>(fail(err, "The linking model gave no result.")); }
        std::memcpy(out, e, dim * sizeof(float));
    } else { // no pooling in the model: the mean over the tokens
        for (size_t i = 0; i < tokens.size(); i++) {
            const float *e = llama_get_embeddings_ith(ctx.get(), (int32_t)i);
            if (!e) { std::free(out); return static_cast<float *>(fail(err, "The linking model gave no result.")); }
            for (int d = 0; d < dim; d++) out[d] += e[d] / tokens.size();
        }
    }
    *n_out = dim;
    return out;
}

extern "C" void styli_llama_free(void *p) { std::free(p); }
