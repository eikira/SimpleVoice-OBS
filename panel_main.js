/* SimpleVoice control panel: settings, voices, test and soundbites. */
if(!/mac/i.test(navigator.platform||navigator.userAgent)){var mo=document.querySelector('#mode option[value=mlx]');if(mo)mo.remove();var ao=document.querySelector('#mode option[value=auto]');if(ao)ao.textContent='Automatic: graphics card if there is one, otherwise processor';var go=document.querySelector('#mode option[value=gpu]');if(go)go.textContent='Graphics card (NVIDIA or Intel Arc): best quality, can clone voices';}
if(/linux/i.test(navigator.platform||navigator.userAgent)&&!/android/i.test(navigator.userAgent)){var fl=document.getElementById('fwlinux');if(fl)fl.style.display='';}
const $=id=>document.getElementById(id),H={'X-Relay-Panel':'1'},J=o=>JSON.stringify(o);
let S=null;
// The clipboard of the browser only works on 127.0.0.1; over a network address the old way is used.
const toClipboard=async text=>{try{await navigator.clipboard.writeText(text);return true}catch{const a=document.createElement('textarea');a.value=text;a.style.position='fixed';a.style.opacity='0';document.body.append(a);a.select();let ok=false;try{ok=document.execCommand('copy')}catch{}a.remove();return ok}};
const copyText=async(id,btn,label='Copy')=>{if(await toClipboard($(id).textContent))btn.textContent='Copied';else{const r=document.createRange();r.selectNodeContents($(id));getSelection().removeAllRanges();getSelection().addRange(r);btn.textContent='Press Ctrl+C'}setTimeout(()=>btn.textContent=label,1500)};
 {const sbl=async()=>{let j;try{j=await (await fetch('/api/soundbites',{cache:'no-store'})).json()}catch{return}
  const box=$('sblist');box.textContent='';
  if(!j.soundbites||!j.soundbites.length){box.textContent='No soundbites yet.';box.className='small';return}
  box.className='';
  j.soundbites.forEach(e=>{const row=document.createElement('div');row.className='row';row.style.marginBottom='4px';
   const nm=document.createElement('span');nm.className='grow';nm.textContent=':'+e.name+':  ('+e.seconds+' s)';
   const pl=document.createElement('button');pl.textContent='Play';
   pl.onclick=()=>{const a=$('sbau');a.src='/api/soundbites/play?name='+encodeURIComponent(e.name)+'&t='+Date.now();a.play().catch(()=>{})};
   const dl=document.createElement('button');dl.textContent='Remove';
   dl.onclick=async()=>{await fetch('/api/soundbites/delete',{method:'POST',headers:{...H,'Content-Type':'application/json'},body:J({name:e.name})});sbl()};
   const rn=document.createElement('button');rn.textContent='Rename';
   rn.onclick=async()=>{const n=prompt('New name for the soundbite :'+e.name+':',e.name);if(n===null||n.trim()===e.name)return;
    const j=await (await fetch('/api/soundbites/rename',{method:'POST',headers:{...H,'Content-Type':'application/json'},body:J({name:e.name,newName:n})})).json();if(!j.ok)alert(j.error);sbl()};
   row.append(nm,pl,rn,dl);box.appendChild(row)})};
  $('sbadd').onclick=async()=>{const m=$('sbmsg'),b=$('sbadd'),f=$('sbfile').files[0];
   if(!$('sbname').value.trim()){m.textContent='Type the emote name first.';m.className='small warn';return}
   if(!f){m.textContent='Choose a sound file.';m.className='small warn';return}
   b.disabled=true;m.textContent='Adding...';m.className='small';
   try{const fd=new FormData();fd.append('name',$('sbname').value.trim());fd.append('volume',$('sbvol').value);fd.append('audio',f);
    const r=await fetch('/api/soundbites/add',{method:'POST',headers:H,body:fd}),j=await r.json();
    if(!r.ok||!j.ok){m.textContent=j.error||'It did not work.';m.className='small warn';return}
    m.textContent='Added.';$('sbname').value='';$('sbfile').value='';sbl()}
   catch(e){m.textContent='It did not work.';m.className='small warn'}finally{b.disabled=false}};
  const pairLoad=async(path,method)=>{try{const j=await (await fetch(path,{method:method,headers:H})).json();SV.local=!!j.local;foot();$('pairsec').textContent=j.secret||'not available';$('paircode').textContent=j.code||'not available';
   $('pairlocal').textContent=j.local?'The relay listens only on this PC ('+j.address+'), so the pairing code works on this PC only. To use it from another computer, choose the network address first (Listening address page).':'Listening on the network ('+j.address+'). Anyone on this network can read the traffic. Use only on a network you trust.'}catch{$('pairsec').textContent='not available';$('paircode').textContent='not available'}};
  $('paircopy').onclick=()=>copyText('pairsec',$('paircopy'));
  $('paircodecopy').onclick=()=>copyText('paircode',$('paircodecopy'));
  $('pairnew').onclick=()=>{if(confirm('Make a new secret? Every extension that has the old secret or pairing code will have to be given the new one.'))pairLoad('/api/pair/new','POST')};
  pairLoad('/api/pair','GET');
  sbl();window.sbRefresh=sbl}
let editing=false,busyReview=false,draft='';
function foot(){const f=$('footline');if(SV.busy(f))return;f.textContent='';const e=document.createElement('span');e.className=S&&S.extension?'ok':'';e.textContent=S&&S.extension?'Extension '+S.extension+' connected.':'No extension connected yet.';f.append(e,document.createElement('br'),document.createTextNode(SV.local===false?'Listening on the network.':'Listening on this computer only.'))}
$('addr').textContent=location.origin;
function el(t,c,x){const e=document.createElement(t);if(c)e.className=c;if(x!=null)e.textContent=x;return e}
async function refresh(){
  let s;try{s=await (await fetch('/api/status',{cache:'no-store'})).json()}catch{ $('state').textContent='no connection';$('state').className='pill bad';return}
  const e=s.engine,st=$('state');st.textContent=e.state;st.className='pill '+(e.state=='ready'?'ready':e.state=='starting'?'starting':e.state=='off'?'off':'bad');
  $('msg').textContent=e.message+(e.device?' ('+e.device+')':'');$('log').textContent=e.log.length?e.log.join('\n'):'No messages yet. Messages appear here while the engine starts and when something goes wrong.';$('dir').textContent=s.voicesDir;
  $('enote').textContent=e.note||'';
  if(document.activeElement!==$('mode'))$('mode').value=e.mode;
  S=s;foot();{const x=$('extline'),vo=v=>v.split('.').map(Number),older=(a,b)=>{const p=vo(a),q=vo(b);for(let i=0;i<Math.max(p.length,q.length);i++){const d=(p[i]||0)-(q[i]||0);if(d)return d<0}return false};
   if(!s.extension){x.textContent='';x.className='small'}else if(older(s.extension,s.minExtension)){x.textContent='Extension '+s.extension+': update the extension (this version needs '+s.minExtension+' or newer).';x.className='small warn'}else{x.textContent='Extension '+s.extension+' is connected.';x.className='small'}}
  {const lg=$('lang');if(!lg.options.length)for(const l of s.languages)lg.append(new Option(l.Name,l.Code));if(document.activeElement!==lg)lg.value=s.language||'';
  const nb=$('numbers');if(document.activeElement!==nb)nb.checked=!!s.numbers;
  const off=e.kind=='cpu';for(const id of ['quality','lang','numbers']){$(id).disabled=off;$(id).closest('.f').classList.toggle('off',off)}
  $('optnote').textContent=off?'The processor engine is running. These options only apply to the graphics card engine.':'These apply to the graphics card engine, from the next sentence.';
  const sf=$('sfmt');if(sf.options.length!==s.formats.length||[...sf.options].some((o,i)=>o.value!==s.formats[i])){sf.textContent='';for(const f of s.formats)sf.append(new Option(f.toUpperCase(),f))}}
  const q=$('quality');if(document.activeElement!==q){if(![...q.options].some(o=>+o.value===s.steps))q.append(new Option('Custom ('+s.steps+' steps, set in settings.txt)',s.steps));q.value=s.steps}
  $('asr').textContent=e.transcription=='ready'?'Writing down recordings: ready.':e.transcription=='error'?'Writing down recordings is not available: '+(e.transcriptionError||'unknown problem')+' Type the words in yourself.':'Writing down recordings: loading the model, this takes a minute after start...';
  const cpu=e.kind=='cpu';
  {const ok=e.kind=='gpu'&&e.state=='ready';$('addset').disabled=!ok;$('add').classList.toggle('off',!ok);$('addwhy').textContent=ok?'':e.state=='off'?'The engine is set to None.':cpu?'Adding a voice needs the graphics card engine. The processor engine is running.':'The graphics card engine is not loaded yet ('+e.state+'). Adding a voice works when it is ready.'}
  {const ts=$('ts'),ref=!cpu&&!(s.samples||[]).some(n=>n.toLowerCase()===$('tv').value.toLowerCase());for(const o of ts.options){o.hidden=o.disabled=ref&&parseFloat(o.value)<0.8}
   if(ref&&parseFloat(ts.value)<0.8)ts.value='0.8';
   $('spnote').textContent=ref?'Imported voices go down to 0.8 only: slower speeds make the recording leak into the speech.':''}
  const tv=$('tv'),cur=tv.value;tv.textContent='';
  for(const n of s.speakable)tv.append(el('option',null,n));
  if(!s.speakable.length)tv.append(el('option',null,'(no voices yet)'));
  if(cur)tv.value=cur;
  if(editing||busyReview||SV.busy($('voices')))return;
  $('vsum').textContent='Voices ('+s.voices.length+')';
  const box=$('voices');box.textContent='';
  if(cpu)box.append(el('div','card small warn','The processor engine is running. It speaks with these built-in voices: '+s.builtin.join(', ')+'. Your cloned voices (below) need the graphics card engine.'));
  if(!s.voices.length)box.append(el('div','card small','No voices yet. Add one in the "Add a voice" tab.'));
  for(const v of s.voices){
    const c=el('div','card'),r=el('div','row');
    r.append(el('b','grow',v.name),el('span','small',v.seconds.toFixed(1)+' s'));
    const ed=el('button',null,v.transcript?'Edit words':'Transcribe');ed.onclick=()=>edit(c,v);
    const rn=el('button',null,'Rename');rn.onclick=async()=>{const n=prompt('New name for the voice "'+v.name+'":',v.name);if(n===null||n.trim()===v.name)return;
      const j=await (await fetch('/api/voices/rename',{method:'POST',headers:{...H,'Content-Type':'application/json'},body:JSON.stringify({name:v.name,newName:n})})).json();if(!j.ok)alert(j.error);refresh()};
    const d=el('button',null,'Delete');d.onclick=async()=>{if(!confirm('Delete voice '+v.name+'?'))return;
      await fetch('/api/voices/delete',{method:'POST',headers:H,body:JSON.stringify({name:v.name})});refresh()};
    r.append(ed,rn,d);c.append(r);
    if(v.transcript)c.append(el('div','small','"'+v.transcript+'"'));
    if(v.note)c.append(el('div','small warn',v.note));
    box.append(c);
  }
}
$('apply').onclick=async()=>{$('apply').disabled=true;await fetch('/api/engine/mode',{method:'POST',headers:{...H,'Content-Type':'application/json'},body:J({mode:$('mode').value})});$('apply').disabled=false;refresh()};
$('quality').onchange=async()=>{await fetch('/api/engine/quality',{method:'POST',headers:{...H,'Content-Type':'application/json'},body:J({steps:+$('quality').value})});refresh()};
$('lang').onchange=$('numbers').onchange=async()=>{await fetch('/api/engine/options',{method:'POST',headers:{...H,'Content-Type':'application/json'},body:J({language:$('lang').value,numbers:$('numbers').checked})});refresh()};
$('copylog').onclick=()=>copyText('log',$('copylog'),'Copy log');
$('restart').onclick=async()=>{await fetch('/api/engine/restart',{method:'POST',headers:H});refresh()};
$('openDir').onclick=()=>fetch('/api/open-voices',{method:'POST',headers:H});
$('file').onchange=()=>{const f=$('file').files[0];if(f&&!$('name').value)$('name').value=f.name.replace(/\.[^.]*$/,'').replace(/[^\p{L}\p{N} _.-]/gu,'').slice(0,60)};
$('add').onsubmit=async ev=>{ev.preventDefault();const m=$('addmsg');m.className='';m.textContent='Converting and listening... this can take a few seconds.';$('import').disabled=true;
  const fd=new FormData();fd.append('audio',$('file').files[0]);
  try{const r=await fetch('/api/voices/draft',{method:'POST',headers:H,body:fd});const j=await r.json();
    if(!j.ok){m.textContent=j.error;m.className='warn';return}
    draft=j.draft;busyReview=true;m.textContent='';$('rau').src='/api/voices/draft/'+draft+'.wav';$('rtext').value=j.transcript;
    $('rnote').textContent=j.note||'';$('rmsg').textContent='';$('review').hidden=false;$('add').hidden=true}
  catch(e){m.textContent='Failed: '+e;m.className='warn'}finally{$('import').disabled=false}};
const closeReview=()=>{busyReview=false;$('review').hidden=true;$('add').hidden=false;$('add').reset();$('rau').removeAttribute('src');refresh()};
$('rcancel').onclick=async()=>{await fetch('/api/voices/draft/discard',{method:'POST',headers:H,body:J({draft})});closeReview()};
$('rsave').onclick=async()=>{const r=await fetch('/api/voices',{method:'POST',headers:H,body:J({draft,name:$('name').value,transcript:$('rtext').value})});
  const j=await r.json();if(!j.ok){$('rmsg').textContent=j.error;$('rmsg').className='warn';return}closeReview()};
function edit(card,v){editing=true;card.textContent='';card.append(el('b',null,v.name));
  const t=el('textarea');t.rows=3;t.value=v.transcript||'';t.maxLength=2000;card.append(t);
  const m=el('span','small'),row=el('div','row');
  const save=el('button','main','Save'),re=el('button',null,'Transcribe again'),no=el('button',null,'Cancel');
  const done=()=>{editing=false;refresh()};
  save.onclick=async()=>{const j=await(await fetch('/api/voices/transcript',{method:'POST',headers:H,body:J({name:v.name,transcript:t.value})})).json();j.ok?done():(m.textContent=j.error,m.className='small warn')};
  re.onclick=async()=>{m.textContent='Listening...';m.className='small';re.disabled=true;
    const j=await(await fetch('/api/voices/transcribe',{method:'POST',headers:H,body:J({name:v.name})})).json();re.disabled=false;
    if(j.ok){t.value=j.transcript;m.textContent='Check the text, then save.'}else{m.textContent=j.error;m.className='small warn'}};
  no.onclick=done;row.append(save,re,no,m);card.append(row);if(!v.transcript)re.click()}
// Generate always makes a new result. Play/Stop replays the last result without making it again.
let last=null; // {key, url, blob, name, secs}
const au=$('au');
const testKey=()=>J([$('tv').value,$('ts').value,$('tt').value,S&&S.steps,S&&S.language,S&&S.numbers,S&&S.engine.kind]);
const playing=()=>!au.paused&&!au.ended;
function label(){$('go').textContent=playing()?'Stop':'Play'}
au.onplay=au.onpause=au.onended=label;
$('tv').onchange=()=>refresh();
$('gen').onclick=async()=>{
  const m=$('tres'),key=testKey(),t=performance.now();
  m.textContent='Working...';m.className='';$('gen').disabled=true;au.pause();
  try{const r=await fetch('/v1/audio/speech',{method:'POST',headers:{'Content-Type':'application/json'},
      body:JSON.stringify({model:'omnivoice',input:$('tt').value,voice:$('tv').value,response_format:'wav',speed:parseFloat($('ts').value)})});
    if(!r.ok){m.textContent=(await r.json()).error;m.className='warn';return}
    const blob=await r.blob();if(last)URL.revokeObjectURL(last.url);
    last={key,blob,url:URL.createObjectURL(blob),name:$('tv').value.replace(/[^\p{L}\p{N} _-]/gu,'').trim()||'voice',secs:(performance.now()-t)/1000};
    au.src=last.url;$('save').disabled=false;$('go').disabled=false;
    await new Promise(ok=>{au.onloadedmetadata=ok;setTimeout(ok,2000)});
    m.textContent='Made in '+last.secs.toFixed(2)+' s, audio is '+au.duration.toFixed(1)+' s long';
    au.currentTime=0;au.play().catch(()=>{})}
  catch(e){m.textContent='Failed: '+e;m.className='warn'}
  finally{$('gen').disabled=false;label()}};
$('go').onclick=()=>{
  if(!last)return;
  if(playing()){au.pause();au.currentTime=0;label();return}
  $('tres').className='';
  $('tres').textContent=last.key===testKey()?'Playing the last result.':'Playing the previous result. Press Generate to make it with the current settings.';
  au.currentTime=0;au.play().catch(()=>{})};
$('save').onclick=async()=>{if(!last)return;const f=$('sfmt').value,m=$('tres');let blob=last.blob;
  if(f!=='wav'){$('save').disabled=true;m.textContent='Making '+f.toUpperCase()+'...';
    const r=await fetch('/api/convert?format='+f,{method:'POST',headers:H,body:last.blob});$('save').disabled=false;
    if(!r.ok){m.textContent=(await r.json()).error;m.className='warn';return}blob=await r.blob();m.textContent=''}
  const d=new Date(),p2=n=>String(n).padStart(2,'0'),a=document.createElement('a');
  a.href=URL.createObjectURL(blob);a.download=last.name+'-'+d.getFullYear()+p2(d.getMonth()+1)+p2(d.getDate())+'-'+p2(d.getHours())+p2(d.getMinutes())+'.'+f;
  document.body.append(a);a.click();a.remove();setTimeout(()=>URL.revokeObjectURL(a.href),10000)};
refresh();setInterval(refresh,3000);

