// An eye of the launcher: the eye of `gaze`, the window animation, as a still
// print. Same cells, ink and paper (internal/anim/gaze/kit.glsl), but nothing
// boils: an animation lasts a second, a launcher is read for many.
//
// Every length is in cells, and cells are counted from the eye's own centre,
// so the texture belongs to the eye. The colours are gaze's in every theme.
//
// place is the item in its window; look where the eye looks, -1..1; m0..m2 the
// eleven rows of the mark; w the width between the corners; op how far the lids
// part, open how far they have; dil the chosen eye; app 0 for a small one.
#version 440

layout(location = 0) in vec2 qt_TexCoord0;
layout(location = 0) out vec4 fragColor;

layout(std140, binding = 0) uniform buf {
    mat4 qt_Matrix;
    float qt_Opacity;
    vec4 place;
    vec2 look;
    vec4 m0;
    vec4 m1;
    vec4 m2;
    float pixels;
    float cell_px;
    float w;
    float op;
    float open;
    float dil;
    float app;
    float seed;
    float tilt;
};

const vec3 INK = vec3(.016, .016, .022);
const vec3 PAPER = vec3(.95, .94, .905);
// Rank by tone, not by glare: the chosen eye has the full paper, the others a
// quieter one, the small ones a dark one.
const vec3 PAPER_REST = vec3(.70, .69, .68);
const vec3 PAPER_SMALL = vec3(.43, .425, .43);

float h21(vec2 p) { p = fract(p * vec2(123.34, 456.21)); p += dot(p, p + 45.32); return fract(p.x * p.y); }

// Ordered screen, 0..1. Nested thresholds: a tone that deepens only adds dots, it never reshuffles them.
float screen4(vec2 c) {
    vec2 a = mod(c, 2.), b = mod(floor(c * .5), 2.);
    return (4. * mod(2. * a.x + 3. * a.y, 4.) + mod(2. * b.x + 3. * b.y, 4.) + .5) / 16.;
}
float mark(vec2 c) { // one cell of the 11x11 icon
    if (c.x < 0. || c.y < 0. || c.x > 10. || c.y > 10.) return 0.;
    vec4 four = c.y < 4. ? m0 : c.y < 8. ? m1 : m2;
    // No index by a variable: the GLSL ES 1.00 build of this file has none.
    float row = dot(four, vec4(lessThan(abs(vec4(0., 1., 2., 3.) - mod(c.y, 4.)), vec4(.5))));
    return mod(floor(row / exp2(10. - c.x) + .0001), 2.);
}
float mark2(vec2 c) { // the same drawing on twice the cells, corners cut as by hand (Scale2x)
    vec2 p = floor(c * .5), s = mod(c, 2.) * 2. - 1.;
    float m = mark(p), h = mark(p + vec2(s.x, 0.)), v = mark(p + vec2(0., s.y)), nh = mark(p - vec2(s.x, 0.)), nv = mark(p - vec2(0., s.y));
    return h == v && h != nv && v != nh ? h : m;
}
// A few drawn strokes. up: -1 raised from the upper lid, 1 hanging from a shut one.
float lashes(vec2 q, float a, float lid, float len, float up) {
    if (len < 1.5) return 0.;
    for (int n = 0; n < 7; n++) {
        float i = float(n), t = ((i + .5) / 7. * 2. - 1.) * .8 + (h21(vec2(i, seed)) - .5) * .07;
        vec2 dir = normalize(vec2(1.05 * t, up)), p = q - vec2(t * a, lid * (1. - t * t));
        float l = len * (1. - .3 * t * t) * (.88 + .24 * h21(vec2(seed, i))), s = dot(p, dir);
        float off = dot(p, vec2(-dir.y, dir.x)) + up * t * .035 * s * s;
        if (s > -1. && s < l && abs(off) < mix(.95, .5, s / l)) return 1.;
    }
    return 0.;
}
void main() {
    float cd = cell_px, W = w * pixels / cd, a = W * .5;
    vec2 mid0 = floor((place.xy + place.zw * .5) * pixels + .5);
    vec2 cell = floor((floor((qt_TexCoord0 * place.zw + place.xy) * pixels + .01) - mid0) / cd), v0 = cell + .5;
    float co = cos(tilt), si = sin(tilt);
    vec2 q = vec2(co * v0.x + si * v0.y, -si * v0.x + co * v0.y);                 // y down, along the lids
    float t = clamp(q.x / a, -1., 1.), pr = 1. - t * t, big = app;
    float skew = (fract(seed * 7.31) - .5) * (1. - big);                            // small eyes are never quite even
    float U = mix(.13 * W, -(.62 + .1 * skew) * op * W, open), D = mix(.13 * W, .42 * op * W, open);
    float yu = U * pr * (1. - .3 * t * skew), yl = D * pr;
    bool up = q.y < (yu + yl) * .5;
    float slope = 2. * abs(t) * (up ? abs(U) : abs(D)) / a, d = (up ? yu - q.y : q.y - yl) / sqrt(1. + slope * slope);
    if (abs(q.x) > a) d = length(vec2(abs(q.x) - a, q.y));
    float raised = smoothstep(.25, .6, open), shut = 1. - smoothstep(0., .3, open);

    vec3 paper = mix(mix(PAPER_SMALL, PAPER_REST, dil), mix(PAPER_REST, PAPER, dil), big);
    vec4 o = vec4(0.);
    if (d < 0. && open > .04) {
        float depth = yu - q.y;                                                     // below the upper lid, negative
        float tone = max(1.15 * (1. + depth / max(.30 * (D - U), 1.)), .9 * (abs(t) - .62) / .38) * big;
        o = vec4(screen4(cell) < tone ? INK : paper, 1.);

        float rim = mix(W * .2, min(min(op * W * .45, W * .19) * (1. + .27 * dil), 24.), big);
        vec2 eye = vec2(look.x * (.5 * W - rim) * .55, -.08 * op * W + look.y * .15 * op * W);
        float pupil = rim * mix(.76, .86, dil), twice = step(13.6, pupil) * big;
        pupil = twice > .5 ? min(pupil, 18.) : min(pupil, 10.3);                              // the icon fills its pupil at either size
        pupil = big > .5 ? max(pupil, 7.6) : pupil;
        // The iris steps by whole cells, as one piece: nothing inside it is redrawn on the way.
        vec2 c = cell - floor(vec2(co * eye.x - si * eye.y, si * eye.x + co * eye.y) + .5), v = c + .5 * twice;
        float r = length(v);
        if (big < .5) { if (r < rim) o = vec4(INK, 1.); }
        else if (r < max(rim, pupil + 2.2)) {
            o = vec4(r < pupil || max(rim, pupil + 2.2) - r < 1.15 ? INK : paper, 1.);
            if (r < pupil && (twice > .5 ? mark2(c + 11.) : mark(c + 5.)) > .5) o = vec4(paper, 1.);
        }
    } else {
        // A still shadow instead of the boiling cloud: it only keeps the drawing off a bright window.
        float s = clamp(1. - d / mix(6., 11., big), 0., 1.);
        o = vec4(INK, 1.) * floor(s * s * 6. + .5) / 6. * .8 * mix(.5, 1., open);
        // Most of the quad is far from any lash, and the strokes are the dear part.
        float len = up ? .085 * W * raised : .07 * W * shut;
        if (big > .5 && d < len * 1.4 + 4. && lashes(q, a, up ? U : D, len, up ? -1. : 1.) > .5) o = vec4(paper, 1.);
    }
    // The lid itself: one cell, two where the upper one is heavy.
    if (abs(q.x) <= a && d > -.5 && d < .55 + (up ? .9 * big * pr * raised : 0.)) o = vec4(paper, 1.);
    fragColor = o * qt_Opacity;
}
