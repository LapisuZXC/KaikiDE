// The talisman's arrival: the slip tears into horizontal bands that jolt
// sideways and split into red and accent ghosts, then settles. progress runs
// 0 → 1; bands appear one by one, so the slip is whole only at the end.
// colorA and colorB are the two ghosts. The layer has a transparent margin
// around the slip, so a band can leave the slip's outline.
#version 440

layout(location = 0) in vec2 qt_TexCoord0;
layout(location = 0) out vec4 fragColor;

layout(std140, binding = 0) uniform buf {
    mat4 qt_Matrix;
    float qt_Opacity;
    float progress;
    float seed;
    vec4 colorA;
    vec4 colorB;
};

layout(binding = 1) uniform sampler2D source;

float hash(vec2 p) {
    return fract(sin(dot(p, vec2(127.1, 311.7)) + seed * 17.3) * 43758.5453);
}

// Transparent outside the layer instead of repeating its edge.
vec4 at(vec2 uv) {
    if (uv.x < 0.0 || uv.x > 1.0) return vec4(0.0);
    return texture(source, uv);
}

void main() {
    vec2 uv = qt_TexCoord0;
    // Strongest in the middle of the run, nothing at its end.
    float power = sin(clamp(progress, 0.0, 1.0) * 3.14159) * (1.0 - smoothstep(0.8, 1.0, progress));
    // The tear changes about twelve times over the run.
    float tick = floor(progress * 12.0);
    float band = floor(uv.y * 14.0 + hash(vec2(tick, 3.0)) * 3.0);
    float h = hash(vec2(band, tick));
    float shift = (h - 0.5) * 0.16 * power * step(0.55, hash(vec2(band, tick + 7.0)));
    // A band shows once the run passes its turn.
    float shown = step(hash(vec2(band, 11.0)) * 0.7, progress * 1.15);

    float split = 0.018 * power;
    vec4 base = at(vec2(uv.x + shift, uv.y));
    vec4 right = at(vec2(uv.x + shift + split, uv.y));
    vec4 left = at(vec2(uv.x + shift - split, uv.y));
    // Inside the slip: a channel split. Outside it: the ghosts' colours.
    vec4 col = vec4(right.r, base.g, left.b, base.a);
    float ghostA = clamp(right.a - base.a, 0.0, 1.0) * power;
    float ghostB = clamp(left.a - base.a, 0.0, 1.0) * power;
    col += colorA * ghostA * 0.8 + colorB * ghostB * 0.8; // premultiplied
    // Scanlines about three pixels apart while it tears.
    col.rgb *= 1.0 - 0.2 * power * step(0.5, fract(gl_FragCoord.y / 3.0 + tick));
    fragColor = col * shown * qt_Opacity;
}
