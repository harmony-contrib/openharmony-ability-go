#!/usr/bin/env python3
"""Submit real Chinese/emoji candidates through the emulator's system IME.

Requires its observed Simplified Chinese IME: nihao -> Space -> 你好;
xiaolian -> candidate 2 -> 😊. This never calls a framework editing API.
Field/save coordinates are fractions of the observed native XComponent.
"""
import argparse
import json
from pathlib import Path
import re
import subprocess

ROOT=Path(__file__).resolve().parents[1]
def main():
    p=argparse.ArgumentParser()
    p.add_argument('--target',required=True)
    p.add_argument('--framework',required=True,choices=['viva','mygo'])
    p.add_argument('--field',required=True,type=float,nargs=2)
    p.add_argument('--save',type=float,nargs=2)
    p.add_argument('--expect-model',action='store_true')
    p.add_argument('--backspace',action='store_true')
    p.add_argument('--name',required=True)
    args=p.parse_args();out=ROOT/'evidence/local'/args.name;out.mkdir(parents=True,exist_ok=True)
    def hdc(*a):
        r=subprocess.run(['hdc','-t',args.target,*map(str,a)],text=True,stdout=subprocess.PIPE,stderr=subprocess.STDOUT,check=True,timeout=30)
        return r.stdout
    def nodes(n):
        yield n.get('attributes',{})
        for c in n.get('children',[]):yield from nodes(c)
    def layout():
        hdc('shell','uitest','dumpLayout','-p','/data/local/tmp/ability-go-input.json')
        path=out/'layout.json';hdc('file','recv','/data/local/tmp/ability-go-input.json',path)
        tree=json.loads(path.read_text())
        own=next((n for n in tree.get('children',[]) if n.get('attributes',{}).get('bundleName')=='dev.ability.go.examples'),None)
        return list(nodes(own)) if own is not None else []
    def node(items,key):
        return next(n for n in items if n.get('id')==key and n.get('visible')=='true')
    def rect(n):return list(map(int,re.findall(r'-?\d+',n['bounds'])))
    def point(fractions):
        a,b,c,d=rect(node(layout(),'native-surface'));x,y=fractions
        if not 0<=x<=1 or not 0<=y<=1:raise RuntimeError('fractions outside native surface')
        return round(a+(c-a)*x),round(b+(d-b)*y)
    def click_id(key):
        a,b,c,d=rect(node(layout(),key));hdc('shell','uitest','uiInput','click',(a+c)//2,(b+d)//2)
    def inspect():
        click_id('inspect');raw=node(layout(),'stats')['text']
        if 'service-error=' in raw:raise RuntimeError('Platform service failed: '+raw)
        if not raw.startswith(args.framework+':'):raise RuntimeError('Unexpected framework: '+raw)
        err=re.search(r' error=("(?:[^"\\]|\\.)*")$',raw)
        if err and json.loads(err[1]):raise RuntimeError('Native error: '+json.loads(err[1]))
        return raw
    def snapshot(name):
        remote='/data/local/tmp/'+name+'.jpeg';hdc('shell','snapshot_display','-f',remote);hdc('file','recv',remote,out/(name+'.jpeg'))
    x,y=point(args.field)
    hdc('shell','uitest','uiInput','click',x,y)
    layout()
    hdc('shell','uitest','uiInput','text','nihao')
    hdc('shell','uitest','uiInput','keyEvent',2050)
    hdc('shell','uitest','uiInput','text','xiaolian')
    hdc('shell','uitest','uiInput','keyEvent',2002)
    typed=inspect()
    if args.expect_model and 'input="你好😊"' not in typed:raise RuntimeError('Unexpected model after IME commit: '+typed)
    snapshot('unicode')
    result={'target':args.target,'framework':args.framework,'afterInput':typed,'expected':'你好😊'}
    manifest=ROOT/'build/last-hap.json'
    if manifest.is_file():result['artifact']=json.loads(manifest.read_text())
    if args.save:
        x,y=point(args.save);hdc('shell','uitest','uiInput','click',x,y)
        result['afterSave']=inspect();snapshot('saved')
    if args.backspace:
        x,y=point(args.field);hdc('shell','uitest','uiInput','click',x,y)
        hdc('shell','uitest','uiInput','keyEvent',2055)
        deleted=inspect()
        if args.expect_model and 'input="你好"' not in deleted:raise RuntimeError('Backspace split Unicode or deleted extra text: '+deleted)
        result['afterBackspace']=deleted;snapshot('backspace')
    result['result']='PASS'
    (out/'input-verification.json').write_text(json.dumps(result,indent=2,ensure_ascii=False)+'\n')
    print(json.dumps(result,indent=2,ensure_ascii=False))
if __name__=='__main__':main()
