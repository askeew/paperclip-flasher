const field=(id,label,type='text')=>`<label for="${id}">${label}</label><input id="${id}" type="${type}">`;
$('extra-pages').innerHTML=`
<section data-page="network" hidden><div class="columns"><article class="card"><h2>Ethernet & DNS</h2><p>Network changes are temporary until you reconnect and confirm within two minutes.</p><form id="network-form"><label class="check"><input id="dhcp" type="checkbox"> Automatic IP address (DHCP)</label>${field('ip','IPv4 address')}${field('mask','Subnet mask')}${field('gateway','Gateway')}<label class="check"><input id="auto-dns" type="checkbox"> Automatic DNS</label>${field('dns1','DNS 1')}${field('dns2','DNS 2')}<button>Apply network changes</button></form><button id="network-confirm" class="secondary">Confirm working connection</button></article>
<article class="card"><h2>Wi-Fi</h2><p id="wifi-state">Unlock controls to load wireless information.</p><div id="wifi-controls" hidden><label class="check"><input id="wifi-enable" type="checkbox"> Enable Wi-Fi</label><button id="wifi-scan" class="secondary">Scan networks</button><pre id="wifi-list"></pre><form id="wifi-form">${field('ssid','Network name (SSID)')}${field('wifi-password','Wi-Fi password','password')}<button>Connect</button></form><div class="actions"><button id="wifi-disconnect" class="secondary">Disconnect</button><button id="wifi-forget" class="secondary">Forget network</button></div></div></article></div></section>
<section data-page="system" hidden><div class="columns"><article class="card"><h2>Device</h2><pre id="system-info">Unlock controls to load device information.</pre><label class="check"><input id="identify" type="checkbox"> Identify miner with its LED</label><h2 class="spaced">Change dashboard password</h2><form id="password-form">${field('old-password','Current password','password')}${field('new-password','New password','password')}${field('confirm-password','Confirm new password','password')}<button>Change password</button></form><button id="logout" class="secondary spaced">Lock controls</button></article>
<article class="card"><h2>Restart</h2><p>A restart briefly interrupts mining. Saved overclock settings are retained.</p><button id="reboot" class="secondary">Restart miner</button><h2 class="spaced">Firmware & recovery</h2><p>Paperclip supports tested firmware on original KDBox / MCB_V5_4 devices. See the project’s firmware compatibility table before changing stock firmware. Stock firmware uploads are blocked here because unverified upgrades can permanently remove SSH access. Use Paperclip Flasher to back up, update, or restore the UI.</p><details><summary>Original maintenance interface</summary><p>For legacy factory reset and firmware maintenance only. These actions can remove your settings or Paperclip safeguards.</p><a href="/legacy.html#/setting-system" target="_blank" rel="noopener">Open original maintenance ↗</a></details><details class="spaced"><summary>Cloud management (optional)</summary><form id="cloud-form"><label class="check"><input id="cloud-enable" type="checkbox"> Enable existing vendor cloud management</label>${field('cloud-key','Management key','password')}<button>Save cloud settings</button></form></details><details id="rgb-panel" class="spaced" hidden><summary>RGB lighting</summary><p>Device-specific lighting configuration.</p><textarea id="rgb-json" rows="6"></textarea><button id="rgb-save">Save lighting</button></details></article></div></section>
<section data-page="diagnostics" hidden><article class="card"><h2>Diagnostics</h2><div class="actions"><select id="diagnostic-kind" aria-label="Diagnostic report"><option value="icinfo">Chip temperatures & hardware errors</option><option value="minersyslog">Mining log</option><option value="monitorlog">Monitor log</option><option value="syslog">System log</option><option value="kmsg">Kernel log</option><option value="psinfo">Processes</option><option value="meminfo">Memory</option><option value="vsinfo">Versions</option><option value="minerinfo">Mining configuration</option><option value="minerhistory">Mining history</option></select><button id="diagnostic-load">Refresh</button><button id="diagnostic-save" class="secondary">Download</button></div><div id="chips"></div><pre id="diagnostic-output">Unlock controls to load diagnostics.</pre></article></section>`;
const poolsCard=document.createElement('section');poolsCard.className='card spaced';poolsCard.innerHTML=`<h2>Mining pools</h2><p>The primary pool is tried first, followed by backups in order. Select Edit to change a pool. Move a pool up to give it priority.</p><p id="pool-state" role="status">Loading saved pools…</p><button id="pool-unlock" hidden>Unlock to edit pools</button><div id="pools"></div><button id="pool-reload" hidden class="secondary">Reload pools</button><form id="pool-form" hidden><h3 id="pool-title">Add pool</h3>${field('pool-url','Pool URL (stratum+tcp://host:port)')}${field('pool-user','Payout address / worker')}${field('pool-pass','Pool password','password')}<div class="actions"><button id="pool-save">Add pool</button><button id="pool-cancel" type="button" hidden class="secondary">Cancel</button></div></form>`;document.querySelector('[data-page="mining"]').prepend(poolsCard);
$('pool-unlock').onclick=()=>$('login').showModal();
const poolLock=document.createElement('button');poolLock.textContent='Lock controls';poolLock.className='secondary';poolLock.hidden=true;
poolLock.onclick=()=>$('logout').click();$('pool-unlock').after(poolLock);
let poolData=[],poolsEditable=false,wifiData={},cloudData={},poolVersion="",editing=-1,poolRequest=0,poolDirty=false;
function pageName(){const p=location.hash.slice(1);return ['mining','overclock','network','system','diagnostics'].includes(p)?p:'overview'}
async function loadPage(){
 if(readOnly===null)return;
 if(readOnly){
   document.querySelector('h1').textContent='Mining stopped';
   document.querySelectorAll('[data-page]').forEach(el=>el.hidden=true);
   $("stop-panel").append(poolsCard);
   await loadPools();
   return;
 }
 document.querySelector('[data-page="mining"]').prepend(poolsCard);
 const page=pageName();document.querySelector("h1").textContent=({overview:"Mining overview",mining:"Mining settings",overclock:"Overclock",network:"Network connections",system:"Device settings",diagnostics:"Miner diagnostics"})[page];document.querySelectorAll('[data-page]').forEach(el=>el.hidden=el.dataset.page!==page);document.querySelectorAll('nav a').forEach(el=>el.setAttribute('aria-current',el.hash==='#'+page?'page':'false'));try{
 if(page==='mining')await loadPools();
 if(page==='network'){const n=await api('network');$('dhcp').checked=n.useDHCP;$('auto-dns').checked=n.useAuto;for(const [id,k]of [['ip','IPv4addr'],['mask','Subnetmask'],['gateway','Router'],['dns1','DNS1'],['dns2','DNS2']])$(id).value=n.setIP?.[k]||'';networkFields();await loadWifi()}
 if(page==='system'){const v=await api('system');$('system-info').textContent=Object.entries(v).map(([k,v])=>`${k}: ${v}`).join('\n');const settings=await api('device-settings');$('identify').checked=settings.ledcontrol;cloudData=await api('cloud');$('cloud-enable').checked=cloudData.enable;$('cloud-key').value=cloudData.userkey||'';try{const rgb=await api('rgb');$('rgb-panel').hidden=!rgb;if(rgb)$('rgb-json').value=JSON.stringify(rgb,null,2)}catch(e){$('rgb-panel').hidden=true}}
 if(page==='diagnostics')await diagnostic();
 }catch(e){$('feedback').textContent=e.message;$('feedback').hidden=false}}
window.addEventListener('hashchange',loadPage);
window.addEventListener('miner-access',loadPage);
function networkFields(){for(const id of ['ip','mask','gateway'])$(id).disabled=$('dhcp').checked;for(const id of ['dns1','dns2'])$(id).disabled=$('auto-dns').checked}
$('dhcp').onchange=networkFields;$('auto-dns').onchange=networkFields;
$('network-form').onsubmit=e=>{e.preventDefault();if(!confirm('Apply network changes? Reconnect at the new address and confirm within two minutes, or the previous network settings will be restored.'))return;action(async()=>{const setIP={};for(const[id,k]of [['ip','IPv4addr'],['mask','Subnetmask'],['gateway','Router'],['dns1','DNS1'],['dns2','DNS2']])if($(id).value)setIP[k]=$(id).value;await api('network',{useDHCP:$('dhcp').checked,useAuto:$('auto-dns').checked,setIP});$('notice').textContent='Reconnect and confirm this network configuration within two minutes.'})};
$('network-confirm').onclick=()=>action(()=>api('network-confirm',{}));
async function loadWifi(){wifiData=await api('wifi');$('wifi-state').textContent=wifiData.exist?'Wireless adapter available.':'No Wi-Fi adapter detected on this miner.';$('wifi-controls').hidden=!wifiData.exist;$('wifi-enable').checked=wifiData.enable;const networks=wifiData.status||[];$('wifi-list').textContent=Array.isArray(networks)?networks.map(n=>n.ssid||'(hidden network)').join('\n'):''}
$('wifi-enable').onchange=()=>action(async()=>{await api('wifi',{enable:$('wifi-enable').checked});await loadWifi()});$('wifi-scan').onclick=()=>action(async()=>{await api('wifi',{scan:true});await loadWifi()});$('wifi-form').onsubmit=e=>{e.preventDefault();action(async()=>{await api('wifi',{connect:{ssid:$('ssid').value,password:$('wifi-password').value}});$('wifi-password').value='';await loadWifi()})};for(const op of ['disconnect','forget'])$('wifi-'+op).onclick=()=>action(async()=>{await api('wifi',{[op]:{ssid:$('ssid').value}});await loadWifi()});
function poolForm(index=-1){
 editing=index;poolDirty=false;
 const p=poolData[index];$('pool-form').reset();
 $('pool-title').textContent=p?'Edit pool '+(index+1):'Add pool';
 $('pool-save').textContent=p?'Save changes':'Add pool';
 $('pool-cancel').hidden=!p;
 $('pool-url').value=p?.url||'';$('pool-user').value=p?.user||'';
 $('pool-pass').placeholder=p?'Leave blank to keep password':'Optional';
 $('pool-url').placeholder='stratum+tcp://host:port';
 $('pool-url').required=$('pool-user').required=true;
 if(p)$('pool-url').focus();
}
$('pool-form').oninput=()=>{poolDirty=true;poolRequest++};
$('pool-cancel').onclick=()=>{poolForm();loadPools()};
$('pool-reload').onclick=()=>loadPools();
async function loadPools(){
 const id=++poolRequest;
 try{
  const view=await api('pool-status');
  if(id!==poolRequest)return;
  if(!Array.isArray(view.pools))throw Error('Invalid pool response');
  poolsEditable=view.editable===true&&!!view.revision;
  poolVersion=view.revision||'';
  $('unlock').textContent=poolsEditable?'Controls unlocked':'Unlock controls';
  poolData=view.pools;renderPools(view.saved);
  $('pool-unlock').hidden=poolsEditable;$('pool-reload').hidden=true;
  poolLock.hidden=!poolsEditable;
  if(!poolsEditable||!poolDirty||editing>=0)poolForm();
  $('pool-form').hidden=!poolsEditable||poolData.length>=10;
  $('pool-state').textContent=[
   view.stopped?'Mining is stopped. Saved changes take effect after an inspected restart.':view.saved?'Showing saved settings. Live pool status is unavailable.':'',
   poolData.length?'':'No pools configured.',
   poolsEditable?'':'Unlock to add or edit pools.'
  ].filter(Boolean).join(' ');
 }catch(e){
  if(id!==poolRequest)return;
  poolsEditable=false;poolVersion='';poolData=[];
  $('pools').replaceChildren();$('pool-form').hidden=true;
  $('pool-unlock').hidden=e.status!==401;$('pool-reload').hidden=false;
  $('pool-state').textContent=e.message+'. Check the miner status and reload pools.';
 }
}
function renderPools(saved){
 $('pools').replaceChildren();
 poolData.forEach((p,i)=>{
  const row=document.createElement('article');row.className='pool';
  const title=document.createElement('strong');title.textContent=i===0?'Primary':'Backup '+i;
  const badge=document.createElement('span');badge.className='pool-status'+(p.mining?' is-mining':'');badge.textContent=saved?'Saved':!p.telemetry_available?'Updating':p.mining?'Mining here':p.connected?'Standby':'Connecting';
  const label=document.createElement('p');label.textContent=p.url+'\n'+p.user;
  const controls=document.createElement('div');controls.className='actions';row.append(title,badge,label,controls);
  if(poolsEditable)for(const [text,op,disabled] of [
   ['Edit','edit',false],['Move up','up',i===0],['Move down','down',i===poolData.length-1],['Remove','remove',poolData.length===1]
  ]){
   const button=document.createElement('button');button.className='secondary';button.textContent=text;button.disabled=disabled;button.setAttribute('aria-label',text+' pool '+(i+1));
   button.onclick=()=>{
    if(busy||poolDirty&&!confirm('Discard unsaved pool changes?'))return;
    if(op==='edit'){poolRequest++;$('pool-form').hidden=false;poolForm(i);return}
    if(op==='remove'&&!confirm('Remove this pool?'))return;
    savePool({action:op,index:i});
   };controls.append(button)
  }
  $('pools').append(row);
 });
}
function savePool(change){
 action(async()=>{
  ++poolRequest;
  try{
   await api('pool-edit',{...change,revision:poolVersion});
  }catch(e){
   if(e.status===401){poolForm();await loadPools()}
   else $('pool-reload').hidden=false;
   throw e;
  }
  poolForm();await loadPools();
  if(poolsEditable)$('pool-state').textContent='Saved. '+$('pool-state').textContent;
 });
}
$('pool-form').onsubmit=e=>{
 e.preventDefault();
 let url=$('pool-url').value.trim();
 if(!url.includes('://'))url='stratum+tcp://'+url;
 const pass=$('pool-pass').value;
 savePool({action:editing<0?'add':'edit',index:Math.max(0,editing),url,user:$('pool-user').value.trim(),...(pass?{pass}:{})});
};
$('identify').onchange=()=>action(()=>api('identify',{enabled:$('identify').checked}));
$('password-form').onsubmit=e=>{e.preventDefault();action(async()=>{await api('password',{old:$('old-password').value,new:$('new-password').value,confirm:$('confirm-password').value});$('password-form').reset();$('unlock').textContent='Unlock controls';$('notice').textContent='Password changed. Unlock again with your new password.'})};
$('logout').onclick=()=>action(async()=>{await api('logout',{});$('unlock').textContent='Unlock controls';await loadPools()});$('reboot').onclick=()=>{if(prompt('Type REBOOT to restart the miner.')==='REBOOT')action(()=>api('reboot',{confirm:'REBOOT'}))};
$('cloud-form').onsubmit=e=>{e.preventDefault();action(()=>api('cloud',{...cloudData,enable:$('cloud-enable').checked,userkey:$('cloud-key').value||null}))};$('rgb-save').onclick=()=>action(()=>api('rgb',JSON.parse($('rgb-json').value)));
async function diagnostic(){const kind=$('diagnostic-kind').value;
 const v=await api('diagnostics?kind='+kind);
 if(kind!==$('diagnostic-kind').value)return;
 if(typeof v?.body!=='string')throw Error('The miner returned no diagnostic data.');
 $('diagnostic-output').textContent=v.body;$('chips').replaceChildren();if($('diagnostic-kind').value==='icinfo'){let chips;
 try{chips=JSON.parse(v.body).drawdata.flat()}catch{throw Error('Chip readings are unavailable. The raw response is shown below.')}chips.forEach(c=>{const card=document.createElement('div');card.className='chip';card.textContent=`Chip ${c.chipindex}\n${c.temp}°C\n${c.hwerr} HW errors`;$('chips').append(card)})}}
$('diagnostic-load').onclick=()=>action(diagnostic);$('diagnostic-kind').onchange=()=>action(diagnostic);$('diagnostic-save').onclick=()=>{const url=URL.createObjectURL(new Blob([$('diagnostic-output').textContent],{type:'text/plain'}));const a=document.createElement('a');a.href=url;a.download='paperclip-'+$('diagnostic-kind').value+'.txt';a.click();setTimeout(()=>URL.revokeObjectURL(url),1000)};

setInterval(()=>{if((readOnly===true||readOnly===false&&pageName()==="mining")&&!busy&&!poolDirty&&editing<0)loadPools()},10000);
