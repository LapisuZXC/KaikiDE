// The dark the window leaves behind: ink around two boxes that lag after it. Corner to corner, so
// that the damage of a fast drag stays one shape.
layout(location = 0) out vec4 color;

void main() {
    color = vec4(0.);
    float show = outside_window(hypr_window_uv());
    if (show <= 0. || strength <= 0.) return;
    vec2 cell = grain_cell(hypr_window_uv()), px = cell_centre(cell);
    float d = min(box_distance(px, trail_near), box_distance(px, trail_far)) + rag(px + place.xy);
    float dens = clamp(1. - d / 70., 0., 1.);
    if (grain(cell, 1.) < dens * dens * 1.35 * strength) color = vec4(INK, 1.) * show;
}
