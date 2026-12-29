// Shared by the four gaze guests: the eyes they stage, the random source, and the host calls.
#ifndef GAZE_KIT_H
#define GAZE_KIT_H
#include <math.h>
#include <stdbool.h>
#include <string.h>
#include "hyprimate_window_v1.h"

typedef HyprimateWindowObservationV1 Seen;
enum { MAX_EYES = 160, EYE_FLOATS = 12 };

static uint32_t rng_state;
static inline void rng_seed(uint64_t seed) { rng_state = (uint32_t)(seed ^ (seed >> 32)) * 0x9E3779B1u; }
static inline float rnd(void) { // mulberry32
    rng_state += 0x6D2B79F5u;
    uint32_t t = rng_state;
    t = (t ^ (t >> 15)) * (t | 1u);
    t ^= t + (t ^ (t >> 7)) * (t | 61u);
    return (float)((t ^ (t >> 14)) >> 8) / 16777216.f;
}
static inline float sat(float x) { return x < 0 ? 0 : x > 1 ? 1 : x; }
static inline float ss(float x) { x = sat(x); return x * x * (3 - 2 * x); }
static inline float ease(float dt, float tau) { return 1 - expf(-dt / tau); } // share of the way covered in dt
static inline float between(float lo, float hi) { return lo + (hi - lo) * rnd(); }
// One family of sizes: a few large eyes among many small ones.
static inline float eye_size(void) { return rnd() < .22f ? between(36, 54) : between(16, 32); }

static float stage[MAX_EYES * EYE_FLOATS];
static uint32_t staged;
// The gaze is on the screen, up to 1 long, y down. pupil: 1 is relaxed, less is pinched.
static inline void stage_eye(float x, float y, float size, float rot, float open, float gx, float gy, float seed,
                      float pupil) {
    if (staged >= MAX_EYES || open <= .001f) return;
    const float c = cosf(rot), s = sinf(rot);
    const bool small = size < 27;
    const float v[EYE_FLOATS] = {x, y, size, rot, open, (c * gx + s * gy) * (small ? .36f : .5f),
        (s * gx - c * gy) * (small ? .12f : .19f) * fminf(1, open), seed, pupil, 0, 0, 0};
    memcpy(stage + EYE_FLOATS * staged++, v, sizeof v);
}

// Where an eye looks, from dx, dy to its target. Near targets turn it less than far ones.
static inline void stare(float *gx, float *gy, float dx, float dy, float near, float share) {
    const float reach = hypotf(dx, dy) + near;
    *gx += (dx / reach - *gx) * share;
    *gy += (dy / reach - *gy) * share;
}
// The eye turns to away while that is given, and otherwise to its target. It is relaxed until it has seen.
static inline void turn(float *gx, float *gy, float *pupil, const float *away, float dx, float dy, float dt,
                        float tau, bool seen, float pupil_tau) {
    const float share = ease(dt, tau);
    if (away) { *gx += (away[0] - *gx) * share; *gy += (away[1] - *gy) * share; }
    else stare(gx, gy, dx, dy, 90, share);
    *pupil += ((seen ? .78f : 1.25f) - *pupil) * ease(dt, pupil_tau);
}
// Near 1 half a blink after `at`, 0 away from it.
static inline float blink(float age, float at, float half) { return .96f * fmaxf(0, 1 - fabsf((age - at) / half - 1)); }

static inline int32_t put(uint32_t slot, uint32_t type, const float *v, int n) {
    HyprimateParameterV1 p = {0};
    p.type = type;
    memcpy(p.words, v, sizeof(float) * (size_t)n);
    return hyprimate_set_parameter(slot, &p);
}
static inline int32_t put_float(uint32_t slot, float v) { return put(slot, HYPRIMATE_FLOAT, &v, 1); }
static inline int32_t put_vec4(uint32_t slot, const float v[4]) { return put(slot, HYPRIMATE_VEC4, v, 4); }
static inline int32_t put_int(uint32_t slot, uint32_t v) {
    HyprimateParameterV1 p = {0};
    p.type = HYPRIMATE_INT;
    p.words[0] = v;
    return hyprimate_set_parameter(slot, &p);
}

// Every manifest lists these four parameters first and "eyes" as the first output.
enum { SLOT_PLACE, SLOT_BODY, SLOT_BOIL, SLOT_EYES, SLOT_OWN };
static inline int32_t put_common(const Seen *o, float time) {
    const float place[4] = {(float)(o->capture[0] - o->screen[0]), (float)(o->capture[1] - o->screen[1]),
                            (float)o->capture[2], (float)o->capture[3]};
    const float body[4] = {(float)(o->body[0] - o->capture[0]), (float)(o->body[1] - o->capture[1]),
                           (float)o->body[2], (float)o->body[3]};
    return put_vec4(SLOT_PLACE, place) || put_vec4(SLOT_BODY, body) || put_float(SLOT_BOIL, floorf(time * 12)) ||
        put_int(SLOT_EYES, staged) ||
        hyprimate_window_stage_output(0, staged ? stage : 0, staged * EYE_FLOATS * (uint32_t)sizeof(float));
}

static inline int32_t report(uint32_t status) {
    HyprimateWindowStepResultV1 r = {0};
    r.status = status;
    return hyprimate_window_step_result(&r);
}

// box: left, top, right, bottom in screen logical pixels. It is cut to the output, because damage
// outside it is wasted, and never comes out empty, because the ABI has no empty pose.
static inline int32_t pose(const Seen *o, const double box[4], float progress) {
    const double *s = o->screen, *c = o->capture;
    double l = fmax(box[0], s[0]), t = fmax(box[1], s[1]);
    double r = fmin(box[2], s[0] + s[2]), b = fmin(box[3], s[1] + s[3]);
    if (o->event != HYPRIMATE_CLOSE) {
        // A living window may reach onto a second output, and this one pose is drawn there too:
        // whatever part of the window it leaves out would turn transparent.
        l = fmin(l, c[0]); t = fmin(t, c[1]);
        r = fmax(r, c[0] + c[2]); b = fmax(b, c[1] + c[3]);
    }
    if (r - l < 1 || b - t < 1) { l = s[0]; t = s[1]; r = l + 1; b = t + 1; }
    HyprimateWindowPoseResultV1 q = {0};
    q.bounds[0] = l - o->capture[0];
    q.bounds[1] = t - o->capture[1];
    q.bounds[2] = r - l;
    q.bounds[3] = b - t;
    q.progress = progress;
    return hyprimate_window_pose_result(&q);
}
// Grow box so that it holds every staged eye, its pool included.
static inline void hold_eyes(const Seen *o, double box[4]) {
    for (uint32_t i = 0; i < staged; ++i) {
        const float *e = stage + i * EYE_FLOATS;
        const double x = o->capture[0] + e[0], y = o->capture[1] + e[1], r = e[2] * 1.55 + 5;
        box[0] = fmin(box[0], x - r); box[1] = fmin(box[1], y - r);
        box[2] = fmax(box[2], x + r); box[3] = fmax(box[3], y + r);
    }
}
#endif
