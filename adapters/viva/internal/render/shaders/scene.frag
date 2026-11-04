#version 300 es
precision highp float;
precision highp int;
in vec2 vPosition;
flat in vec4 vBounds;
flat in vec4 vColor;
flat in vec4 vStyle;
flat in vec4 vShade1;
flat in vec4 vShade2;
uniform vec2 uViewport;
uniform float uPixelSize;
out vec4 outColor;
float cross2(vec2 a,vec2 b){return a.x*b.y-a.y*b.x;}
float roundedDistance(vec2 p,vec2 h,float r){vec2 q=abs(p)-h+r;return length(max(q,vec2(0)))+min(max(q.x,q.y),0.0)-r;}
float edge(vec2 p,vec2 a,vec2 b){vec2 e=b-a;return cross2(e,p-a)/max(length(e),0.000001);}
bool marked(float mask,float bit){return mod(floor(mask/bit),2.0)>0.5;}
void main(){
    float coverage=1.0;vec4 color=vColor;
    if(vStyle.w>0.5){
        vec2 a=vBounds.xy,b=vBounds.zw,c=vStyle.xz;
        float area=cross2(b-a,c-a);
        if(abs(area)<0.00000001){outColor=vec4(0);return;}
        vec2 p=vec2(gl_FragCoord.x,uViewport.y/uPixelSize-gl_FragCoord.y)*uPixelSize;
        float sign=area>0.0?1.0:-1.0,mask=vStyle.w-1.0;
        float d0=sign*edge(p,a,b),d1=sign*edge(p,b,c),d2=sign*edge(p,c,a);
        float c0=marked(mask,1.0)?clamp(0.5+d0/uPixelSize,0.0,1.0):step(0.0,d0);
        float c1=marked(mask,2.0)?clamp(0.5+d1/uPixelSize,0.0,1.0):step(0.0,d1);
        float c2=marked(mask,4.0)?clamp(0.5+d2/uPixelSize,0.0,1.0):step(0.0,d2);
        coverage=min(c0,min(c1,c2));vec2 delta=p-a;
        color=clamp(vColor+cross2(delta,c-a)/area*(vShade1-vColor)+cross2(b-a,delta)/area*(vShade2-vColor),0.0,1.0);
    }else{
        vec2 size=vBounds.zw,p=vPosition-vBounds.xy,halfSize=size*0.5;
        float radius=clamp(vStyle.x,0.0,min(halfSize.x,halfSize.y));
        if(vStyle.y>1.5){
            vec2 expanded=max(halfSize+vShade1.z,vec2(0));float shadowRadius=radius>0.0?clamp(radius+vShade1.z,0.0,min(expanded.x,expanded.y)):0.0;
            float d=roundedDistance(p-halfSize-vShade1.xy,expanded,shadowRadius);
            float t=clamp(0.5-d/(max(2.0*vStyle.z,uPixelSize)),0.0,1.0);coverage=t*t*(3.0-2.0*t);
            float hole=roundedDistance(p-halfSize,halfSize,radius);coverage*=1.0-clamp(0.5-hole/uPixelSize,0.0,1.0);
        }else if(radius>0.0){coverage=clamp(0.5-roundedDistance(p-halfSize,halfSize,radius)/uPixelSize,0.0,1.0);}
    }
    float alpha=color.a*coverage;outColor=vec4(color.rgb*alpha,alpha);
}
