#version 300 es
precision highp float;
precision highp int;
in vec4 inBounds;
in vec4 inColor;
in vec4 inStyle;
in vec4 inShade1;
in vec4 inShade2;
uniform vec2 uViewport;
uniform float uPixelSize;
out vec2 vPosition;
flat out vec4 vBounds;
flat out vec4 vColor;
flat out vec4 vStyle;
flat out vec4 vShade1;
flat out vec4 vShade2;
const vec2 corners[6]=vec2[](vec2(0,0),vec2(1,0),vec2(0,1),vec2(0,1),vec2(1,0),vec2(1,1));
void main(){
    vec2 lo=inBounds.xy,hi=inBounds.xy+inBounds.zw;
    if(inStyle.w>0.5){lo=min(inBounds.xy,min(inBounds.zw,inStyle.xz))-uPixelSize;hi=max(inBounds.xy,max(inBounds.zw,inStyle.xz))+uPixelSize;}
    else if(inStyle.y>1.5){float reach=inStyle.z+max(inShade1.z,0.0)+max(abs(inShade1.x),abs(inShade1.y));lo-=reach;hi+=reach;}
    vec2 p=mix(lo,hi,corners[gl_VertexID]);
    vec2 ndc=p/uViewport*2.0-1.0;gl_Position=vec4(ndc.x,-ndc.y,0,1);
    vPosition=p;vBounds=inBounds;vColor=inColor;vStyle=inStyle;vShade1=inShade1;vShade2=inShade2;
}
