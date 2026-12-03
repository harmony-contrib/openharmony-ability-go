#!/usr/bin/env python3
"""Package prebuilt native libraries; optionally install/run on one explicit device."""
import argparse
import hashlib
import json
import os
from pathlib import Path
import shutil
import subprocess
import zipfile

ROOT=Path(__file__).resolve().parents[1]
def run(args,env=None):
    p=subprocess.run(list(map(str,args)),env=env,cwd=ROOT/'examples/hap',text=True,stdout=subprocess.PIPE,stderr=subprocess.STDOUT)
    return p
def resolve_studio():
    if os.environ.get('DEVECO_STUDIO_HOME'):
        return Path(os.environ['DEVECO_STUDIO_HOME']).resolve()
    candidates=[
        Path('/Applications/DevEco-Studio.app/Contents'),
        Path.home()/'.meat/ide/DevEco-Studio-26.0.0.821.app/Contents',
    ]
    for candidate in candidates:
        if (candidate/'tools/hvigor/bin/hvigorw').is_file():
            return candidate
    return Path.home()/'.meat/ide/DevEco-Studio-26.0.0.821.app/Contents'
def resolve_ohpm(studio):
    if os.environ.get('OHPM'):
        return os.environ['OHPM']
    bundled=studio/'tools/ohpm/bin/ohpm'
    if bundled.is_file():
        return str(bundled)
    for name in ('ohpm',os.environ.get('OHPM_RS','ohpm-rs')):
        found=shutil.which(name)
        if found:
            return found
    raise SystemExit(f'ohpm not found (checked {bundled} and PATH); set OHPM or DEVECO_STUDIO_HOME')
def main():
    parser=argparse.ArgumentParser();parser.add_argument('--target')
    parser.add_argument('--signed',action='store_true',help='Require the HAP signed by the local Hvigor signing configuration')
    args=parser.parse_args()
    studio=resolve_studio()
    # Clean up any legacy locally-staged Ability source tree from older workspace builds.
    legacy_stage=ROOT/'examples/hap/ability'
    if legacy_stage.is_symlink():
        legacy_stage.unlink()
    elif legacy_stage.is_dir() and (legacy_stage/'.ability-go-staging').is_file():
        shutil.rmtree(legacy_stage)
    env=os.environ.copy()
    env.update(JAVA_HOME=str(studio/'jbr/Contents/Home'),DEVECO_SDK_HOME=str(studio/'sdk'))
    node_home=studio/'tools/node'
    if node_home.is_dir():
        env['NODE_HOME']=str(node_home)
        env['PATH']=str(node_home/'bin')+os.pathsep+env.get('PATH','')
    ohpm=resolve_ohpm(studio)
    p=run([ohpm,'install','--all'],env)
    if p.returncode:print(p.stdout[-12000:]);raise SystemExit(p.returncode)
    p=run([studio/'tools/hvigor/bin/hvigorw','assembleHap','--mode','module','-p','product=default','-p','module=entry@default','-p','buildMode=debug','--no-daemon'],env)
    log=ROOT/'build/logs/hap.log';log.parent.mkdir(parents=True,exist_ok=True);log.write_text(p.stdout)
    if p.returncode:print(p.stdout[-12000:]);raise SystemExit(p.returncode)
    hap=ROOT/'examples/hap/entry/build/default/outputs/default/entry-default-unsigned.hap'
    if args.signed:
        signed=hap.with_name('entry-default-signed.hap')
        if not signed.is_file():raise SystemExit('No signed HAP: configure local DevEco signing first')
        # Reject an old signed output after an unsigned build. Signing may add
        # entries, but every entry of the just-built package must be identical.
        with zipfile.ZipFile(hap) as plain, zipfile.ZipFile(signed) as ready:
            for entry in plain.namelist():
                if entry not in ready.namelist() or plain.read(entry)!=ready.read(entry):
                    raise SystemExit('Signed HAP does not match the newly built package: '+entry)
        hap=signed
    native={str(p.relative_to(ROOT/'examples/hap/entry/libs')):hashlib.sha256(p.read_bytes()).hexdigest() for p in (ROOT/'examples/hap/entry/libs').glob('*/libentry.so')}
    builds=[]
    for path in (ROOT/'build').glob('*/*/build.json'):
        record=json.loads(path.read_text())
        if record.get('librarySha256') in native.values():builds.append(record)
    entry_pkg=json.loads((ROOT/'examples/hap/entry/oh-package.json5').read_text())
    ability_deps={k:v for k,v in entry_pkg.get('dependencies',{}).items() if k.startswith('@ohos-rs/')}
    record={'hap':str(hap),'hapSha256':hashlib.sha256(hap.read_bytes()).hexdigest(),'nativeLibraries':native,'nativeBuilds':builds,'target':args.target,'sdk':str(studio),'abilityArkTS':{'source':'ohpm','dependencies':ability_deps}}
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
