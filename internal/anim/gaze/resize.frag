// Ink with a separate reach on each side, so only the sides that move are dark.
layout(location = 0) out vec4 color;

void main() {
    color = vec4(0.);
    float show = outside_window(hypr_window_uv());
    if (show <= 0. || strength <= 0.) return;
    vec2 cell = grain_cell(hypr_window_uv()), px = cell_centre(cell);
    vec4 far = vec4(body_box.xy - px, px - body_box.xy - body_box.zw);
    float w = rag(px + place.xy);
    vec4 out_there = step(0., far), moving = step(3., reach);
    vec4 depth = max(far + w * out_there, 0.) / max(reach, vec4(1.)) + (1. - moving) * out_there * 9.;
    float dens = clamp(1. - length(max(depth.xy, depth.zw)), 0., 1.);
    // Fray the ends of the dark band where it meets a side that stands still.
    vec4 fray = mix(smoothstep(vec4(-4.), vec4(44.), w * 1.2 - far), vec4(1.), moving);
    if (grain(cell, 1.) < dens * dens * 1.35 * strength * min(min(fray.x, fray.y), min(fray.z, fray.w)))
        color = vec4(INK, 1.) * show;
}
