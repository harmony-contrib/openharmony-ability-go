#!/usr/bin/env python3
"""Build one real Go application and the native N-API entry using the pinned port."""
import argparse
import hashlib
import json
import os
from pathlib import Path
import re
import shutil
import subprocess

ROOT=Path(__file__).resolve().parents[1]
ORIGINALS={'mygo-counter': ['mygo', 'examples/counter-native'], 'mygo-gallery': ['mygo', 'examples/gallery'], 'mygo-text-input': ['mygo', 'examples/text-input'], 'mygo-tabs': ['mygo', 'examples/tabs'], 'mygo-embed-webview': ['mygo', 'examples/embed-webview'], 'mygo-music': ['mygo', '.', 'mygo-music'], 'viva-hello': ['viva', 'examples/guides/hello'], 'viva-textfield': ['viva', 'examples/guides/textfield'], 'viva-input': ['viva', 'examples/guides/input'], 'viva-webview': ['viva', 'examples/guides/webview']}
def run(args,**kw):
    print('+ '+' '.join(map(str,args)),flush=True)
    subprocess.run(list(map(str,args)),check=True,**kw)
def sha(path):return hashlib.sha256(Path(path).read_bytes()).hexdigest()
def resolve_repo(name,env_key=None):
    if env_key and os.environ.get(env_key):
        return Path(os.environ[env_key]).resolve()
    for candidate in (ROOT.parent/name,ROOT.parents[1]/'southorange'/name,ROOT.parents[1]/'ohos-rs'/name):
        if candidate.is_dir():
            return candidate.resolve()
    return (ROOT.parent/name).resolve()
def resolve_ability_c(toolchain):
    if os.environ.get('ABILITY_C_ROOT'):
        ability=Path(os.environ['ABILITY_C_ROOT']).resolve()
        if not (ability/'ability/include/oh_ability.h').is_file():
            raise SystemExit(f'ABILITY_C_ROOT ({ability}) does not contain ability/include/oh_ability.h')
        return ability
    for candidate in (ROOT.parent/'openharmony-ability-c',ROOT.parents[1]/'southorange/openharmony-ability-c',ROOT.parents[1]/'ohos-rs/openharmony-ability-c'):
        if (candidate/'ability/include/oh_ability.h').is_file():
            return candidate.resolve()
    mod='github.com/harmony-contrib/openharmony-ability-c'
    env=os.environ.copy()
    env.update(GOROOT=str(toolchain),GOTOOLCHAIN='local',GOMODCACHE=os.environ.get('GOMODCACHE',str(Path.home()/'go/pkg/mod')))
    subprocess.run([str(toolchain/'bin/go'),'mod','download',mod],cwd=ROOT,env=env,stdout=subprocess.DEVNULL,stderr=subprocess.DEVNULL)
    p=subprocess.run([str(toolchain/'bin/go'),'list','-m','-f','{{.Dir}}',mod],cwd=ROOT,env=env,text=True,stdout=subprocess.PIPE,stderr=subprocess.PIPE)
    if p.returncode==0:
        ability=Path(p.stdout.strip())
        if (ability/'ability/include/oh_ability.h').is_file():
            return ability.resolve()
    raise SystemExit(f'openharmony-ability-c not found locally or in Go module cache ({p.stderr.strip()}); run `go mod download {mod}` or set ABILITY_C_ROOT')
def resolve_studio():
    if os.environ.get('DEVECO_STUDIO_HOME'):
        return Path(os.environ['DEVECO_STUDIO_HOME']).resolve()
    for candidate in (Path('/Applications/DevEco-Studio.app/Contents'),Path.home()/'.meat/ide/DevEco-Studio-26.0.0.821.app/Contents'):
        if (candidate/'sdk/default/openharmony/native').is_dir():
            return candidate
    return Path.home()/'.meat/ide/DevEco-Studio-26.0.0.821.app/Contents'
def main():
    parser=argparse.ArgumentParser()
    parser.add_argument('--example',default='mygo',choices=['mygo','viva',*ORIGINALS])
    parser.add_argument('--arch',default='arm64',choices=['arm64','amd64'])
    args=parser.parse_args()
    studio=resolve_studio()
    sdk=Path(os.environ.get('OHOS_NDK_HOME',str(studio/'sdk/default/openharmony/native'))).resolve()
    if (sdk/'native/build/cmake/ohos.toolchain.cmake').is_file(): sdk=sdk/'native'
    toolchain=Path(os.environ['OHOS_GO_ROOT']).resolve()
    ability=resolve_ability_c(toolchain)
    if not (toolchain/'BUILD-INFO.json').is_file():raise SystemExit('Use a packaged go-patch toolchain containing BUILD-INFO.json')
    identity=json.loads((toolchain/'BUILD-INFO.json').read_text())
    abi={'arm64':'arm64-v8a','amd64':'x86_64'}[args.arch]
    build=ROOT/'build'/args.example/abi
    build.mkdir(parents=True,exist_ok=True)
    # Overlay source is build output, not part of the root Go module. Tidy
    # examines all tags, so this boundary also excludes stale overlay imports.
    (ROOT/'build/go.mod').write_text('module example.invalid/ability-go-build-output\n\ngo 1.26\n')
    cmake=sdk/'build-tools/cmake/bin/cmake'
    configure=[cmake,'-S',ROOT/'native','-B',build/'native','-G','Ninja',
        '-DCMAKE_TOOLCHAIN_FILE='+str(sdk/'build/cmake/ohos.toolchain.cmake'),
        '-DCMAKE_MAKE_PROGRAM='+str(sdk/'build-tools/cmake/bin/ninja'),
        '-DOHOS_ARCH='+abi,'-DOHOS_PLATFORM=OHOS','-DOHOS_STL=c++_shared',
        '-DOHOS_COMPATIBLE_SDK_VERSION=20.0.0','-DABILITY_C_ROOT='+str(ability)]
    run(configure)
    run([cmake,'--build',build/'native','--target','oh_ability','--parallel'])
    env=os.environ.copy()
    env.update(GOROOT=str(toolchain),GOTOOLCHAIN='local',GOOS='openharmony',GOARCH=args.arch,CGO_ENABLED='1',
        OHOS_NDK_HOME=str(sdk),CC=str(toolchain/'ohos-scripts'/('cc-'+args.arch)),
        CXX=str(toolchain/'ohos-scripts'/('cxx-'+args.arch)),
        CGO_CFLAGS='-I'+str(ability/'ability/include')+' -I'+str(ability/'plugins/clipboard/include')+' -DOH_ABILITY_ENABLE_IME -DOH_ABILITY_ENABLE_DISPLAY -DOH_ABILITY_PLUGIN_NODE',
        GOCACHE=str(ROOT/'build/gocache'),GOMODCACHE=os.environ.get('GOMODCACHE',str(Path.home()/'go/pkg/mod')))
    for plugin in ['window','files','url','notification','system-state','app-control','contract','accessibility','autostart','deep-link','global-shortcut','menu','navigation','statusbar','webview','permission','process']:
        env['CGO_CFLAGS']+=' -I'+str(ability/'plugins'/plugin/'include')
    # cgo's cache does not track headers outside the package. Include their
    # content identity in its flags when the shared Ability ABI changes.
    header_hash=hashlib.sha256()
    for header in sorted([*(ability/'ability/include').glob('*.h'),*(ability/'plugins/clipboard/include').glob('*.h'),*ability.glob('plugins/*/include/*.h')]):
        header_hash.update(header.name.encode());header_hash.update(header.read_bytes())
    env['CGO_CFLAGS']+=' -DABILITY_GO_ABI_'+header_hash.hexdigest()+'=1'
    archive=build/'libgoapp.a'
    package='.'
    cwd=ROOT/'examples'/args.example if args.example in ('mygo','viva') else ROOT/'examples/mygo'
    extra=[]
    mygo_root=resolve_repo('mygo','MYGO_ROOT')
    viva_root=resolve_repo('viva','VIVA_ROOT')
    framework_roots={'mygo':mygo_root,'viva':viva_root}
    if args.example in ('mygo','viva') and os.environ.get(args.example.upper()+'_ROOT'):
        mod_path={'mygo':'github.com/egoist/mygo','viva':'github.com/vivaui/viva'}[args.example]
        modfile=build/'app.mod'
        mod=(cwd/'go.mod').read_text()
        replacement='replace '+mod_path+' => '+str(framework_roots[args.example])
        mod,n=re.subn(r'^replace\s+'+re.escape(mod_path)+r'\s+=>.*$',replacement,mod,count=1,flags=re.M)
        if n==0:mod+='\n'+replacement+'\n'
        modfile.write_text(mod)
        original_sum=cwd/'go.sum'
        if original_sum.exists():shutil.copy2(original_sum,build/'app.sum')
        extra=['-modfile='+str(modfile)]
    if args.example in ORIGINALS:
        spec=ORIGINALS[args.example]
        framework,subpackage=spec[0],spec[1]
        repo_name=spec[2] if len(spec)>2 else framework
        source=framework_roots[repo_name] if repo_name in framework_roots else resolve_repo(repo_name)
        if not source.is_dir():
            raise SystemExit(f'Source repository for {args.example} not found at {source}; set {framework.upper()}_ROOT or clone {repo_name}')
        cwd=source;package='.' if subpackage=='.' else './'+subpackage
        wiring=build/'ability_go_host.go'
        wiring.write_text("//go:build openharmony && cgo\n\npackage main\nimport adapter \"github.com/harmony-contrib/openharmony-ability-go/adapters/"+framework+"\"\nfunc init(){adapter.Register(\""+framework+"\",func()error{main();return nil})}\n")
        target_dir=source if subpackage=='.' else source/subpackage
        overlay=build/'overlay.json'
        overlay.write_text(json.dumps({'Replace':{str(target_dir/'ability_go_host.go'):str(wiring)}}))
        modfile=build/'app.mod'
        mod=(source/'go.mod').read_text()
        mod+='\nrequire (\n github.com/harmony-contrib/openharmony-ability-go v0.0.0\n github.com/harmony-contrib/openharmony-ability-go/adapters/'+framework+' v0.0.0\n)\n'
        mod+='\nreplace github.com/harmony-contrib/openharmony-ability-go => '+str(ROOT)+'\n'
        mod+='replace github.com/harmony-contrib/openharmony-ability-go/adapters/'+framework+' => '+str(ROOT/'adapters'/framework)+'\n'
        if repo_name!=framework:
            mod_path={'mygo':'github.com/egoist/mygo','viva':'github.com/vivaui/viva'}[framework]
            mod+='replace '+mod_path+' => '+str(framework_roots[framework])+'\n'
        modfile.write_text(mod)
        original_sum=source/'go.sum'
        if original_sum.exists():shutil.copy2(original_sum,build/'app.sum')
        extra=['-modfile='+str(modfile),'-overlay='+str(overlay)]
    run([toolchain/'bin/go','build','-mod=mod',*extra,'-tags=mygo_noinspector,mygo_host,viva_host','-trimpath','-buildmode=c-archive','-o',archive,package],cwd=cwd,env=env)
    run(configure+['-DABILITY_GO_ARCHIVE='+str(archive)])
    run([cmake,'--build',build/'native','--target','entry','--parallel'])
    library=build/'native/libentry.so'
    output=ROOT/'examples/hap/entry/libs'/abi/'libentry.so'
    output.parent.mkdir(parents=True,exist_ok=True);shutil.copy2(library,output)
    obsolete=output.parent/'libepoxy.so'
    if obsolete.exists():obsolete.unlink()
    def tree_identity(root):
        if not root.is_dir() or not (root/'.git').exists():
            return None
        files=subprocess.check_output(['git','-C',root,'ls-files','-z','--cached','--others','--exclude-standard'])
        digest=hashlib.sha256()
        for name in sorted(set(files.decode().split('\0'))-set([''])):
            path=root/name
            if not path.is_file():continue
            digest.update(name.encode());digest.update(b'\0');digest.update(path.read_bytes());digest.update(b'\0')
        revision=subprocess.run(['git','-C',root,'rev-parse','--verify','HEAD'],text=True,stdout=subprocess.PIPE,stderr=subprocess.PIPE)
        return {'revision':revision.stdout.strip() if revision.returncode==0 else None, 'sourceSha256':digest.hexdigest()}
    sources={name:tree_identity(root) for name,root in [('abilityGo',ROOT),('abilityC',ability),('viva',viva_root),('mygo',mygo_root)]}
    ability_rev=None
    ability_diff=None
    if (ability/'.git').exists():
        ability_rev=subprocess.check_output(['git','-C',ability,'rev-parse','HEAD'],text=True).strip()
        ability_diff=hashlib.sha256(subprocess.check_output(['git','-C',ability,'diff'])).hexdigest()
    record={'sources':sources,'example':args.example,'arch':args.arch,'go':subprocess.check_output([toolchain/'bin/go','version'],env=env,text=True).strip(),
        'toolchain':identity,'archiveSha256':sha(archive),'librarySha256':sha(library),'library':str(library),
        'abilityCPath':str(ability),'abilityCRevision':ability_rev,'abilityCDiffSha256':ability_diff}
    (build/'build.json').write_text(json.dumps(record,indent=2)+'\n')
    print(library)
if __name__=='__main__':main()
