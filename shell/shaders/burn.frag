// The talisman burning away: a ragged fire front climbs from the bottom,
// the paper browns ahead of it, an ember line glows at the edge and what is
// behind it is gone. progress runs 0 → 1; colorA is the ember, colorB the
// scorch.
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
    return fract(sin(dot(p, vec2(127.1, 311.7)) + seed * 13.1) * 43758.5453);
}

float noise(vec2 p) {
    vec2 i = floor(p), f = fract(p);
    vec2 u = f * f * (3.0 - 2.0 * f);
    return mix(mix(hash(i), hash(i + vec2(1, 0)), u.x), mix(hash(i + vec2(0, 1)), hash(i + vec2(1, 1)), u.x), u.y);
}

float fbm(vec2 p) {
    float v = 0.0, a = 0.5;
    for (int i = 0; i < 4; i++) {
        v += a * noise(p);
        p *= 2.0;
        a *= 0.5;
    }
    return v;
}

void main() {
    vec2 uv = qt_TexCoord0;
    vec4 base = texture(source, uv);
    // Height of the paper above the bottom edge, roughened by the noise.
    float level = (1.0 - uv.y) * 0.75 + fbm(uv * vec2(6.0, 9.0)) * 0.45;
    float front = progress * 1.3;
    float burnt = smoothstep(front - 0.02, front, level);        // 0 burnt, 1 paper
    float edge = 1.0 - smoothstep(0.0, 0.07, abs(level - front)); // the ember line
    float brown = 1.0 - smoothstep(front, front + 0.18, level);   // scorched ahead of it

    // Fade the scorch in rather than switch it on in one frame.
    float lit = smoothstep(0.0, 0.1, progress);
    vec4 col = base;
    // Premultiplied: tints scale with the paper's alpha, so the transparent
    // margin around the slip stays clear.
    col.rgb = mix(col.rgb, colorB.rgb * base.a, brown * 0.7 * lit);
    col.rgb = mix(col.rgb, colorA.rgb * base.a, edge * lit);
    col *= burnt;
    col.rgb += colorA.rgb * edge * base.a * 0.6 * lit;
    fragColor = col * qt_Opacity;
}
