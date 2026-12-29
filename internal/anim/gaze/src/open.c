// OPEN: the window is one great eye of the same kind as the small ones around it. Slit, stare, then
// the pupil widens into the window and the lids become its frame. Times are shares of the duration.
#include "kit.h"

enum { MOST = 22 };
typedef struct { float x, y, size, rot, seed, up, down, blink, gx, gy, idle[2], tau, pupil; } Eye; // x, y from the body's corner
static Eye eyes[MOST], great;
static int count;
static bool begun;
static float now, length_s, seed;

static float mix(float a, float b, float t) { return a + (b - a) * t; }
static float snap(float t) { t = sat(t); const float u = 1 - t; return 1 - u * u * u * (1 - 2.2f * t); }

static void populate(float w, float h) {
    for (int i = 0; i < MOST; ++i) {
        Eye n = {.size = eye_size() * .85f};
        const float off = n.size * .75f + 8 + 52 * rnd() * rnd();
        float v = ((float)i + .8f * rnd()) / MOST * 2 * (w + h);
        if (v < w) { n.x = v; n.y = -off; }
        else if ((v -= w) < h) { n.x = w + off; n.y = v; }
        else if ((v -= h) < w) { n.x = w - v; n.y = h + off; }
        else { n.x = -off; n.y = h - (v - w); }
        bool free = true;
        for (int k = 0; k < count && free; ++k) free = hypotf(n.x - eyes[k].x, n.y - eyes[k].y) >= (n.size + eyes[k].size) * 1.05f;
        if (!free) continue;
        n.rot = between(-.55f, .55f); n.seed = rnd(); n.tau = between(.028f, .078f); n.pupil = 1.25f;
        n.up = between(.05f, .32f); n.down = between(.56f, .86f); n.blink = between(.38f, .52f);
        n.idle[0] = between(-.8f, .8f); n.idle[1] = between(-.8f, .8f);
        eyes[count++] = n;
    }
    const float a = rnd() * 6.28f;
    great.gx = great.idle[0] = cosf(a);
    great.gy = great.idle[1] = sinf(a);
    seed = 17 * rnd();
}

HYPRIMATE_ENTRY("begin") int32_t begin(void) { return 0; }

HYPRIMATE_ENTRY("observe") int32_t observe(void) {
    Seen o;
    if (hyprimate_window_observation(&o)) return -1;
    if (!(o.flags & HYPRIMATE_WINDOW_OPEN_ENABLED)) return report(HYPRIMATE_WINDOW_DECLINE);
    if (!begun) {
        begun = true;
        rng_seed(o.event_seed);
        length_s = (float)fmax(o.requested_duration_s, .05);
        populate((float)o.goal_body[2], (float)o.goal_body[3]);
    }
    const float dt = (float)fmin(fmax(o.delta_s, 0), .05);
    now += dt;
    const float p = now / length_s, w = (float)o.body[2], h = (float)o.body[3];
    double at[2];
    if (!hyprimate_window_local_cursor(&o, at)) { at[0] = w / 2; at[1] = h / 2; }
    if (dt > 0) {
        if (p > .13f) stare(&great.gx, &great.gy, (float)at[0] - w / 2, (float)at[1] - h / 2, 160, ease(dt, .036f));
        for (int i = 0; i < count; ++i) {
            Eye *n = eyes + i;
            const bool seen = p > n->up + .09f;
            turn(&n->gx, &n->gy, &n->pupil, seen ? 0 : n->idle, (float)at[0] - n->x, (float)at[1] - n->y, dt, n->tau, seen, .09f);
        }
    }
    HyprimateWindowStepResultV1 r = {0};
    r.status = p >= 1 ? HYPRIMATE_WINDOW_COMPLETE : HYPRIMATE_WINDOW_DRAW;
    // The eye opens where the window will stand, so the compositor's own slide must not carry it.
    if (r.status == HYPRIMATE_WINDOW_DRAW && (o.flags & HYPRIMATE_WINDOW_EVENT_ENTRY)) {
        r.action = HYPRIMATE_WINDOW_DRIVE;
        memcpy(r.body, o.goal_body, sizeof r.body);
    }
    return hyprimate_window_step_result(&r);
}

HYPRIMATE_ENTRY("project") int32_t project(void) {
    Seen o;
    if (hyprimate_window_observation(&o)) return -1;
    const float p = now / length_s, bx = (float)(o.body[0] - o.capture[0]), by = (float)(o.body[1] - o.capture[1]);
    const float hx = (float)o.body[2] / 2, hy = (float)o.body[3] / 2;
    staged = 0;
    for (int i = 0; i < count; ++i) {
        const Eye *n = eyes + i;
        stage_eye(bx + n->x, by + n->y, n->size, n->rot, snap((p - n->up) / .13f) * (1 - ss((p - n->down) / .09f)) *
                  (1 - blink(p, n->blink, .045f)), n->gx, n->gy, n->seed, n->pupil);
    }
    const float m = ss((p - .30f) / .30f), open = snap((p - .03f) / .22f), wide = powf(ss((p - .25f) / .33f), 1.5f);
    const float a = hx * 1.07f * mix(.12f, 1, 1 - powf(1 - sat(p / .10f), 3)), rim = .42f * hy, pupil = .30f * rim;
    const float grown = mix(pupil, hypotf(hx, hy) * 1.25f + 12, wide);
    const float lid[4] = {open * .60f * hy, open * .46f * hy, ss(p / .16f) * (1 - ss((p - .44f) / .2f)), 2.4f * (1 - ss((p - .56f) / .2f))};
    const float iris[4] = {great.gx * a * .34f, great.gy * open * .6f * hy * .24f, grown + (rim - pupil) * (1 - .35f * wide), grown};
    const float shape[4] = {a, m, ss(p / .14f) * (1 - ss((p - .68f) / .28f)), ss((p - .24f) / .16f)};
    const float bare[4] = {ss((p - .6f) / .3f), ss((p - .5f) / .25f), seed, 0};
    double box[4] = {o.capture[0], o.capture[1], o.capture[0] + o.capture[2], o.capture[1] + o.capture[3]};
    for (int i = 0; i < 2; ++i) { // 146: how far the ink, its rag and one grain cell reach past the body
        box[i] = fmin(box[i], o.body[i] - 146);
        box[i + 2] = fmax(box[i + 2], o.body[i] + o.body[i + 2] + 146);
    }
    hold_eyes(&o, box);
    return put_common(&o, now) || put_vec4(SLOT_OWN, lid) || put_vec4(SLOT_OWN + 1, iris) || put_vec4(SLOT_OWN + 2, shape) ||
        put_vec4(SLOT_OWN + 3, bare) || pose(&o, box, sat(p));
}
