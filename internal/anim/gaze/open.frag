// The window is one great eye of the same kind as the small ones around it.
// lid: upper and lower lid height, lashes, line width. iris: gaze offset, rim and pupil radius.
// great: half width, how far the eye has become the frame, ink around it, window seen in the pupil.
// bare: how far the window stands without ink behind it, its frame, seed.
layout(location = 0) out vec4 color;

// Lash strokes, x along the lid, d outward.
float lashes(float x, float d, float a, float len, float width, float seed) {
    float c = 0., id = floor(x / width);
    if (d <= 0. || len < 1.) return 0.;
    for (int k = -2; k <= 2; k++) {
        float i = id + float(k), r = h21(vec2(i, seed)), r2 = h21(vec2(i, seed + 9.));
        if (h21(vec2(i, seed + 4.)) < .2) continue;
        float base = (i + .5 + .7 * (r - .5)) * width, t = base / a;
        if (abs(t) > .95) continue;
        float l = len * (.4 + .8 * r2) * (1. - t * t * t * t * .75), tilt = 1.1 * t + .7 * (r - .5);
        c = max(c, step(abs(x - base - tilt * d - tilt * .01 * d * d), (1.9 * (1. - d / l) + .5) * sqrt(1. + tilt * tilt)) * step(d, l));
    }
    return c;
}
void main() {
    vec2 uv = hypr_window_uv(), cell = grain_cell(uv), centre = cell_centre(cell);
    vec4 window = hypr_sample_source(uv);
    float g = grain(cell, 1.), g2 = grain(cell, 4.), a = great.x, m = great.y, seed = bare.z;
    vec2 half_size = body_box.zw * .5;
    vec2 q = (m >= 1. ? uv * place.zw : centre) - body_box.xy - half_size;
    bool up = q.y < 0.;
    float t = clamp(q.x / a, -1., 1.), pr = 1. - t * t, high = up ? lid.x : lid.y;
    float slope = high * 2. * abs(t) / a, d = (abs(q.y) - high * pr) / sqrt(1. + slope * slope);
    if (abs(q.x) > a) d = length(vec2(abs(q.x) - a, q.y));
    float corner = hypr_window_rounding / hypr_scale;
    vec2 bq = abs(q) - half_size + corner;
    d = mix(d, length(max(bq, 0.)) + min(max(bq.x, bq.y), 0.) - corner, m);
    d += (vn(vec2(q.x * .022 + seed, boil * .61)) - .5) * 5. * (1. - m);
    float tall = mix(lid.x + lid.y, half_size.y * 2., m);
    color = vec4(0.);
    if (d < -g * 2. * (1. - step(1., m))) {
        bool ink = g2 < lid_shade(up ? -d : tall, up ? tall : -d, tall, t) * (1. - m);
        color = vec4(ink ? INK : PAPER, 1.);
        vec2 v = q - iris.xy;
        float r = length(v), rim = iris.z, pupil = iris.w;
        if (r < rim) color = vec4(iris_ink(r / rim, atan(-v.y, v.x), seed, pupil / rim, 24., g, g2, 1.) > .5 ? INK : PAPER, 1.);
        // The window comes up in the pupil as grain. Ink backs a translucent one until it stands alone.
        if (r < pupil + g * 3.) color = g2 < great.w ? window + vec4(INK, 1.) * (1. - window.a) * step(bare.x, g) : vec4(INK, 1.);
    } else {
        float dens = clamp(1. - (d + rag(centre + place.xy)) / 120., 0., 1.);
        if (g < dens * dens * 1.35 * great.z) color = vec4(INK, 1.);
        float size = clamp(a / 340., .3, 1.3);
        if (up && abs(d - (.13 * lid.x + 7.) * size - 3. * vn(vec2(q.x * .02, 9.))) < 1.3 && abs(t) < .8 && g2 < .75 * lid.z) color = vec4(PAPER, 1.);
        if (lashes(q.x, d, a, lid.z * (up ? 40. : 15.) * size, (up ? 15. : 24.) * size, up ? 1. : 40.) > .5 && g2 < .93) color = vec4(PAPER, 1.);
    }
    if (abs(d) < lid.w * (.5 + .5 * sqrt(pr + m * (1. - pr))) && g < .94) color = vec4(PAPER, 1.);
    // The window's own frame lies outside its body and comes in over the ink.
    if (d >= 0. && g2 < bare.y) color = window + color * (1. - window.a);
}
