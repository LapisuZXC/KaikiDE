flat in vec4 e_clump;
layout(location = 0) out vec4 color;
void main() { color = vec4(clamp((e_clump.z - length(hypr_uv * place.zw - e_clump.xy)) / e_clump.w, 0., 1.)); }
