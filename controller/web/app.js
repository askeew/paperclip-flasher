const $=id=>document.getElementById(id);let initialized=false,busy=false,revision=0;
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
let savedPlan, editBase, ready=false, saving=false, saveMessage='';
for (const [id,min,max,unit] of [['clock',500,800,'MHz'],['voltage',400,430,'mV']]) {
 for(let value=min;value<=max;value+=5) $(id).add(new Option(value+' '+unit,value));
}
const tuningFields=['clock','voltage','mode','fan'];
const stepButtons=document.querySelectorAll('#tuning [data-step]');
function selection(){
 return {clock:+$('clock').value,millivolts:+$('voltage').value,mode:$('mode').value,fan:+$('fan').value};
}
function samePlan(a,b){
 return a&&b&&a.clock===b.clock&&a.millivolts===b.millivolts&&a.mode===b.mode&&a.fan===b.fan;
}
function setSelection(plan){
 editBase=plan;
 $('clock').value=plan.clock;
 $('voltage').value=plan.millivolts;
 $('mode').value=plan.mode;
 $('fan').min=plan.mode==='curve'?40:80;
 $('fan').value=plan.fan;
}
function renderControls(){
 const curve=$('mode').value==='curve';
 $('fan').min=curve?40:80;
 $('fan-label').textContent=curve?'Minimum fan speed':'Fan speed';
 $('fan-value').textContent=$('fan').value+'%';
 $('fan-hint').textContent=curve?'40–100%. Speed rises from the minimum at 60°C to full at 80°C using the hotter sensor.':'80–100%. Fans run at full speed during startup.';
 const dirty=!!savedPlan&&!samePlan(selection(),savedPlan);
 const conflict=dirty&&!samePlan(savedPlan,editBase);
 for(const id of tuningFields)$(id).disabled=saving||!savedPlan;
 for(const button of stepButtons){
  const field=button.parentNode.querySelector('select');
  const index=field.selectedIndex+Number(button.dataset.step);
  button.disabled=field.disabled||index<0||index>=field.length;
 }
 $('reset-tuning').disabled=saving||!dirty;
 $('save-tuning').disabled=saving||!ready||!dirty||conflict;
 $('save-state').dataset.dirty=String(dirty);
 $('save-state').textContent=saving?'Saving settings…':conflict?'Settings changed elsewhere. Reset edits to reload.':
  saveMessage||(!ready?'Waiting for live miner readings…':dirty?'Unsaved changes':'Settings saved');
}
function editTuning(){
 saveMessage='';
 renderControls();
 if(samePlan(selection(),savedPlan))editBase=savedPlan;
}
for(const button of stepButtons)button.onclick=()=>{
 button.parentNode.querySelector('select').selectedIndex+=Number(button.dataset.step);
 editTuning();
};
$('tuning').oninput=editTuning;
$('reset-tuning').onclick=()=>{setSelection(savedPlan);editTuning()};
function showTuning(s,d){
 ready=!!s?.tuning_ready&&!s.stale&&!s.halted;
 const plan=s?.approved;
 if(plan){
  if(!editBase||samePlan(selection(),editBase)||samePlan(selection(),plan))setSelection(plan);
  savedPlan=plan;
  $('plan-clock').textContent=plan.clock+' MHz';
  $('plan-voltage').textContent=plan.millivolts+' mV';
  $('plan-fan').textContent=plan.fan+'%'+(plan.mode==='curve'?' min':'');
 }
 $('live-clock').textContent=d.clock?d.clock+' MHz':'—';
 $('live-voltage').textContent=d.voltage?Math.round(d.voltage*1000)+' mV':'—';
 $('live-fan').textContent=d.fan_duty?d.fan_duty+'%':'—';
 $('live-tuning').textContent=d.hashrate!=null?[
  (d.hashrate/1000).toFixed(1)+' GH/s',d.peak_temp?'Peak '+d.peak_temp+'°C':'',
  d.hwerrors!=null?d.hwerrors+' hardware errors'+(d.nonces>0?' ('+$('errors').textContent+')':''):''
 ].filter(Boolean).join(' · '):'Waiting for live ASIC readings…';
 renderControls();
}
renderControls();

document.documentElement.dataset.theme=localStorage.getItem('theme')||(matchMedia('(prefers-color-scheme:dark)').matches?'dark':'light');

$('theme').onclick=()=>{let t=document.documentElement.dataset.theme==='dark'?'light':'dark';document.documentElement.dataset.theme=t;localStorage.setItem('theme',t)};



$('unlock').onclick=()=>$('login').showModal();$('cancel').onclick=()=>$('login').close();

async function api(path,data){let r=await fetch(`http://${location.hostname}:8088/api/`+path,{signal:AbortSignal.timeout(16000),credentials:'include',method:data===undefined?'GET':'POST',headers:{'Content-Type':'application/json'},body:data===undefined?undefined:JSON.stringify(data)});let v=await r.json();if(!r.ok){if(r.status===401&&path!=='restart-stopped')$('unlock').textContent='Unlock controls';const error=Error(v.error||'Request failed');error.status=r.status;throw error}if(!['status','history','logout','pool-status','restart-stopped'].includes(path))$('unlock').textContent='Controls unlocked';return v}

async function action(fn){if(busy)return;busy=true;
 const active=document.activeElement;
 if(active?.tagName==='BUTTON')active.setAttribute('aria-busy','true');
 $('feedback').hidden=true;try{await fn();await refresh()}catch(e){$('feedback').textContent=e.message;$('feedback').hidden=false}finally{busy=false;active?.removeAttribute('aria-busy')}}

$('login-form').onsubmit=e=>{e.preventDefault();action(async()=>{await api('login',{password:$('password').value});$('password').value='';$('login').close();saveMessage='';$('unlock').textContent='Controls unlocked';if(typeof loadPage==='function')await loadPage()})};

$('tuning').onsubmit=event=>{
 event.preventDefault();
 if($('save-tuning').disabled||busy)return;
 action(async()=>{
  const next=selection();
  saving=true;
  renderControls();
  try{
   await api('tuning',{...next,expected:editBase});
   setSelection(next);
   savedPlan=next;
   ready=false;
   saveMessage='';
  }catch(error){
   saveMessage=error.status===401?'Unlock controls to save.':error.status?error.message:'Connection interrupted. Check the saved settings.';
   if(error.status===401)$('login').showModal();
   await refresh();
   if(!error.status&&samePlan(savedPlan,next))saveMessage='';
  }finally{
   saving=false;
   renderControls();
  }
 });
};
$('switch').onclick=()=>action(()=>api('algorithm',{id:Number($('algo').value)}));

$('resume').onclick=()=>action(()=>api('resume',{}));

async function refresh(){const request=++revision;try{const s=await api('status'),d=s.stale||s.halted?{}:(s.device||{});if(request!==revision)return;
 updateAccess(s);
 document.body.dataset.state=s.halted?'stopped':'normal';
 $('notice').textContent=s.read_only?s.message:(s.stale&&!s.halted?'Telemetry is updating. ':'')+s.message;

 $('resume').hidden=!s.halted||s.read_only;
 $('unlock').disabled=!!s.read_only;
 $('switch').disabled=!!(s.pending||s.halted);
 $('connection').textContent=s.halted?'Stopped':s.stale?'Stale':d.hashrate>0?'Mining':'Connected';
 $('actual-clock').textContent=d.clock?d.clock+' MHz':'—';
 $('actual-voltage').textContent=d.voltage?Number(d.voltage).toFixed(3)+' V':'—';
 $('actual-algo').textContent=s.read_only?'—':s.algorithm===1?'Blake2b':s.algorithm===0?'Blake2s':'—';
 $('actual-rpm').textContent=d.fanspeed||'—';
 $('actual-duty').textContent=d.fan_duty?d.fan_duty+'%':'—';
 $('actual-mode').textContent=s.approved?.mode==='curve'?'Temperature curve':s.approved?.mode==='fixed'?'Fixed':'—';
 $('hash').textContent=d.hashrate==null||d.av_hashrate==null?'—':`${(d.hashrate/1000).toFixed(1)} / ${(d.av_hashrate/1000).toFixed(1)}`;$('temp').textContent=(d.temp||'—')+(d.peak_temp?` · peak ${d.peak_temp}°C`:'');$('shares').textContent=`${d.accepted??'—'} / ${d.rejected??'—'}`;$('errors').textContent=d.nonces>0&&d.hwerrors!=null?`${(100*d.hwerrors/d.nonces).toFixed(3)}%`:'—';$('error-count').textContent=d.nonces>0&&d.hwerrors!=null?`${d.hwerrors} invalid / ${d.nonces.toLocaleString()} nonces`:'Waiting for nonce counters';$('fans').textContent='Fans: '+(d.fanspeed||'waiting for telemetry');

 showTuning(s,d);
 if(!initialized&&s.approved){if(s.algorithm!=null)$('algo').value=s.algorithm;initialized=true}

 }catch(e){if(request!==revision)return;
 $('connection').textContent='Offline';
 $('restart-open').disabled=true;
 document.body.dataset.state='stopped';
 for(const id of ['rpm-0','rpm-1','hash','temp','shares','errors','actual-clock','actual-voltage','actual-rpm','actual-duty','error-count','fans','live-tuning'])$(id).textContent='—';
 showTuning(null,{});
 $('notice').textContent=readOnly?'Connection lost. Fan readings are unavailable.':'Miner disconnected. Waiting to reconnect…'}}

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

