// Regenerate the two public text files from the verified module cache, never from a web API.
import {spawnSync} from 'node:child_process';
import {existsSync, readFileSync, readdirSync, writeFileSync} from 'node:fs';
import {join} from 'node:path';
import {fileURLToPath} from 'node:url';

const root = fileURLToPath(new URL('../', import.meta.url));
const mod = join(root, 'lectivane-native');
const assets = join(mod, 'public/assets');
const read = file => readFileSync(file, 'utf8').replaceAll('\r\n','\n');
const local = join(root,'.tmp','go-proto');
const candidate = join(local,'go','bin',process.platform==='win32'?'go.exe':'go');
const env = {...process.env, GOENV:'off', GOWORK:'off', GOFLAGS:'', GOPROXY:'off', GOTOOLCHAIN:'local', GOTELEMETRY:'off'};
const bundled = existsSync(candidate);
if (bundled) Object.assign(env,{GOROOT:join(local,'go'),GOPATH:join(local,'modules'),GOCACHE:join(local,'cache'),GOMODCACHE:join(local,'modules','pkg','mod')});
function go(...args) {
  const result = spawnSync(bundled ? candidate : 'go',args,{cwd:mod,env,encoding:'utf8',windowsHide:true});
  if (result.status !== 0) throw new Error('Go '+args[0]+' failed. Verify the Go installation and run go mod download in lectivane-native.');
  return result.stdout.trim();
}
go('mod','verify');
const {GOROOT,GOMODCACHE} = JSON.parse(go('env','-json','GOROOT','GOMODCACHE'));
const {Require, Replace} = JSON.parse(go('mod','edit','-json'));
if (Replace?.length) throw new Error('Review replacement modules before generating notices.');
const sections = [];
function append(name, file) {
  sections.push('='.repeat(72)+'\n'+name+'\n'+'='.repeat(72)+'\n\n'+read(file).trimEnd());
}
for (const file of ['THIRD_PARTY_NOTICES.md','TRADEMARKS.md','docs/logos.md','LICENSES/CC-BY-SA-4.0.txt']) {
  append(file,join(root,file));
}
for (const file of ['dm-sans-OFL.txt','lora-OFL.txt','lucide-LICENSE.txt','jellyfin-LICENSE.txt','reader/pdf.LICENSE.txt','reader/zip.LICENSE.txt']) {
  append('public/assets/'+file,join(assets,file));
}
function notices(label, dir) {
  const files = readdirSync(dir).filter(name=>/^(?:license|licence|notice|copyright|copying|patents)(?:[.-].+)?$/i.test(name)).sort();
  if (!files.some(f=>/^licen[cs]e(?:\.(?:md|txt))?$/i.test(f))) throw new Error('License required for '+label);
  for (const file of files) append(label+' / '+file,join(dir,file));
}
notices('Go',GOROOT);
for (const entry of Require) {
  const id = entry.Path+'@'+entry.Version;
  notices(id,join(GOMODCACHE,id.replace(/[A-Z]/g,c=>'!'+c.toLowerCase())));
}
const outputs = {'agpl-3.0.txt':read(join(root,'LICENSE')),'notices.txt':sections.join('\n\n')+'\n'};
for (const [file,body] of Object.entries(outputs)) {
  const path = join(assets,file);
  if (process.argv.includes('--check')) {
    if (read(path) !== body) throw new Error('Outdated '+file+'. Run node scripts/licences.mjs');
  } else writeFileSync(path,body);
}
console.log('AGPL-3.0-only · '+Require.length+' Go modules · '+sections.length+' notices');
