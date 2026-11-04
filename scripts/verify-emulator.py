#!/usr/bin/env python3
"""Observe an installed example through UI Test, including GPU idle/recreation.

No screenshots are inferred from builds: snapshots and native stats come from
the running device. --click uses fractions of the observed XComponent bounds.
"""
import argparse
import json
from pathlib import Path
import re
import subprocess
import time

ROOT=Path(__file__).resolve().parents[1]
def main():
    p=argparse.ArgumentParser()
    p.add_argument('--target',required=True)
    p.add_argument('--framework',required=True,choices=['ability','viva','mygo'])
    p.add_argument('--select',action='store_true')
    p.add_argument('--restart',action='store_true')
    p.add_argument('--click',type=float,nargs=2)
    p.add_argument('--recreate',action='store_true')
    p.add_argument('--resize',action='store_true')
    p.add_argument('--background',action='store_true')
    p.add_argument('--close',action='store_true')
    p.add_argument('--skip-idle',action='store_true',help='For applications that intentionally run their own animation/timers')
    p.add_argument('--compact',action='store_true')
    p.add_argument('--scroll',type=float,nargs=2,metavar=('X','Y'))
    p.add_argument('--name',default='emulator')
    args=p.parse_args()
    out=ROOT/'evidence/local'/args.name
    out.mkdir(parents=True,exist_ok=True)
    def hdc(*a):
        run=subprocess.run(['hdc','-t',args.target,*map(str,a)],text=True,stdout=subprocess.PIPE,stderr=subprocess.STDOUT,timeout=30)
        if run.returncode:raise RuntimeError(run.stdout)
        return run.stdout
    def nodes(n):
        yield n.get('attributes',{})
        for child in n.get('children',[]):yield from nodes(child)
    def layout():
        remote='/data/local/tmp/ability-go-layout.json'
        hdc('shell','uitest','dumpLayout','-p',remote)
        path=out/'layout.json';hdc('file','recv',remote,path)
        tree=json.loads(path.read_text())
        own=next((n for n in tree.get('children',[]) if n.get('attributes',{}).get('bundleName')=='dev.ability.go.examples'),None)
        return list(nodes(own)) if own is not None else []
    def node(items,key):
        found=[n for n in items if n.get('id')==key and n.get('visible')=='true']
        if not found:raise RuntimeError('No visible UI node: '+key)
        return found[0]
    def rect(n):
        v=list(map(int,re.findall(r'-?\d+',n['bounds'])))
        if len(v)!=4:raise RuntimeError('Unexpected bounds '+n['bounds'])
        return v
    def click(key):
        a,b,c,d=rect(node(layout(),key));hdc('shell','uitest','uiInput','click',(a+c)//2,(b+d)//2)
    def stats(attempt=0):
        click('inspect');raw=node(layout(),'stats').get('text','')
        if 'service-error=' in raw:raise RuntimeError('Platform service failed: '+raw)
        m=re.search(r'^([a-z]+): frames=(\d+) events=(\d+) wakes=(\d+) generation=(\d+)',raw)
        if not m:raise RuntimeError('Invalid native stats: '+raw)
        error=re.search(r' error=("(?:[^"\\]|\\.)*")$',raw)
        if error and json.loads(error[1]):raise RuntimeError('Native error: '+json.loads(error[1]))
        v={'framework':m[1],'frames':int(m[2]),'events':int(m[3]),'wakes':int(m[4]),'generation':int(m[5]),'raw':raw}
        origin=re.search(r'origin=(-?[0-9.]+),(-?[0-9.]+)',raw)
        if origin:
            v['surfaceOrigin']=[float(origin[1]),float(origin[2])]
            actual=rect(node(layout(),'native-surface'))[:2]
            if any(abs(x-y)>2 for x,y in zip(v['surfaceOrigin'],actual)):
                # ArkUI lays out diagnostic text before its area-change callback
                # reaches the Go event queue. Require eventual exact agreement.
                if attempt<8:return stats(attempt+1)
                raise RuntimeError(f"Surface screen coordinates differ: {v['surfaceOrigin']} vs {actual}")
        for k in ['presents','draws']:
            found=re.search(k+r'=(\d+)',raw)
            if found:v[k]=int(found[1])
        return v
    if args.restart:
        hdc('shell','aa','force-stop','dev.ability.go.examples')
        hdc('shell','aa','start','-b','dev.ability.go.examples','-a','EntryAbility')
    # Wait for the real ArkTS page, then select once. Hosted framework state is
    # process-wide; selecting MyGo twice is deliberately not a restart API.
    for attempt in range(30):
        try:node(layout(),'inspect');break
        except RuntimeError:
            if attempt==29:raise
            time.sleep(.1)
    if args.select:click(args.framework)
    def wait_frame(after=-1,presents=-1):
        for attempt in range(30):
            v=stats()
            if v['framework']==args.framework and v['frames']>after and v.get('draws',0)>0 and v.get('presents',0)>max(0,presents):return v
            time.sleep(.1)
        raise RuntimeError('No real GPU frame: '+v['raw'])
    def snapshot(label):
        name=args.framework+'-'+label+'.jpeg';remote='/data/local/tmp/'+name
        result=hdc('shell','snapshot_display','-f',remote)
        if 'success: snapshot' not in result:raise RuntimeError(result)
        hdc('file','recv',remote,out/name)
    evidence={'target':args.target,'pid':hdc('shell','pidof','dev.ability.go.examples').strip()}
    manifest=ROOT/'build/last-hap.json'
    if manifest.is_file():evidence['artifact']=json.loads(manifest.read_text())
    baseline=wait_frame(0);evidence['initial']=baseline;snapshot('initial')
    if args.compact:
        before=stats();click('toggle-compact');evidence['afterCompact']=wait_frame(before['frames'],before['presents']);snapshot('compact')
    if args.scroll:
        before=stats();a,b,c,d=rect(node(layout(),'native-surface'));x,y=args.scroll
        px,py=round(a+(c-a)*x),round(b+(d-b)*y)
        hdc('shell','uitest','uiInput','click',px,py)
        # -trace uses absolute endpoints; move one pixel into the observed
        # target so the real mouse has a fresh hit-test position.
        hdc('shell','uinput','-M','--trace',px-1,py,px,py,100)
        hdc('shell','uinput','-M','-s',5)
        evidence['afterScroll']=wait_frame(before['frames'],before['presents']);snapshot('scrolled')
    if args.click:
        a,b,c,d=rect(node(layout(),'native-surface'))
        x,y=args.click
        if not 0<=x<=1 or not 0<=y<=1:raise RuntimeError('Click fractions must lie in the surface')
        hdc('shell','uitest','uiInput','click',round(a+(c-a)*x),round(b+(d-b)*y))
        evidence['afterClick']=wait_frame(baseline['frames'],baseline['presents']);snapshot('clicked')
        before_model=re.search(r'model clicks=(\d+)',baseline['raw'])
        after_model=re.search(r'model clicks=(\d+)',evidence['afterClick']['raw'])
        if before_model and (not after_model or int(after_model[1])<=int(before_model[1])):raise RuntimeError('Framework button callback did not update its model')
    if args.resize:
        before=stats();bounds=rect(node(layout(),'native-surface'))
        prior_max=re.search(r'window-maximized=(true|false)',before['raw'])
        def wait_window(v,expected):
            if prior_max:
                for attempt in range(8):
                    if 'window-maximized='+expected in v['raw']:return v
                    v=stats()
                raise RuntimeError('Framework window state differs from OS action: '+v['raw'])
            return v
        click('EnhanceMaximizeBtn');after=wait_frame(before['frames'],before['presents'])
        after=wait_window(after,'false' if prior_max and prior_max[1]=='true' else 'true')
        resized=rect(node(layout(),'native-surface'))
        if (bounds[2]-bounds[0],bounds[3]-bounds[1])==(resized[2]-resized[0],resized[3]-resized[1]):raise RuntimeError('Native surface did not resize')
        if after['generation']<=before['generation']:raise RuntimeError('Resize kept the old generation')
        evidence['afterResize']=after;evidence['resizeBounds']={'before':bounds,'after':resized};snapshot('resized')
        click('EnhanceMaximizeBtn');restored=wait_frame(after['frames'],after['presents'])
        restored=wait_window(restored,prior_max[1] if prior_max else 'false')
        evidence['afterRestore']=restored;snapshot('restored')
    if args.background:
        before=stats();click('EnhanceMinimizeBtn')
        for attempt in range(30):
            state=hdc('shell','aa','dump','-l')
            own=re.search(r'bundle name \[dev\.ability\.go\.examples\].*?state #([A-Z_]+)',state,re.S)
            if own is None or own[1] not in ('FOREGROUND','FOREGROUNDING'):break
            time.sleep(.1)
        else:raise RuntimeError('Ability did not leave foreground')
        evidence['backgroundState']=state
        hdc('shell','aa','start','-b','dev.ability.go.examples','-a','EntryAbility')
        evidence['afterResume']=wait_frame(before['frames'],before['presents']);snapshot('resumed')
    if args.recreate:
        before=stats();click('toggle-surface')
        if node(layout(),'toggle-surface').get('text')!='Attach surface':raise RuntimeError('Surface did not detach')
        click('toggle-surface');after=wait_frame(before['frames'],before['presents'])
        if after['generation']<=before['generation']:raise RuntimeError('Surface generation did not change')
        evidence['afterRecreation']=after;snapshot('recreated')
    # Let finite hover/focus transitions settle, then check that the native
    # host and renderer submit no periodic frames while the page stays idle.
    if not args.skip_idle:
        previous=stats()
        for attempt in range(20):
            time.sleep(.4);current=stats()
            if current['frames']==previous['frames']:break
            previous=current
        else:raise RuntimeError('Frames never settled')
        time.sleep(1.2);idle=stats()
        if (idle['frames'],idle['presents'],idle['draws'])!=(current['frames'],current['presents'],current['draws']):raise RuntimeError('Native renderer did work while idle: '+idle['raw'])
        evidence['idleBefore']=current;evidence['idleAfter']=idle
    if args.close:
        if any(n.get('id')=='EnhanceCloseBtn' and n.get('visible')=='true' for n in layout()):
            click('EnhanceCloseBtn');evidence['closeInput']='system window close button'
        else:
            hdc('shell','uitest','uiInput','keyEvent','Back');evidence['closeInput']='system back key'
        for attempt in range(30):
            state=hdc('shell','aa','dump','-l')
            if 'dev.ability.go.examples' not in state:break
            time.sleep(.1)
        else:raise RuntimeError('Native framework did not close its Ability')
        evidence['closeState']=state
    evidence['result']='PASS'
    (out/'verification.json').write_text(json.dumps(evidence,indent=2,ensure_ascii=False)+'\n')
    print(json.dumps(evidence,ensure_ascii=False,indent=2))
if __name__=='__main__':main()
