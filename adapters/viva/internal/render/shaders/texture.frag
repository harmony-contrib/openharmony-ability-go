#version 300 es
precision highp float;
in vec2 uv;
uniform sampler2D uTexture;
uniform vec4 uRect;
uniform vec4 uStyle;
out vec4 outColor;
float roundedDistance(vec2 p,vec2 h,float r){vec2 q=abs(p)-h+r;return length(max(q,vec2(0.0)))+min(max(q.x,q.y),0.0)-r;}
void main(){
    vec4 color=texture(uTexture,uv);
    float coverage=1.0;
    vec2 halfSize=uRect.zw*0.5;
    float radius=clamp(uStyle.x,0.0,min(halfSize.x,halfSize.y));
    if(radius>0.0){
        vec2 p=uv*uRect.zw-halfSize;
        coverage=clamp(0.5-roundedDistance(p,halfSize,radius)/max(uStyle.z,0.0001),0.0,1.0);
    }
    float alpha=clamp(1.0-uStyle.y,0.0,1.0)*coverage;
    outColor=color*alpha;
}
