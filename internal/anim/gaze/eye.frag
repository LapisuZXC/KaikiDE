flat in vec4 e_shape;
flat in vec4 e_look;
flat in vec4 e_mood;
layout(location = 0) out vec4 color;

void main() {
    vec2 cell = grain_cell(hypr_window_uv()), d = cell_centre(cell) - e_shape.xy;
    float a = e_shape.z, open = e_look.x, seed = e_look.w, c = cos(e_shape.w), s = sin(e_shape.w);
    vec2 q = vec2(c * d.x + s * d.y, s * d.x - c * d.y) / a; // y is up
    float g = grain(cell, 1. + seed * 9.), g2 = grain(cell, 4. + seed * 9.);
    // The slit grows sideways before the lids part.
    float x = q.x / mix(.3, 1., smoothstep(0., .32, open)), y = q.y;
    float xx = clamp(1. - x * x, 0., 1.), skew = fract(seed * 7.31) - .5;
    float wobble = (vn(vec2(q.x * 2.6 + seed * 9., boil * .61 + seed * 3.)) - .5) * .07;
    float line = max(.026, 1.1 / a) * sqrt(xx);
    float up = open * (.47 + .1 * skew) * pow(xx, .82) * (1. + .3 * x * skew) + wobble + line;
    float low = -open * (.34 - .06 * skew) * pow(xx, 1.05) * (1. - .25 * x * skew) + wobble * .5 - line;
    float show = mix(outside_window(hypr_window_uv()), 1., over_window);
    if (abs(x) < 1. && min(up - y, y - low) > g * 1.4 / a) {
        bool ink = g2 < lid_shade((up - y) * a, (y - low) * a, (up - low) * a, x) * .9 * smoothstep(12., 30., a);
        vec2 v = vec2(x, y) - e_look.yz;
        float r = length(v), ri = mix(.31, .33, smoothstep(20., 34., a));
        // A small eye has no room for an iris: a solid disc keeps its gaze readable.
        if (r < ri) ink = a < 27. || iris_ink(r / ri, atan(v.y, v.x), seed, .40 * e_mood.x, 9., g, g2, smoothstep(24., 36., a)) > .5;
        color = vec4(ink ? INK : PAPER, 1.) * show;
        return;
    }
    // The broken fold above the upper lid.
    bool fold = a > 20. && abs(y - up - .09 - .05 * xx) < max(.016, 1.05 / a) && x > -.9 && x < .75 &&
        g2 < .8 * smoothstep(.25, .7, open);
    if (!fold) discard;
    color = vec4(PAPER, 1.) * show;
}
