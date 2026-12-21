"""Package a compiled UltronTracker.exe as a self-update release ZIP.
Usage: python package_release.py 2.1.0 path/to/UltronTracker.exe output.zip
Optional --url https://your-host/path/output.zip creates a .feed.json file.
"""
import argparse, hashlib, json, pathlib, re, zipfile
p=argparse.ArgumentParser(description=__doc__)
p.add_argument('version'); p.add_argument('exe',type=pathlib.Path); p.add_argument('output',type=pathlib.Path); p.add_argument('--url')
a=p.parse_args()
if not re.fullmatch(r'(0|[1-9][0-9]{0,5})\.(0|[1-9][0-9]{0,5})\.(0|[1-9][0-9]{0,5})',a.version):p.error('invalid version')
source=pathlib.Path(__file__).parent
if f'const appVersion = "{a.version}"' not in (source/'updater.go').read_text():p.error('version must match updater.go')
b=a.exe.read_bytes();manifest={'product':'UltronTracker','version':a.version,'sha256':hashlib.sha256(b).hexdigest()}
with zipfile.ZipFile(a.output,'w',zipfile.ZIP_DEFLATED) as z:
    z.writestr('release.json',json.dumps(manifest,indent=2)+'\n')
    z.writestr('UltronTracker.exe',b)
    z.write(source/'README.txt','README.txt')
if a.url:
    if not a.url.startswith('https://'):p.error('HTTPS required')
    feed=dict(manifest,sha256=hashlib.sha256(a.output.read_bytes()).hexdigest(),url=a.url)
    a.output.with_suffix('.feed.json').write_text(json.dumps(feed,indent=2)+'\n')
print(a.output)
