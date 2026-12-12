// Run with Node 22+ and Chrome on macOS. Use a disposable library and profile.
import {execFileSync, spawn} from 'node:child_process';
import {cpSync, mkdtempSync, readdirSync, rmSync, writeFileSync, mkdirSync} from 'node:fs';
import {tmpdir} from 'node:os';
import {join} from 'node:path';
import {setTimeout as delay} from 'node:timers/promises';
import {createServer} from 'node:net';

const dir = process.argv[2];
const scratch = mkdtempSync(join(tmpdir(), 'lens-perf-'));
const repo = join(scratch, 'library');
const children = [];
function launch(bin, args, stdio) {
  const child = spawn(bin, args, {stdio, detached:true});
  children.push(child);
  return child;
}
function cleanup() {
  for (const child of children) {
    if (!child.pid) continue;
    try { process.kill(-child.pid, 'SIGKILL'); } catch (err) { if (err.code !== 'ESRCH') throw err; }
  }
  rmSync(scratch,{recursive:true,force:true,maxRetries:3});
}
process.once('exit', cleanup);
for (const sig of ['SIGTERM','SIGINT']) process.once(sig,()=>process.exit(1));
const deadline = setTimeout(()=>{console.error('browser run timed out');process.exit(1)},120000);
deadline.unref();

cpSync(join(dir,'corpus'), repo,{recursive:true});
const files = readdirSync(repo);
execFileSync('git',['init','-q',repo]);
execFileSync('git',['-C',repo,'add','--',...files]);
execFileSync('git',['-C',repo,'-c','user.name=Lens','-c','user.email=lens@localhost','-c','commit.gpgsign=false','commit','-qm','Corpus']);
const port = createServer();
await new Promise((ok,fail)=>port.once('error',fail).listen(8081,'127.0.0.1',ok));
await new Promise(ok=>port.close(ok));
const server = launch(join(dir,'library'),['-repo',repo,'-assets',join(dir,'web')],'ignore');
const url = 'http://127.0.0.1:8081/library/';
for (let i=0;i<100;i++) {
  if (server.exitCode!==null) throw Error('fixture library exited');
  if (await fetch(url).then(r=>r.ok).catch(()=>false)) break;
  await delay(50);
}

const chrome = launch(process.env.CHROME || '/Applications/Google Chrome.app/Contents/MacOS/Google Chrome',
  ['--headless=new','--disable-background-timer-throttling','--disable-renderer-backgrounding','--remote-debugging-pipe','--no-first-run',
   '--user-data-dir='+join(scratch,'profile'),'--window-size=1200,800','about:blank'],
  ['ignore','ignore','ignore','pipe','pipe']);
let sequence=0, pending=new Map(), buffer='';
chrome.once('error', err=>{console.error(err.message);process.exit(1)});
chrome.stdio[4].setEncoding('utf8').on('data',chunk=>{
  buffer+=chunk;
  let end;
  while ((end=buffer.indexOf('\0'))>=0) {
    const msg=JSON.parse(buffer.slice(0,end));
    buffer=buffer.slice(end+1);
    const request=pending.get(msg.id);
    if (!request) continue;
    pending.delete(msg.id);
    if (msg.error) request.reject(Error(msg.error.message)); else request.resolve(msg.result);
  }
});
function call(method,params={},sessionId) {
  const id=++sequence;
  return new Promise((resolve,reject)=>{
    pending.set(id,{resolve,reject});
    chrome.stdio[3].write(JSON.stringify({id,method,params,sessionId})+'\0');
  });
}
const {targetId}=await call('Target.createTarget',{url});
const {sessionId}=await call('Target.attachToTarget',{targetId,flatten:true});
async function evaluate(expression) {
  const r=await call('Runtime.evaluate',{expression,awaitPromise:true,returnByValue:true},sessionId);
  if (r.exceptionDetails) throw Error(r.exceptionDetails.exception?.description || r.exceptionDetails.text);
  return r.result.value;
}
for(let i=0;i<300 && !await evaluate("typeof lensPerfAction==='function' && typeof activePath==='function'");i++) await delay(100);
await evaluate(`window.perfFrame=()=>new Promise(requestAnimationFrame);
window.perfOpen=async name=>{
  if(!lensPerfAction('open',name)) throw Error('open rejected');
  for(let i=0;activePath()!==name;i++){if(i===300)throw Error('open timed out '+name);await perfFrame()}
};
window.perfMenu=title=>{if(!menuItems().some(x=>x.title===title && x.enabled))throw Error(title+' disabled');invokeMenu('View',title)}`);
const actions=[
  ['open-prose',"await perfOpen('prose.md')"], ['scroll',"check('scroll')"],['zoom',"perfMenu('Zoom In')"],
  ['resize',null],['raw',"perfMenu('Raw')"],['type',"check('type')"],['open-diagrams',"await perfOpen('diagrams.md')"],
  ['split-right',"perfMenu('Split Right')"],['third-pane',"perfMenu('Split Down')"],['pane-resize',"check('pane-resize')"],
  ['reload',"check('reload')"],['open-images',"await perfOpen('images.md')"],
  ['multi-tab',"for (const file of ['table.md','report.md','diagrams-2.md','images-2.md']) await perfOpen(file)"],
  ['tab-switch',"check('tab-switch')"]
];
console.log('scenario,wall_ms,layout_ms,draw_ms,alloc_bytes,allocs,heap_bytes,renderer_rss_bytes,longest_frame_ms');
for(const [name,action] of actions){
  await evaluate(`(async()=>{window.perfLast=await perfFrame();window.perfGaps=[];window.perfTracking=true;requestAnimationFrame(function sample(t){if(!perfTracking)return;perfGaps.push(t-perfLast);perfLast=t;requestAnimationFrame(sample)})})()`);
  const before=await evaluate('({...lensPerfStats(),t:performance.now()})');
  if(action===null) await call('Emulation.setDeviceMetricsOverride',{width:1080,height:760,deviceScaleFactor:1,mobile:false},sessionId);
  else await evaluate(`(async()=>{const check=k=>{if(!lensPerfAction(k))throw Error(k+' rejected')};${action}})()`);
  const after=await evaluate('(async()=>{await perfFrame();await perfFrame();perfTracking=false;return {...lensPerfStats(),t:performance.now(),frame:Math.max(...perfGaps)}})()');
  const {processInfo}=await call('SystemInfo.getProcessInfo');
  const pids=processInfo.filter(p=>p.type==='renderer').map(p=>p.id);
  const rss=execFileSync('ps',['-o','rss=','-p',pids.join(',')],{encoding:'utf8'}).trim().split(/\s+/).reduce((sum,n)=>sum+1024*Number(n),0);
  console.log([name,(after.t-before.t).toFixed(2),(after.layout-before.layout).toFixed(2),(after.draw-before.draw).toFixed(2),
    after.alloc-before.alloc,after.allocs-before.allocs,after.heap,rss,after.frame.toFixed(2)].join(','));
  if(process.env.LENS_PERF_CAPTURE && ['type','split-right','open-images'].includes(name)){
    const {data}=await call('Page.captureScreenshot',{format:'png'},sessionId);
    mkdirSync(join(dir,'checks'),{recursive:true});
    writeFileSync(join(dir,'checks','browser-'+name+'.png'),Buffer.from(data,'base64'));
  }

}
// A standalone image opens asynchronously. Stop after Canvas2D receives the
// first decoded pixel buffer. The transfer is CPU submission time.
await evaluate(`window.perfTransfers=[];
const perfPut=OffscreenCanvasRenderingContext2D.prototype.putImageData;
OffscreenCanvasRenderingContext2D.prototype.putImageData=function(data,...args){
  const t=performance.now();
  const result=perfPut.call(this,data,...args);
  perfTransfers.push({bytes:data.data.byteLength,ms:performance.now()-t});
  return result;
}`);
for(const ext of ['png','jpg']){
  const result=await evaluate(`(async()=>{
    perfTransfers.length=0;
    const start=performance.now();
    await perfOpen('survey.${ext}');
    for(let i=0;!perfTransfers.length;i++){if(i===300)throw Error('image failed to paint');await perfFrame()}
    return {wall:performance.now()-start,...perfTransfers[0]};
  })()`);
  console.log(`standalone-${ext} ${result.wall.toFixed(2)} ms to pixels, ${result.bytes} submitted bytes in ${result.ms.toFixed(2)} ms`);
  if(process.env.LENS_PERF_CAPTURE){
    const {data}=await call('Page.captureScreenshot',{format:'png'},sessionId);
    writeFileSync(join(dir,'checks','browser-'+ext+'.png'),Buffer.from(data,'base64'));
  }
}
// Measure the same server response that the browser downloads or previews.
for (const format of ['pdf','docx']) {
  const result=await evaluate(`(async()=>{
    const start=performance.now();
    const response=await fetch('/api/report/export?report=assay&output=default.${format}',{method:'POST'});
    if(response.status===503)return {skip:await response.text()};
    if (!response.ok) throw Error('report HTTP '+response.status+': '+await response.text());
    const bytes=new Uint8Array(await response.arrayBuffer());
    const signature=String.fromCharCode(...bytes.slice(0,4));
    if (!signature.startsWith('${format==='pdf'?'%PDF':'PK'}')) throw Error('incorrect export format');
    return {ms:performance.now()-start,bytes:bytes.length};
  })()`);
  if(result.skip) console.log(`export-${format} skipped: ${result.skip.trim()}`);
  else console.log(`export-${format} ${result.ms.toFixed(2)} ms, ${result.bytes} bytes`);
}
await call('Browser.close');
server.kill('SIGTERM');
function hasWorkers() {
  const groups = new Set(execFileSync('ps',['-axo','pgid='],{encoding:'utf8'}).trim().split(/\s+/).map(Number));
  return children.some(child => groups.has(child.pid));
}
for(let i=0;i<100 && hasWorkers();i++) await delay(25);
if(hasWorkers()) throw Error('a browser or library worker survived shutdown');
children.length=0;
process.exit(0);
