#!/usr/bin/env python3
"""Verify native clipboard with real framework shortcuts and Unicode models."""
import argparse,json,re,subprocess
from pathlib import Path
p=argparse.ArgumentParser();p.add_argument('--target',required=True);p.add_argument('--framework',choices=['viva','mygo'],required=True);p.add_argument('--field',nargs=2,type=float,required=True);p.add_argument('--name',required=True);a=p.parse_args()
root=Path(__file__).resolve().parents[1];out=root/'evidence/local'/a.name;out.mkdir(parents=True,exist_ok=True)
def hdc(*args):return subprocess.check_output(['hdc','-t',a.target,*map(str,args)],text=True,stderr=subprocess.STDOUT,timeout=30)
def nodes(n):
 yield n.get('attributes',{})
 for c in n.get('children',[]):yield from nodes(c)
def layout():
 remote='/data/local/tmp/ability-go-clipboard.json';hdc('shell','uitest','dumpLayout','-p',remote);path=out/'layout.json';hdc('file','recv',remote,path);tree=json.loads(path.read_text());own=next((n for n in tree.get('children',[]) if n.get('attributes',{}).get('bundleName')=='dev.ability.go.examples'),None);return list(nodes(own)) if own else []
def node(key):return next(n for n in layout() if n.get('id')==key and n.get('visible')=='true')
def bounds(n):return list(map(int,re.findall(r'-?\d+',n['bounds'])))
def focus():
 x0,y0,x1,y1=bounds(node('native-surface'));hdc('shell','uitest','uiInput','click',round(x0+(x1-x0)*a.field[0]),round(y0+(y1-y0)*a.field[1]));layout()
def key(*keys):hdc('shell','uitest','uiInput','keyEvent',*keys)
def inspect():
 x0,y0,x1,y1=bounds(node('inspect'));hdc('shell','uitest','uiInput','click',(x0+x1)//2,(y0+y1)//2);raw=node('stats')['text'];m=re.search(r'input=("(?:[^"\\]|\\.)*")',raw)
 if 'service-error=' in raw:raise RuntimeError('Platform service failed: '+raw)
 if not raw.startswith(a.framework+':') or not m:raise RuntimeError('Expected integration field diagnostics: '+raw)
 return json.loads(m[1]),raw
result={'target':a.target,'framework':a.framework,'artifact':json.loads((root/'build/last-hap.json').read_text())}
try:
 initial,raw=inspect();assert initial,'Nonempty text is required';result['initial']=raw
 focus();key(2072,2017);key(2072,2019)
 focus();key(2072,2017);key(2055)
 value,result['afterDelete']=inspect();assert value=='',result['afterDelete']
 focus();key(2072,2038)
 value,result['afterPaste']=inspect();assert value==initial,result['afterPaste']
 focus();key(2072,2017);key(2072,2040)
 value,result['afterCut']=inspect();assert value=='',result['afterCut']
 focus();key(2072,2038)
 value,result['afterCutPaste']=inspect();assert value==initial,result['afterCutPaste']
 before=re.search(r'clipboard-changes=(\d+)',result['initial'])
 if before:
  for attempt in range(5):
   after=re.search(r'clipboard-changes=(\d+)',result['afterCutPaste'])
   if after and int(after[1])>int(before[1]):break
   _,result['afterCutPaste']=inspect()
  else:raise RuntimeError('Clipboard content changed but framework observer did not run')
 remote='/data/local/tmp/ability-go-clipboard.jpeg';hdc('shell','snapshot_display','-f',remote);hdc('file','recv',remote,out/'clipboard.jpeg');result['result']='PASS'
except Exception as e:
 result['result']='FAIL';result['failure']=str(e);raise
finally:
 (out/'clipboard-verification.json').write_text(json.dumps(result,indent=2,ensure_ascii=False)+'\n');print(json.dumps(result,indent=2,ensure_ascii=False))
