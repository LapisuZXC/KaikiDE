// The one visual language of gaze. Every event draws with these pieces and nothing else:
// 1-bit grain in 2 px cells that boils 12 times a second, one ink, one paper, one eye.
const vec3 INK = vec3(.016, .016, .022);
const vec3 PAPER = vec3(.95, .94, .905);

float h21(vec2 p) { p = fract(p * vec2(123.34, 456.21)); p += dot(p, p + 45.32); return fract(p.x * p.y); }
float vn(vec2 p) {
    vec2 i = floor(p), f = fract(p);
    f = f * f * (3. - 2. * f);
    return mix(mix(h21(i), h21(i + vec2(1, 0)), f.x), mix(h21(i + vec2(0, 1)), h21(i + vec2(1, 1)), f.x), f.y);
}
float grain(vec2 cell, float k) { return h21(cell * (1. + k * .031) + boil * vec2(1.7, 2.3) + k * 7.1); }
// How far the dark is pushed in or out, in pixels: the same rag on every edge of the ink.
float rag(vec2 px) { return (vn(px / 46. + boil * .37) - .5) * 34. + (vn(px / 13. - boil * .21) - .5) * 12.; }

// Whole device pixels in one grain cell. A fractional cell would shimmer on a scaled output.
float cell_device() { return max(1., floor(2. * hypr_scale + .5)); }
// The grain is pinned to the output, not to the window: a moving edge must not drag it along.
// uv is hypr_window_uv(): the host defines it for fragments only, and this file also joins the vertices.
vec2 grain_cell(vec2 uv) {
    vec2 local = uv * place.zw + place.xy;
    return floor((local * hypr_scale + .01) / cell_device());
}
// The centre of a cell in logical pixels from the capture's corner.
vec2 cell_centre(vec2 cell) { return (cell + .5) * cell_device() / hypr_scale - place.xy; }

float box_distance(vec2 p, vec4 r) {
    vec2 q = abs(p - r.xy - r.zw * .5) - r.zw * .5;
    return length(max(q, 0.)) + min(max(q.x, q.y), 0.);
}

// 1 outside the window, 0 inside: a translucent window must not show the ink behind it.
float outside_window(vec2 uv) {
    vec2 p = uv * place.zw - body_box.xy, half_size = body_box.zw * .5;
    vec4 r = hypr_window_radii / hypr_scale;
    p -= half_size;
    float radius = p.x < 0. ? (p.y < 0. ? r.x : r.w) : (p.y < 0. ? r.y : r.z);
    vec2 q = abs(p) - half_size + radius;
    float d = length(max(q, 0.)) + min(max(q.x, q.y), 0.) - radius;
    return clamp(d * hypr_scale + .5, 0., 1.);
}

// The iris: 1 is ink. t: 0 centre .. 1 rim, pr: pupil share, rays: strokes per radian.
float iris_ink(float t, float an, float seed, float pr, float rays, float g, float g2, float fine) {
    float a = h21(vec2(floor(an * rays + seed * 5.), seed)), b = h21(vec2(floor(an * rays * 2.1 + seed * 3.), seed + 2.));
    float k = (t - pr) / max(1. - pr, .01);
    float ink = step(1. - (1. - pr) * (.27 + g * .1), t); // the rim keeps its share as the pupil widens
    ink = max(ink, step(t, pr + g * .03));
    ink = max(ink, step(.52, a) * step(g2, smoothstep(.25, .95, k) * 1.1) * fine);
    return max(ink, step(.6, b) * step(k, .55) * step(g, .6) * fine);
}
// Shade on the eyeball under the lids. u: px below the upper lid, l: px above the lower, h: eye height px.
float lid_shade(float u, float l, float h, float x) {
    return .8 * smoothstep(.36 * h, 0., u) + .55 * smoothstep(.55, 1., abs(x)) + .3 * smoothstep(.16 * h, 0., l);
}
