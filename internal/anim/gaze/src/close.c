// CLOSE: the window crumbles into paper grain, the grain gathers into eyes in the same ink as
// everywhere else; they stare, then go out one by one, the large ones last. All times are shares of
// the configured duration.
#include "kit.h"

enum { MOST = 90 };
typedef struct {
    float x, y, size, rot, seed, up, down, notice, crumble, blink, idle[2], gx, gy, tau, pupil; // x, y from the body's corner
} Eye;
static Eye eyes[MOST];
static float clumps[MOST * 4];
static int count;
static bool begun;
static float now, length_s, space, w, h;

static float st(float a, float b, float x) { return ss((x - a) / (b - a)); }
static float back(float t) { t = sat(t) - 1; return 1 + t * t * (2.9f * t + 1.9f); }

static void populate(const Seen *o) {
    w = (float)o->body[2];
    h = (float)o->body[3];
    count = (int)fmaxf(8, fminf(MOST, roundf(w * h / 7200)));
    space = sqrtf(w * h / (float)count);
    float sizes[MOST];
    for (int i = 0; i < count; ++i) { // largest first, so they get the room
        const float s = fminf(eye_size(), h * .2f);
        int k = i;
        for (; k > 0 && sizes[k - 1] < s; --k) sizes[k] = sizes[k - 1];
        sizes[k] = s;
    }
    for (int i = 0; i < count; ++i) {
        const float a = sizes[i], u = rnd();
        const bool big = i < 3;
        Eye n = {.size = a};
        float most = -1e9f;
        for (int k = 0; k < 28; ++k) {
            const float x = a * .7f + rnd() * (w - a * 1.4f), y = a * .45f + rnd() * (h - a * .9f);
            float room = 1e9f;
            for (int j = 0; j < i; ++j) room = fminf(room, hypotf(x - eyes[j].x, y - eyes[j].y) - (a + eyes[j].size) * 1.12f);
            if (room > most) { most = room; n.x = x; n.y = y; }
        }
        n.rot = between(-.55f, .55f); n.seed = rnd(); n.pupil = 1.25f; n.tau = between(.028f, .078f);
        n.up = big ? .02f + .03f * (float)i : .04f + .22f * u;
        n.down = big ? .70f + .075f * (float)(2 - i) : between(.52f, .72f);
        n.notice = between(.40f, .45f); n.crumble = .12f * u;
        n.blink = rnd() < .5f ? between(.26f, .36f) : -9;
        n.idle[0] = between(-.8f, .8f); n.idle[1] = between(-.8f, .8f);
        eyes[i] = n;
    }
}

HYPRIMATE_ENTRY("begin") int32_t begin(void) { return 0; }

HYPRIMATE_ENTRY("observe") int32_t observe(void) {
    Seen o;
    if (hyprimate_window_observation(&o)) return -1;
    if (!begun) {
        begun = true;
        rng_seed(o.event_seed);
        length_s = (float)fmax(o.requested_duration_s, .05);
        populate(&o);
    }
    const float dt = (float)fmin(fmax(o.delta_s, 0), .05);
    now += dt;
    const float p = now / length_s;
    if (p >= 1) return report(HYPRIMATE_WINDOW_COMPLETE);
    double at[2];
    if (!hyprimate_window_local_cursor(&o, at)) { at[0] = w / 2; at[1] = h / 2; }
    for (int i = 0; dt > 0 && i < count; ++i) {
        Eye *n = eyes + i;
        const bool seen = p > n->notice;
        turn(&n->gx, &n->gy, &n->pupil, seen ? 0 : n->idle, (float)at[0] - n->x, (float)at[1] - n->y, dt, n->tau, seen, .06f);
    }
    return report(HYPRIMATE_WINDOW_DRAW);
}

HYPRIMATE_ENTRY("project") int32_t project(void) {
    Seen o;
    if (hyprimate_window_observation(&o)) return -1;
    const float p = now / length_s, bx = (float)(o.body[0] - o.capture[0]), by = (float)(o.body[1] - o.capture[1]);
    const float band = space * .95f;
    staged = 0;
    for (int i = 0; i < count; ++i) {
        const Eye *n = eyes + i;
        const float open = p <= n->up ? 0 : back((p - n->up) / .12f) * (1 - st(n->down, n->down + .1f, p)) *
            (1 - blink(p, n->blink, .03f)) * (1 + .12f * st(n->notice, n->notice + .03f, p));
        stage_eye(bx + n->x, by + n->y, n->size, n->rot, open, n->gx, n->gy, n->seed, n->pupil);
        const float hold = 1 - ss((p - n->crumble) / .4f);
        const float c[4] = {bx + n->x, by + n->y, hold > 0 ? hold * (space * 2.1f + band) + n->size * .3f : 0, band};
        memcpy(clumps + 4 * i, c, sizeof c);
    }
    double box[4] = {o.capture[0], o.capture[1], o.capture[0] + o.capture[2], o.capture[1] + o.capture[3]};
    for (int i = 0; i < 2; ++i) { // 76: how far the veil, its rag and one grain cell reach past the body
        box[i] = fmin(box[i], o.body[i] - 76);
        box[i + 2] = fmax(box[i + 2], o.body[i] + o.body[i + 2] + 76);
    }
    hold_eyes(&o, box);
    return put_common(&o, now) || put_float(SLOT_OWN, st(.02f, .28f, p) * (1 - st(.60f, .95f, p))) ||
        put_float(SLOT_OWN + 1, 1 - st(0, .06f, p)) || put_int(SLOT_OWN + 2, (uint32_t)count) ||
        hyprimate_window_stage_output(1, clumps, (uint32_t)count * 16) || pose(&o, box, p);
}
