#version 300 es
precision highp float;
uniform vec2 uViewport;
uniform vec4 uRect;
out vec2 uv;
const vec2 corners[6]=vec2[](vec2(0,0),vec2(1,0),vec2(0,1),vec2(0,1),vec2(1,0),vec2(1,1));
void main(){uv=corners[gl_VertexID];vec2 p=(uRect.xy+uv*uRect.zw)/uViewport*2.0-1.0;gl_Position=vec4(p.x,-p.y,0,1);}
