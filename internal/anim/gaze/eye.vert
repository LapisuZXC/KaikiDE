// shape: centre and half width in logical pixels from the capture's corner, angle.
// look: openness, gaze x and y, seed. mood: pupil scale, the rest is unused.
layout(location = 0) in vec4 shape;
layout(location = 1) in vec4 look;
layout(location = 2) in vec4 mood;
flat out vec4 e_shape;
flat out vec4 e_look;
flat out vec4 e_mood;
out highp vec2 hypr_uv;

void main() {
    vec2 corner = vec2(gl_VertexID & 1, gl_VertexID >> 1) * 2. - 1.;
    vec2 at = (shape.xy + corner * (shape.z * 1.55 + 4.)) / place.zw;
    hypr_uv = (at - hypr_domain.xy) / hypr_domain.zw;
    e_shape = shape;
    e_look = look;
    e_mood = mood;
    gl_Position = vec4(hypr_uv * 2. - 1., 0., 1.); // row zero is the top
}
