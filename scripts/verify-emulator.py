#!/usr/bin/env python3
"""Verify an installed example HAP on an emulator or device via uitest."""
import argparse
import json
from pathlib import Path
import re
import subprocess
import time

ROOT = Path(__file__).resolve().parents[1]


def main():
    p = argparse.ArgumentParser()
    p.add_argument('--target', required=True)
    p.add_argument('--bundle', default='dev.ability.go.examples')
    p.add_argument('--restart', action='store_true')
    p.add_argument('--click', type=float, nargs=2)
    p.add_argument('--scroll', type=float, nargs=2, metavar=('X', 'Y'))
    p.add_argument('--resize', action='store_true')
    p.add_argument('--background', action='store_true')
    p.add_argument('--close', action='store_true')
    p.add_argument('--name', default='emulator')
    args = p.parse_args()

    out = ROOT / 'evidence/local' / args.name
    out.mkdir(parents=True, exist_ok=True)

    def hdc(*a):
        run = subprocess.run(
            ['hdc', '-t', args.target, *map(str, a)],
            text=True, stdout=subprocess.PIPE, stderr=subprocess.STDOUT, timeout=30,
        )
        if run.returncode:
            raise RuntimeError(run.stdout)
        return run.stdout

    def nodes(n):
        yield n.get('attributes', {})
        for child in n.get('children', []):
            yield from nodes(child)

    def layout():
        remote = '/data/local/tmp/ability-go-layout.json'
        hdc('shell', 'uitest', 'dumpLayout', '-p', remote)
        path = out / 'layout.json'
        hdc('file', 'recv', remote, path)
        tree = json.loads(path.read_text())
        own = next(
            (n for n in tree.get('children', []) if n.get('attributes', {}).get('bundleName') == args.bundle),
            None,
        )
        return list(nodes(own)) if own is not None else []

    def node(items, key):
        found = [n for n in items if n.get('id') == key and n.get('visible') == 'true']
        if not found:
            raise RuntimeError('No visible UI node: ' + key)
        return found[0]

    def rect(n):
        v = list(map(int, re.findall(r'-?\d+', n['bounds'])))
        if len(v) != 4:
            raise RuntimeError('Unexpected bounds ' + n['bounds'])
        return v

    def click_node(key):
        a, b, c, d = rect(node(layout(), key))
        hdc('shell', 'uitest', 'uiInput', 'click', (a + c) // 2, (b + d) // 2)

    def wait_surface():
        for attempt in range(40):
            try:
                b = rect(node(layout(), 'native-surface'))
                if b[2] > b[0] and b[3] > b[1]:
                    return b
            except RuntimeError:
                if attempt == 39:
                    raise
            time.sleep(0.15)
        raise RuntimeError('Native surface did not become visible')

    def snapshot(label):
        name = f'{args.name}-{label}.jpeg'
        remote = '/data/local/tmp/' + name
        result = hdc('shell', 'snapshot_display', '-f', remote)
        if 'success: snapshot' not in result:
            raise RuntimeError(result)
        hdc('file', 'recv', remote, out / name)

    if args.restart:
        subprocess.run(['hdc', '-t', args.target, 'shell', 'aa', 'force-stop', args.bundle], stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL)
        hdc('shell', 'aa', 'start', '-b', args.bundle, '-a', 'EntryAbility')

    bounds = wait_surface()
    time.sleep(0.6)
    pid = hdc('shell', 'pidof', args.bundle).strip()
    if not pid:
        raise RuntimeError('App process is not running')

    evidence = {'target': args.target, 'bundle': args.bundle, 'pid': pid, 'initialBounds': bounds}
    manifest = ROOT / 'build/last-hap.json'
    if manifest.is_file():
        evidence['artifact'] = json.loads(manifest.read_text())
    snapshot('initial')

    if args.click:
        a, b, c, d = wait_surface()
        x, y = args.click
        if not 0 <= x <= 1 or not 0 <= y <= 1:
            raise RuntimeError('Click fractions must lie in the surface')
        hdc('shell', 'uitest', 'uiInput', 'click', round(a + (c - a) * x), round(b + (d - b) * y))
        time.sleep(0.4)
        snapshot('clicked')

    if args.scroll:
        a, b, c, d = wait_surface()
        x, y = args.scroll
        px, py = round(a + (c - a) * x), round(b + (d - b) * y)
        hdc('shell', 'uitest', 'uiInput', 'click', px, py)
        hdc('shell', 'uinput', '-M', '--trace', px - 1, py, px, py, 100)
        hdc('shell', 'uinput', '-M', '-s', 5)
        time.sleep(0.4)
        snapshot('scrolled')

    if args.resize:
        before = wait_surface()
        click_node('EnhanceMaximizeBtn')
        time.sleep(0.6)
        after = wait_surface()
        if (before[2] - before[0], before[3] - before[1]) == (after[2] - after[0], after[3] - after[1]):
            raise RuntimeError('Native surface did not resize')
        evidence['resizeBounds'] = {'before': before, 'after': after}
        snapshot('resized')
        click_node('EnhanceMaximizeBtn')
        time.sleep(0.6)
        evidence['restoredBounds'] = wait_surface()
        snapshot('restored')

    if args.background:
        click_node('EnhanceMinimizeBtn')
        for _ in range(30):
            state = hdc('shell', 'aa', 'dump', '-l')
            own = re.search(rf'bundle name \[{re.escape(args.bundle)}\].*?state #([A-Z_]+)', state, re.S)
            if own is None or own[1] not in ('FOREGROUND', 'FOREGROUNDING'):
                break
            time.sleep(0.1)
        else:
            raise RuntimeError('Ability did not leave foreground')
        hdc('shell', 'aa', 'start', '-b', args.bundle, '-a', 'EntryAbility')
        time.sleep(0.6)
        evidence['resumedBounds'] = wait_surface()
        snapshot('resumed')

    if args.close:
        if any(n.get('id') == 'EnhanceCloseBtn' and n.get('visible') == 'true' for n in layout()):
            click_node('EnhanceCloseBtn')
            evidence['closeInput'] = 'system window close button'
        else:
            hdc('shell', 'uitest', 'uiInput', 'keyEvent', 'Back')
            evidence['closeInput'] = 'system back key'
        for _ in range(30):
            state = hdc('shell', 'aa', 'dump', '-l')
            if args.bundle not in state:
                break
            time.sleep(0.1)
        else:
            raise RuntimeError('Native framework did not close its Ability')

    if not args.close:
        final_pid = hdc('shell', 'pidof', args.bundle).strip()
        if final_pid != pid:
            raise RuntimeError(f'App process restarted or died: {pid} -> {final_pid}')

    evidence['result'] = 'PASS'
    (out / 'verification.json').write_text(json.dumps(evidence, indent=2, ensure_ascii=False) + '\n')
    print(json.dumps(evidence, ensure_ascii=False, indent=2))


if __name__ == '__main__':
    main()
