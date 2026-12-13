const $=id=>document.getElementById(id);let initialized=false,busy=false,revision=0,wasPending=false;
let readOnly=null;
const restartDialog=$('restart-dialog');
$('restart-open').onclick=()=>restartDialog.showModal();
$('restart-cancel').onclick=()=>restartDialog.close();
restartDialog.onclose=()=>{
 $('restart-form').reset();
 $('restart-error').textContent='';
};
$('restart-form').onsubmit=async event=>{
 event.preventDefault();
 const submit=event.currentTarget.querySelector('button');
 if(submit.disabled)return;
 submit.disabled=true;
 try{
  await api('restart-stopped',{password:$('restart-password').value,confirm:$('restart-word').value});
  restartDialog.close();
  $('restart-open').disabled=true;
  $('restart-status').textContent='Restart requested. Reconnecting automatically…';
 }catch(error){
  $('restart-password').value='';
  $('restart-error').textContent=error.message;
 }finally{submit.disabled=false}
};
function updateAccess(s){
 const stopped=!!s.read_only;
 $('restart-panel').hidden=!s.halted;
 $('restart-open').disabled=!!s.restart_queued||!!s.pending;
 $('restart-status').textContent=s.restart_queued?'Restart requested. Reconnecting automatically…':'';
 if(!s.halted&&restartDialog.open)restartDialog.close();
 if(stopped){
  for(let i=0;i<2;i++){
   const rpm=s.fan_rpm?.[i];
   $('rpm-'+i).textContent=Number.isFinite(rpm)?rpm+' RPM':'—';
  }
  $('saved-clock').textContent=s.approved.clock+' MHz';
  $('saved-voltage').textContent=(s.approved.millivolts/1000).toFixed(3)+' V';
  $('saved-version').textContent=s.version||'—';
  $('stop-time').textContent=s.stop_at?new Date(s.stop_at).toLocaleString():'—';
 }
 if(readOnly===stopped)return;
 readOnly=stopped;
 document.querySelector('nav').hidden=stopped;
 $('unlock').hidden=stopped;
 $('stop-panel').hidden=!stopped;
 if(stopped){
   $('login').close();
   $('feedback').hidden=true;
 }
 window.dispatchEvent(new Event('miner-access'));
}
function fanRange(){
 const slider=$('fan');
 slider.min=$('mode').value==='curve'?40:80;
 slider.value=Math.max(+slider.min,+slider.value);
 slider.oninput();
}
$('mode').onchange=fanRange;

document.documentElement.dataset.theme=localStorage.getItem('theme')||(matchMedia('(prefers-color-scheme:dark)').matches?'dark':'light');

$('theme').onclick=()=>{let t=document.documentElement.dataset.theme==='dark'?'light':'dark';document.documentElement.dataset.theme=t;localStorage.setItem('theme',t)};



$('unlock').onclick=()=>$('login').showModal();$('cancel').onclick=()=>$('login').close();$('fan').oninput=()=>$('fan-value').textContent=$('fan').value+'%';

async function api(path,data){let r=await fetch(`http://${location.hostname}:8088/api/`+path,{signal:AbortSignal.timeout(16000),credentials:'include',method:data===undefined?'GET':'POST',headers:{'Content-Type':'application/json'},body:data===undefined?undefined:JSON.stringify(data)});let v=await r.json();if(!r.ok){if(r.status===401&&path!=='restart-stopped')$('unlock').textContent='Unlock controls';const error=Error(v.error||'Request failed');error.status=r.status;throw error}if(!['status','history','logout','pool-status','restart-stopped'].includes(path))$('unlock').textContent='Controls unlocked';return v}

async function action(fn){if(busy)return;busy=true;
 const active=document.activeElement;
 if(active?.tagName==='BUTTON')active.setAttribute('aria-busy','true');
 $('feedback').hidden=true;try{await fn();await refresh()}catch(e){$('feedback').textContent=e.message;$('feedback').hidden=false}finally{busy=false;active?.removeAttribute('aria-busy')}}

$('login-form').onsubmit=e=>{e.preventDefault();action(async()=>{await api('login',{password:$('password').value});$('password').value='';$('login').close();$('unlock').textContent='Controls unlocked';if(typeof loadPage==='function')await loadPage()})};

$('tuning').onsubmit=e=>{e.preventDefault();action(()=>api('trial',{clock:Number($('clock').value),millivolts:Number($('voltage').value),fan:Number($('fan').value),mode:$('mode').value}))};

$('confirm').onclick=()=>action(()=>api('confirm',{}));$('revert').onclick=()=>action(()=>api('revert',{}));$('switch').onclick=()=>action(()=>api('algorithm',{id:Number($('algo').value)}));

$('resume').onclick=()=>action(()=>api('resume',{}));

async function refresh(){const request=++revision;try{const s=await api('status'),d=s.stale||s.halted?{}:(s.device||{});if(request!==revision)return;
 updateAccess(s);
 document.body.dataset.state=s.halted?'stopped':s.pending?'trial':'normal';
 $('notice').textContent=s.read_only?s.message:(s.stale&&!s.halted?'Telemetry is updating. ':'')+s.message;

 $('resume').hidden=!s.halted||s.read_only;
 $('unlock').disabled=!!s.read_only;
 $('switch').disabled=!!(s.pending||s.halted);
 for(const field of $('tuning').elements)field.disabled=!!(s.pending||s.halted||s.stale||!s.device);
 $('connection').textContent=s.halted?'Stopped':s.stale?'Stale':s.pending?'Trial':d.hashrate>0?'Mining':'Connected';
 $('actual-clock').textContent=d.clock?d.clock+' MHz':'—';
 $('actual-voltage').textContent=d.voltage?Number(d.voltage).toFixed(3)+' V':'—';
 $('actual-algo').textContent=s.read_only?'—':s.algorithm===1?'Blake2b':s.algorithm===0?'Blake2s':'—';
 $('actual-rpm').textContent=d.fanspeed||'—';
 $('actual-duty').textContent=d.fan_duty?d.fan_duty+'%':'—';
 $('actual-mode').textContent=s.approved?.mode==='curve'?'Temperature curve':s.approved?.mode==='fixed'?'Fixed':'—';
 $('live-tuning').textContent=d.clock?`Running: ${d.clock} MHz · ${d.voltage} V`:'Waiting for live ASIC settings';

 $('hash').textContent=d.hashrate==null||d.av_hashrate==null?'—':`${(d.hashrate/1000).toFixed(1)} / ${(d.av_hashrate/1000).toFixed(1)}`;$('temp').textContent=(d.temp||'—')+(d.peak_temp?` · peak ${d.peak_temp}°C`:'');$('shares').textContent=`${d.accepted??'—'} / ${d.rejected??'—'}`;$('errors').textContent=d.nonces>0&&d.hwerrors!=null?`${(100*d.hwerrors/d.nonces).toFixed(3)}%`:'—';$('error-count').textContent=d.nonces>0&&d.hwerrors!=null?`${d.hwerrors} invalid / ${d.nonces.toLocaleString()} nonces`:'Waiting for nonce counters';$('fans').textContent='Fans: '+(d.fanspeed||'waiting for telemetry');

 $('trial').hidden=!s.pending;
 $('confirm').disabled=!!s.trial_wait||!!s.stale;
 $('progress').value=600-s.seconds_left;
 $('countdown').textContent=Math.floor(s.seconds_left/60)+'m '+s.seconds_left%60+'s left · '+(s.trial_wait||'Ready to keep');
 if(wasPending&&!s.pending)initialized=false;
 wasPending=!!s.pending;
 if((!initialized||s.pending)&&s.approved){const plan=s.pending?.candidate||s.approved;
 $('clock').value=plan.clock;$('voltage').value=plan.millivolts;$('fan').value=plan.fan;$('mode').value=plan.mode;fanRange();if(s.algorithm!=null)$('algo').value=s.algorithm;initialized=true}

 }catch(e){if(request!==revision)return;
 $('connection').textContent='Offline';
 $('restart-open').disabled=true;
 document.body.dataset.state='stopped';
 for(const id of ['rpm-0','rpm-1','hash','temp','shares','errors','actual-clock','actual-voltage','actual-rpm','actual-duty','error-count','fans','live-tuning'])$(id).textContent='—';
 $('confirm').disabled=true;
 $('tuning').querySelector('button').disabled=true;
 $('notice').textContent=readOnly?'Connection lost. Fan readings are unavailable.':'Miner disconnected. Pending trials revert on the device automatically.'}}

let series=[];
function drawHistory(){
 const data=series.slice(-Number($('range').value));
 const values=data.filter(v=>Number.isFinite(v)&&v>=0);
 const top=Math.max(1,...values);
 const message=$('chart-message');
 message.hidden=values.length>=2;
 message.textContent='Waiting for history…';
 $('range-start').textContent=values.length?data.length+' samples':'';
 $('range-high').textContent=values.length?'Peak '+(top/1000).toFixed(1)+' GH/s':'';
 $('range-end').textContent=values.length?'Latest':'';
 let path='',area='',segment='',start,end;
 function flush(){
   if(segment){path+=segment;area+=segment+' L'+end+' 179 L'+start+' 179 Z';segment=''}
 }
 data.forEach((v,i)=>{
   if(!Number.isFinite(v)||v<0){flush();return}
   end=1000*i/Math.max(1,data.length-1);
   if(!segment)start=end;
   segment+=(segment?' L':'M')+end+' '+(178-v/top*165);
 });
 flush();
 $('chart').innerHTML=`<defs><linearGradient id="shade" x2="0" y2="1"><stop stop-color="#ff6426" stop-opacity=".32"/><stop offset="1" stop-color="#ff6426" stop-opacity=".02"/></linearGradient></defs><path d="${area}" fill="url(#shade)"/><path d="${path}" fill="none" stroke="#ff6426" stroke-width="2.5" vector-effect="non-scaling-stroke"/>`;
}
$('range').onchange=drawHistory;
async function history(){
 if(readOnly!==false)return;
 try{
  const raw=await api('history');
  series=Array.isArray(raw)?raw.slice(-288).map(v=>typeof v==='string'&&v.trim()?Number(v):v):[];
  drawHistory();
 }catch(e){
  series=[];drawHistory();
  $('chart-message').textContent='History unavailable';
 }
}

async function poll(fn,ms){
 await fn();
 setTimeout(()=>poll(fn,ms),ms);
}
window.addEventListener('DOMContentLoaded',async()=>{
 await refresh();
 setTimeout(()=>poll(refresh,3000),3000);
 poll(history,15000);
});

