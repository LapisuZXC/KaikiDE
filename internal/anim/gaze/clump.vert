// One round patch of window that still holds: centre, reach and soft band in logical pixels.
layout(location = 0) in vec4 clump;
flat out vec4 e_clump;
out highp vec2 hypr_uv;

void main() {
    vec2 corner = vec2(gl_VertexID & 1, gl_VertexID >> 1) * 2. - 1.;
    hypr_uv = (clump.xy + corner * clump.z) / place.zw;
    e_clump = clump;
    gl_Position = vec4(hypr_uv * 2. - 1., 0., 1.); // row zero is the top
}
