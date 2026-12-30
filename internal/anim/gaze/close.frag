// The window crumbles into paper grain around the clumps that still hold, over a thinning veil of ink.
uniform sampler2D field;
layout(location = 0) out vec4 color;

void main() {
    vec2 uv = hypr_window_uv(), cell = grain_cell(uv), px = cell_centre(cell), at = px + place.xy;
    float g = grain(cell, 1.), g2 = grain(cell, 4.);
    vec4 window = hypr_sample_source(uv);
    float raw = texture(field, px / place.zw).a;
    float hold = max(raw + (vn(at / 23.) - .5) * 1.5 * raw * (1. - raw), solid);
    if (window.a > 0. && hold >= .995) { color = window; return; }
    float d = box_distance(px, body_box);
    float dens = clamp(1. - (d + rag(at) + 14.) / 64., 0., 1.);
    // The ink thins grain by grain as the eyes go out.
    dens = dens * dens * 1.35 * veil * mix(1., .45 + 1.1 * vn(at / 53. + 9.), 1. - veil);
    color = g2 < dens ? vec4(INK, 1.) : vec4(0.);
    if (window.a > 0. && g < smoothstep(.02, .7, hold))
        color = g2 < smoothstep(.3, .85, hold) ? window : vec4(PAPER, 1.) * window.a;
}
