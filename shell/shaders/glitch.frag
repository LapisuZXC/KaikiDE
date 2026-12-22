// The talisman's arrival: the slip tears into horizontal bands that jolt
// sideways and split into red and accent ghosts, then settles. progress runs
// 0 → 1; bands appear one by one, so the slip is whole only at the end.
// colorA and colorB are the two ghosts.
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

void main() {
    vec2 uv = qt_TexCoord0;
    // Strongest in the middle of the run, nothing at its end.
    float power = sin(clamp(progress, 0.0, 1.0) * 3.14159) * (1.0 - smoothstep(0.8, 1.0, progress));
    // The tear changes about twelve times over the run.
    float tick = floor(progress * 12.0);
    float band = floor(uv.y * 14.0 + hash(vec2(tick, 3.0)) * 3.0);
    float h = hash(vec2(band, tick));
    float shift = (h - 0.5) * 0.2 * power * step(0.55, hash(vec2(band, tick + 7.0)));
    // A band shows once the run passes its turn.
    float shown = step(hash(vec2(band, 11.0)) * 0.7, progress * 1.15);

    vec4 base = texture(source, vec2(uv.x + shift, uv.y));
    float split = 0.02 * power;
    float a = texture(source, vec2(uv.x + shift + split, uv.y)).a;
    float b = texture(source, vec2(uv.x + shift - split, uv.y)).a;
    vec4 col = base;
    col.rgb = mix(col.rgb, colorA.rgb, clamp(a - base.a, 0.0, 1.0) * power);
    col.a = max(col.a, max(a, b) * power * 0.8);
    col.rgb = mix(col.rgb, colorB.rgb, clamp(b - base.a, 0.0, 1.0) * power);
    // A faint scanline flicker while it tears.
    col.rgb *= 1.0 - 0.18 * power * step(0.5, fract(uv.y * 90.0 + tick));
    fragColor = col * shown * qt_Opacity;
}
