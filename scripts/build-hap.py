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
def main():
    parser=argparse.ArgumentParser();parser.add_argument('--target')
    parser.add_argument('--signed',action='store_true',help='Require the HAP signed by the local Hvigor signing configuration')
    args=parser.parse_args()
    studio=Path(os.environ.get('DEVECO_STUDIO_HOME',str(Path.home()/'.meat/ide/DevEco-Studio-26.0.0.821.app/Contents')))
    if os.environ.get('ABILITY_ARKTS_ROOT'):
        ability=Path(os.environ['ABILITY_ARKTS_ROOT']).resolve()
    else:
        for candidate in (ROOT.parent/'openharmony-ability',ROOT.parent/'openharmony-activity'):
            if (candidate/'native_ability/oh-package.json5').is_file():
                ability=candidate.resolve();break
        else:
            ability=(ROOT.parent/'openharmony-ability').resolve()
    if not (ability/'native_ability/oh-package.json5').is_file():raise SystemExit(f'ABILITY_ARKTS_ROOT must point to the Ability ArkTS repository (checked {ability})')
    # Hvigor rejects a module reached through a symlink. Stage a source snapshot;
    # generated BuildProfile/build files then cannot modify the source checkout.
    stage=ROOT/'examples/hap/ability'
    marker=stage/'.ability-go-staging'
    if stage.is_symlink():stage.unlink()
    if stage.exists():
        if not marker.is_file():raise SystemExit('Refusing to replace unmanaged examples/hap/ability')
    stage.mkdir(exist_ok=True);marker.write_text(str(ability)+'\n')
    ignore=shutil.ignore_patterns('build','oh_modules','node_modules','.hvigor','.git','BuildProfile.ets','oh-package-lock.json5')
    inventory=stage/'.ability-go-source-files.json'
    previous=set(json.loads(inventory.read_text())) if inventory.is_file() else set()
    copied=set()
    def copy_source(src,dst):
        target=Path(dst);copied.add(str(target.relative_to(stage)))
        if not target.is_file() or Path(src).read_bytes()!=target.read_bytes():shutil.copy2(src,dst)
        return dst
    for name in ('native_ability','plugins'):
        shutil.copytree(ability/name,stage/name,ignore=ignore,dirs_exist_ok=True,copy_function=copy_source)
    for name in previous-copied:
        path=stage/name
        if path.is_file():path.unlink()
    inventory.write_text(json.dumps(sorted(copied))+'\n')
    source=hashlib.sha256()
    for name in sorted(copied):
        source.update(name.encode()+b'\0'+(stage/name).read_bytes()+b'\0')
    env=os.environ.copy();env.update(JAVA_HOME=str(studio/'jbr/Contents/Home'),DEVECO_SDK_HOME=str(studio/'sdk'))
    # Ability packages use workspace: dependencies, resolved by ohpm-rs.
    p=run([os.environ.get('OHPM_RS','ohpm-rs'),'install','--all'],env)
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
    record={'hap':str(hap),'hapSha256':hashlib.sha256(hap.read_bytes()).hexdigest(),'nativeLibraries':native,'nativeBuilds':builds,'target':args.target,'sdk':str(studio),'abilityArkTS':{'path':str(ability),'commit':subprocess.check_output(['git','-C',str(ability),'rev-parse','HEAD'],text=True).strip(),'dirty':bool(subprocess.check_output(['git','-C',str(ability),'status','--porcelain'],text=True).strip())}}
    record['abilityArkTS']['sourceSha256']=source.hexdigest()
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
