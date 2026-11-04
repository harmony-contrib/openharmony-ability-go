#!/usr/bin/env python3
"""Package prebuilt native libraries; optionally install/run on one explicit device."""
import argparse
import hashlib
import json
import os
from pathlib import Path
import subprocess

ROOT=Path(__file__).resolve().parents[1]
def run(args,env=None):
    p=subprocess.run(list(map(str,args)),env=env,cwd=ROOT/'examples/hap',text=True,stdout=subprocess.PIPE,stderr=subprocess.STDOUT)
    return p
def main():
    parser=argparse.ArgumentParser();parser.add_argument('--target');args=parser.parse_args()
    studio=Path(os.environ.get('DEVECO_STUDIO_HOME',str(Path.home()/'.meat/ide/DevEco-Studio-26.0.0.821.app/Contents')))
    env=os.environ.copy();env.update(JAVA_HOME=str(studio/'jbr/Contents/Home'),DEVECO_SDK_HOME=str(studio/'sdk'))
    p=run([studio/'tools/hvigor/bin/hvigorw','assembleHap','--mode','module','-p','product=default','-p','module=entry@default','-p','buildMode=debug','--no-daemon'],env)
    log=ROOT/'build/logs/hap.log';log.parent.mkdir(parents=True,exist_ok=True);log.write_text(p.stdout)
    if p.returncode:print(p.stdout[-12000:]);raise SystemExit(p.returncode)
    hap=ROOT/'examples/hap/entry/build/default/outputs/default/entry-default-unsigned.hap'
    native={str(p.relative_to(ROOT/'examples/hap/entry/libs')):hashlib.sha256(p.read_bytes()).hexdigest() for p in (ROOT/'examples/hap/entry/libs').glob('*/libentry.so')}
    builds=[]
    for path in (ROOT/'build').glob('*/*/build.json'):
        record=json.loads(path.read_text())
        if record.get('librarySha256') in native.values():builds.append(record)
    record={'hap':str(hap),'hapSha256':hashlib.sha256(hap.read_bytes()).hexdigest(),'nativeLibraries':native,'nativeBuilds':builds,'target':args.target,'sdk':str(studio)}
    manifest=ROOT/'build/last-hap.json';manifest.write_text(json.dumps(record,indent=2)+'\n')
    print('HAP build passed: '+str(hap));print('sha256='+record['hapSha256']);print('Build log: '+str(log))
    if args.target:
        # Replacing a HAP may leave a cached native process alive. Stop it
        # explicitly so validation always loads the new libentry.so.
        run(['hdc','-t',args.target,'shell','aa','force-stop','dev.ability.go.examples'])
        p=run(['hdc','-t',args.target,'install',hap]);print(p.stdout)
        if p.returncode or 'install bundle successfully' not in p.stdout:raise SystemExit('Install failed')
        p=run(['hdc','-t',args.target,'shell','aa','start','-b','dev.ability.go.examples','-a','EntryAbility']);print(p.stdout)
        if p.returncode or 'start ability successfully' not in p.stdout:raise SystemExit('Start failed')
if __name__=='__main__':main()
