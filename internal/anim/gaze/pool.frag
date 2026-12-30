// The ink an eye lies in. All pools are drawn before all eyes, so no pool covers a neighbour.
flat in vec4 e_shape;
flat in vec4 e_look;
flat in vec4 e_mood;
layout(location = 0) out vec4 color;

void main() {
    vec2 cell = grain_cell(hypr_window_uv()), d = cell_centre(cell) - e_shape.xy;
    float c = cos(e_shape.w), s = sin(e_shape.w);
    vec2 q = vec2(c * d.x + s * d.y, s * d.x - c * d.y) / e_shape.z;
    float open = e_look.x, fall = 1. - length(q / vec2(1.45, mix(.5, 1.08, smoothstep(0., .32, open))));
    if (grain(cell, 4. + e_look.w * 9.) >= fall * 1.9 * smoothstep(0., .35, open)) discard;
    color = vec4(INK, 1.) * mix(outside_window(hypr_window_uv()), 1., over_window);
}
