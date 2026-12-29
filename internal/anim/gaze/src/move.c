// MOVE: the dark the window leaves behind is full of eyes that lag, follow and shut. A drag has no
// known length, so the eyes live in seconds and leave once the hand is off and the window is still.
#include "kit.h"

enum { LIVE = 54 };
typedef struct {
    int edge;
    bool shut;
    float t, d, size, rot, seed, tau, gtau, idle[2], sac[2], x, y, gx, gy, pupil, out, box[4];
    float wake, notice, blink, blink_every, dart, dart_every, late;
} Eye;
static Eye eyes[LIVE];
static int live;
static bool begun;
static float box[4], near_box[4], far_box[4], hand[2], now, quiet, fade; // boxes: x, y, width, height

static void place_eye(Eye *n) {
    const float *r = n->box;
    n->x = n->edge == 1 ? r[0] + r[2] + n->d : n->edge == 3 ? r[0] - n->d : r[0] + n->t * r[2];
    n->y = n->edge == 0 ? r[1] - n->d : n->edge == 2 ? r[1] + r[3] + n->d : r[1] + n->t * r[3];
}
static void follow(float b[4], const float to[4], float dt, float tau) {
    const float k = ease(dt, tau);
    for (int i = 0; i < 4; ++i) b[i] += (to[i] - b[i]) * k;
}
static float outside(float x, float y) {
    const float qx = fabsf(x - box[0] - box[2] / 2) - box[2] / 2, qy = fabsf(y - box[1] - box[3] / 2) - box[3] / 2;
    return hypotf(fmaxf(qx, 0), fmaxf(qy, 0)) + fminf(fmaxf(qx, qy), 0);
}
static void populate(void) {
    for (int tries = 0; tries < 1500 && live < LIVE; ++tries) {
        Eye n = {.size = eye_size()};
        const float w = box[2], h = box[3], at = rnd() * 2 * (w + h);
        n.edge = at < w ? 0 : at < w + h ? 1 : at < 2 * w + h ? 2 : 3;
        n.t = between(-.04f, 1.04f);
        n.d = -(n.size * .5f + rnd() * 120);
        memcpy(n.box, box, sizeof box);
        place_eye(&n);
        bool free = true;
        for (int k = 0; k < live && free; ++k)
            free = hypotf(n.x - eyes[k].x, n.y - eyes[k].y) >= (n.size + eyes[k].size) * 1.12f;
        if (!free) continue;
        n.rot = between(-.55f, .55f); n.seed = rnd(); n.pupil = 1.25f;
        n.tau = .13f + .24f * sat(-n.d / 160) + .03f * rnd(); n.gtau = between(.028f, .078f);
        for (int a = 0; a < 2; ++a) { n.idle[a] = between(-.8f, .8f); n.sac[a] = between(-.9f, .9f); }
        n.wake = .08f * rnd(); n.notice = n.wake + between(.06f, .13f); n.late = rnd();
        n.blink = between(.2f, 1.2f); n.blink_every = between(1.3f, 2.8f);
        n.dart = between(.22f, 1); n.dart_every = between(1.1f, 2.4f);
        eyes[live++] = n;
    }
}

static void step(const Seen *o, float dt) {
    float to[4];
    for (int i = 0; i < 4; ++i) to[i] = (float)o->body[i];
    const float vx = (to[0] - box[0]) / dt, vy = (to[1] - box[1]) / dt;
    hand[0] += to[0] - box[0];
    hand[1] += to[1] - box[1];
    memcpy(box, to, sizeof box);
    now += dt;
    quiet = hypotf(vx, vy) < 25 ? quiet + dt : 0;
    const bool over = !(o->flags & HYPRIMATE_WINDOW_MOVE_HELD) && quiet > .1f;
    fade = sat(fade + (over ? dt : -dt * 2) / .32f);
    follow(near_box, box, dt, .15f);
    follow(far_box, box, dt, .34f);
    for (int k = 0; k < live; ++k) { follow(eyes[k].box, box, dt, eyes[k].tau); place_eye(eyes + k); eyes[k].shut = false; }
    // Eyes that drift into each other: the smaller one has to shut. Those under the window do not count.
    for (int i = 0; i < live; ++i) for (int j = 0; j < i; ++j) {
        Eye *a = eyes + i, *b = eyes + j;
        if (hypotf(a->x - b->x, (a->y - b->y) * 1.25f) >= (a->size + b->size) * .86f) continue;
        if (outside(a->x, a->y) <= -a->size * .3f || outside(b->x, b->y) <= -b->size * .3f) continue;
        (a->size < b->size ? a : b)->shut = true;
    }
    for (int k = 0; k < live; ++k) {
        Eye *n = eyes + k;
        // Only the eyes the window has left behind are open.
        const float out = n->shut ? 0 : ss((outside(n->x, n->y) + n->size * .2f) / (n->size * .8f));
        n->out += (out - n->out) * ease(dt, .05f);
        if (now > n->blink + .1f) n->blink += n->blink_every;
        if (now > n->dart + .064f) n->dart += n->dart_every;
        const bool seen = now > n->notice, darting = now > n->dart;
        const float *away = !seen ? n->idle : darting ? n->sac : 0;
        turn(&n->gx, &n->gy, &n->pupil, away, hand[0] - n->x, hand[1] - n->y, dt, n->gtau, seen, .09f);
    }
}

HYPRIMATE_ENTRY("begin") int32_t begin(void) { return 0; }

HYPRIMATE_ENTRY("observe") int32_t observe(void) {
    Seen o;
    if (hyprimate_window_observation(&o)) return -1;
    if (!(o.flags & HYPRIMATE_WINDOW_MOVEMENT_ENABLED)) return report(HYPRIMATE_WINDOW_COMPLETE);
    if (!begun) {
        begun = true;
        rng_seed(o.event_seed);
        // The motion that started the event is already in the body; start from the place before it.
        const double *from = o.motion_flags & HYPRIMATE_WINDOW_MOTION_SAMPLE ? o.motion_from_body : o.body;
        for (int i = 0; i < 4; ++i) near_box[i] = far_box[i] = box[i] = (float)from[i];
        const bool has_hand = o.flags & HYPRIMATE_WINDOW_POINTER_VALID;
        for (int a = 0; a < 2; ++a) hand[a] = has_hand ? (float)o.pointer[a] - (float)(o.body[a] - from[a]) : box[a] + box[a + 2] / 2;
        populate();
    }
    // A stalled compositor must not turn one long frame into one violent jerk.
    if (o.delta_s > 0) step(&o, (float)fmin(o.delta_s, .05));
    return report(fade >= 1 ? HYPRIMATE_WINDOW_COMPLETE : HYPRIMATE_WINDOW_DRAW);
}

HYPRIMATE_ENTRY("project") int32_t project(void) {
    Seen o;
    if (hyprimate_window_observation(&o)) return -1;
    const float cx = (float)o.capture[0], cy = (float)o.capture[1];
    staged = 0;
    for (int k = 0; k < live; ++k) {
        const Eye *n = eyes + k;
        const float open = n->out * (1 + .2f * sinf(3.14159265f * n->out)) * ss((now - n->wake) / .1f) *
            (1 - ss((fade - n->late * .6f) / .4f)) * (1 - blink(now, n->blink, .048f));
        stage_eye(n->x - cx, n->y - cy, n->size, n->rot, open, n->gx, n->gy, n->seed, n->pupil);
    }
    const float near_at[4] = {near_box[0] - cx, near_box[1] - cy, near_box[2], near_box[3]};
    const float far_at[4] = {far_box[0] - cx, far_box[1] - cy, far_box[2], far_box[3]};
    const float strength = ss(now / .13f) * (1 - ss(fade)) * sat(hypotf(far_box[0] - box[0], far_box[1] - box[1]) / 45);
    double hold[4] = {o.capture[0], o.capture[1], o.capture[0] + o.capture[2], o.capture[1] + o.capture[3]};
    if (strength > 0) for (int i = 0; i < 2; ++i) { // 95: the reach of the ink, its rag and one grain cell
        hold[i] = fmin(hold[i], fmin(near_box[i], far_box[i]) - 95);
        hold[i + 2] = fmax(hold[i + 2], fmax(near_box[i] + near_box[i + 2], far_box[i] + far_box[i + 2]) + 95);
    }
    hold_eyes(&o, hold);
    return put_common(&o, now) || put_vec4(SLOT_OWN, near_at) || put_vec4(SLOT_OWN + 1, far_at) ||
        put_float(SLOT_OWN + 2, strength) || pose(&o, hold, fade);
}
