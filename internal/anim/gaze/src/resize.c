// RESIZE: darkness swells ahead of every edge that moves out, eyes open in it, and the window
// drives over them while new ones open further out. An edge that moves in leaves the same dark
// strip behind. Everything runs on edge speed and seconds: a real drag has no known length.
#include "kit.h"

enum { MAX_LIVE = 72 };
static const float FLOOD = 130; // how far the darkness runs ahead, px
static const float SIGN[4] = {-1, -1, 1, 1}; // left, top, right, bottom: turns a coordinate into "outward"

typedef struct {
    int side;
    bool peek, gone;
    float d, t, x, y, size, rot, seed, age, die, life, blink, dart, sac[2], idle[2], notice, gtau, late, gx, gy, pupil, open;
} Eye;
static Eye eyes[MAX_LIVE];
static int live;
static bool begun;
static float prev[4], lag[4], left_behind[4], flow[4], dark[4], debt[4], quiet, fade, now;
static double start[4], hand0[2];
static bool has_hand;

static void edges(const double b[4], float e[4]) {
    e[0] = (float)b[0]; e[1] = (float)b[1]; e[2] = (float)(b[0] + b[2]); e[3] = (float)(b[1] + b[3]);
}

static bool spawn(const Seen *o, const float e[4], int i, bool first) {
    const bool grow = flow[i] > 0;
    Eye n = {.side = i, .size = eye_size()};
    n.peek = grow && rnd() < .35f; // rides the edge, half hidden behind the window
    if (n.peek) n.d = n.size * between(.05f, .4f);
    else if (grow) n.d = n.size * .7f + (first ? rnd() * .6f : between(.25f, 1)) * FLOOD;
    else {
        if (left_behind[i] < n.size * .9f) return false;
        n.d = n.size * .5f + rnd() * (left_behind[i] - n.size * .5f);
    }
    n.t = between(-.02f, 1.02f);
    const float along = e[i] + SIGN[i] * n.d;
    n.x = i % 2 ? e[0] + n.t * (e[2] - e[0]) : along;
    n.y = i % 2 ? along : e[1] + n.t * (e[3] - e[1]);
    if (n.x < o->screen[0] - n.size || n.y < o->screen[1] - n.size ||
        n.x > o->screen[0] + o->screen[2] + n.size || n.y > o->screen[1] + o->screen[3] + n.size) return false;
    for (int k = 0; k < live; ++k)
        if (hypotf(n.x - eyes[k].x, n.y - eyes[k].y) < (n.size + eyes[k].size) * 1.05f) return false;
    n.rot = between(-.55f, .55f); n.seed = rnd(); n.age = -.05f * rnd(); n.life = between(.5f, 1.2f);
    n.blink = between(.22f, .72f); n.dart = between(.2f, .7f);
    n.sac[0] = between(-.9f, .9f); n.sac[1] = between(-.9f, .9f);
    n.idle[0] = between(-.8f, .8f); n.idle[1] = between(-.8f, .8f);
    n.notice = between(.07f, .17f); n.gtau = between(.028f, .078f); n.late = .16f * rnd(); n.pupil = 1.25f;
    eyes[live++] = n;
    return true;
}

// The host gives the pointer once, at the start. The hand is on the edges it drags, so it moves as they do.
static void hand(const float e[4], float out[2]) {
    for (int a = 0; a < 2; ++a) {
        const float lo = e[a] - (float)start[a], hi = e[a + 2] - (float)start[a + 2];
        out[a] = has_hand ? (float)hand0[a] + (fabsf(hi) > fabsf(lo) ? hi : lo)
            : fabsf(hi - lo) < 1 ? (e[a] + e[a + 2]) * .5f : fabsf(hi) > fabsf(lo) ? e[a + 2] : e[a];
    }
}

static void step(const Seen *o, const float e[4], float dt) {
    float top = 0, at[2];
    now += dt;
    hand(e, at);
    for (int i = 0; i < 4; ++i) {
        const float v = SIGN[i] * (e[i] - prev[i]) / dt; // px/s, positive is outward
        flow[i] += (v - flow[i]) * ease(dt, fabsf(v) > fabsf(flow[i]) ? .03f : .11f);
        const float want = ss(flow[i] / 240);
        dark[i] += (want - dark[i]) * ease(dt, want > dark[i] ? .035f : .2f); // the ink outlives the motion a little
        lag[i] += (e[i] - lag[i]) * ease(dt, .36f);
        left_behind[i] = fmaxf(0, SIGN[i] * (lag[i] - e[i]));
        top = fmaxf(top, fabsf(v));
        // A fuller edge for a faster drag; the first eyes come at once.
        const float act = sat(fabsf(flow[i]) / 220), len = i % 2 ? e[2] - e[0] : e[3] - e[1];
        if (act > .08f) debt[i] = fminf(4, debt[i] + dt * act * len / 8);
        while (debt[i] >= 1 && live < MAX_LIVE) {
            debt[i]--;
            for (int k = 0; k < 8 && !spawn(o, e, i, now < .2f); ++k) {}
        }
        prev[i] = e[i];
    }
    quiet = top < 25 ? quiet + dt : 0;
    const bool over = !(o->flags & HYPRIMATE_WINDOW_RESIZE_HELD) && quiet > .12f;
    fade = sat(fade + (over ? dt : -dt * 2) / .18f);

    // Eyes that drift into each other: the smaller one has to shut.
    for (int i = 0; i < live; ++i) for (int j = 0; j < i; ++j) {
        Eye *a = eyes + i, *b = eyes + j;
        if (a->die || b->die || hypotf(a->x - b->x, (a->y - b->y) * 1.25f) >= (a->size + b->size) * .86f) continue;
        (a->size < b->size ? a : b)->die = 1e-6f;
    }
    int kept = 0;
    for (int k = 0; k < live; ++k) {
        Eye *n = eyes + k;
        const int i = n->side;
        n->age += dt;
        if (n->peek) {
            const float c = e[i] + SIGN[i] * n->d;
            n->x = i % 2 ? e[0] + n->t * (e[2] - e[0]) : c;
            n->y = i % 2 ? c : e[1] + n->t * (e[3] - e[1]);
        }
        const float depth = SIGN[i] * ((i % 2 ? n->y : n->x) - e[i]); // below 0 the window is over it
        if (!n->die && ((n->age > n->life && fabsf(flow[i]) < 60) || quiet > .02f + n->late * .8f || over)) n->die = 1e-6f;
        if (n->die) n->die += dt;
        const float a = sat(n->age / .1f);
        n->open = ss(a) * (a < 1 ? 1 + .22f * sinf(a * 3.14159265f) : 1) * (1 - ss(n->die / .11f)) *
            (1 - blink(n->age, n->blink, .045f));
        const bool seen = n->age > n->notice;
        const bool darting = n->age > n->dart && n->age < n->dart + .06f;
        turn(&n->gx, &n->gy, &n->pupil, !seen ? n->idle : darting ? n->sac : 0, at[0] - n->x, at[1] - n->y, dt, n->gtau, seen, .09f);
        if (depth < -n->size * 1.2f || n->die > .12f) continue;
        eyes[kept++] = *n;
    }
    live = kept;
}

HYPRIMATE_ENTRY("begin") int32_t begin(void) { return 0; }

HYPRIMATE_ENTRY("observe") int32_t observe(void) {
    Seen o;
    if (hyprimate_window_observation(&o)) return -1;
    if (!(o.flags & HYPRIMATE_WINDOW_MOVEMENT_ENABLED)) return report(HYPRIMATE_WINDOW_COMPLETE);
    float e[4];
    edges(o.body, e);
    if (!begun) {
        begun = true;
        rng_seed(o.event_seed);
        // The motion that started the event is already in the body; take the edges from before it.
        const bool sample = o.motion_flags & HYPRIMATE_WINDOW_MOTION_SAMPLE;
        edges(sample ? o.motion_from_body : o.body, prev);
        for (int i = 0; i < 4; ++i) { lag[i] = prev[i]; start[i] = prev[i]; debt[i] = 4; }
        has_hand = o.flags & HYPRIMATE_WINDOW_POINTER_VALID;
        hand0[0] = o.pointer[0];
        hand0[1] = o.pointer[1];
    }
    // A stalled compositor must not turn one long frame into one violent jerk.
    if (o.delta_s > 0) step(&o, e, (float)fmin(o.delta_s, .05));
    return report(fade >= 1 && !live ? HYPRIMATE_WINDOW_COMPLETE : HYPRIMATE_WINDOW_DRAW);
}

HYPRIMATE_ENTRY("project") int32_t project(void) {
    Seen o;
    if (hyprimate_window_observation(&o)) return -1;
    staged = 0;
    for (int k = 0; k < live; ++k) {
        const Eye *n = eyes + k;
        stage_eye(n->x - (float)o.capture[0], n->y - (float)o.capture[1], n->size, n->rot, n->open, n->gx, n->gy,
                  n->seed, n->pupil);
    }
    float reach[4];
    double box[4] = {o.capture[0], o.capture[1], o.capture[0] + o.capture[2], o.capture[1] + o.capture[3]};
    for (int i = 0; i < 4; ++i) {
        const float strip = left_behind[i];
        reach[i] = FLOOD * 1.35f * dark[i] + (strip > 2 ? strip * 1.25f + 34 * sat(strip / 30) : 0);
        if (reach[i] > 3) box[i] += SIGN[i] * (reach[i] + 26); // 26: the rag and one grain cell
    }
    hold_eyes(&o, box);
    return put_common(&o, now) || put_vec4(SLOT_OWN, reach) || put_float(SLOT_OWN + 1, 1 - ss(fade)) || pose(&o, box, fade);
}
