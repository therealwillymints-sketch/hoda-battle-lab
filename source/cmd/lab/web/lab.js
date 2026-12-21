'use strict';
const $=id=>document.getElementById(id), fmt=n=>Math.round(n).toLocaleString(), node=(tag,txt,cls)=>{const el=document.createElement(tag);if(txt!==undefined)el.textContent=txt;if(cls)el.className=cls;return el};
const modes=[
 ['search','Team optimiser','Discover strong teams against known competitive teams and new rivals. My-roster candidates face opponents from the full eligible catalogue.'],
 ['counter','Find counters','Search for the strongest lineup against a specific opponent, attacking and defending.'],
 ['duel','Head-to-head','Compare two exact lineups. Both sides alternate attacking and defending.'],
 ['positions','Position optimiser','Test every unique placement of the four regular heroes, with the giant fixed.'],
 ['boss_search','Boss optimiser','Find teams that reach your damage goal reliably and quickly before the round limit.'],
 ['boss','Boss test','Measure a fixed squad’s damage, success rate and rounds to reach the boss damage goal.']
];
const slotNames=['Back left','Front left','Back right','Front right','Giant'];
let catalog=[], mode='search', a=[-1,-1,-1,-1,-1], b=[-1,-1,-1,-1,-1], boss=-1, owned={}, version='', cpus=8, state={}, display=null, busy=false, polling=false, dialogKind='', toastTimer, rankTrail=[], savedPool=null;
const own=id=>owned[catalog[id]?.ID]||0;
const hero=id=>catalog[id]?.Name||'Unknown hero';
const isBoss=()=>mode.startsWith('boss');
const pools=()=>['search','counter','boss_search'].includes(mode);
const active=()=>['running','paused'].includes(state.Status);
const option=(value,label)=>{const o=node('option',label);o.value=value;return o};
const number=id=>Number($(id).value);
function toast(msg){$('toast').textContent=msg;$('toast').hidden=false;clearTimeout(toastTimer);toastTimer=setTimeout(()=>$('toast').hidden=true,6500)}
function error(msg){$('error').textContent=msg||'';$('error').hidden=!msg;}
async function api(path,data){let opts={cache:'no-store'};if(data!==undefined){opts.method='POST';opts.body=data instanceof Blob?data:JSON.stringify(data);opts.headers={'Content-Type':data instanceof Blob?'application/zip':'application/json'}}const r=await fetch('/api/'+path,opts), v=await r.json();if(!r.ok)throw Error(v.Error||'Request failed');return v}
function dialog(title,kind){dialogKind=kind;$('dialogTitle').textContent=title;$('dialogBody').replaceChildren();if(!$('dialog').open)$('dialog').showModal();return $('dialogBody')}
$('close').onclick=()=>$('dialog').close();
function btn(txt,fn,cls){const x=node('button',txt,cls);x.type='button';x.onclick=fn;return x}
function picker(id,label,choose,giant){let button=btn('',()=>openPicker(label,choose,giant),'picker');const d=node('div');d.append(node('span',label),node('strong',hero(id)));button.append(d);return button}
function openPicker(label,choose,giant){
 const body=dialog('Choose '+label.toLowerCase(),'picker');
 const q=node('input');q.placeholder='Search name, faction, rarity, group or ability';q.setAttribute('aria-label','Search heroes');
 const lab=node('label',undefined,'check'), check=node('input');check.type='checkbox';check.checked=$('source').value==='mine';lab.append(check,document.createTextNode('Only owned heroes'));const list=node('div',undefined,'list');
 function filter(){const query=q.value.trim().toLowerCase();const cards=catalog.map((c,i)=>[c,i]).filter(([c,i])=>(giant===null||c.Giant===giant)&&(!check.checked||own(i))&&[c.Name,c.ID,c.Rarity,c.Faction,c.Ability,...(c.Groups||[])].join(' ').toLowerCase().includes(query)).sort((x,y)=>x[0].Name.localeCompare(y[0].Name));list.replaceChildren();if(!cards.length)list.append(node('p','No matching heroes.','hint'));for(const[c,i]of cards){const x=btn('',()=>{choose(i);$('dialog').close();renderTeams()});const d=node('div');d.append(node('strong',c.Name),node('small',[c.Rarity,c.Faction,c.Giant?'Giant':null].filter(Boolean).join(' · ')));if(c.Ability)d.append(node('small',c.Ability.slice(0,220)));x.append(d,node('span',own(i)?'×'+own(i):'','owned'));list.append(x)}}
 q.oninput=check.onchange=filter;body.append(q,lab,list);filter();q.focus();
}
function renderTeams(){for(const [key,team] of [['a',a],['b',b]]){$(key).replaceChildren(...team.map((id,i)=>picker(id,slotNames[i],v=>team[i]=v,i===4)));$(key).lastChild.classList.add('full')}$('bossPick').replaceChildren(picker(boss,'Boss hero',v=>boss=v,null));}
function setChoices(id,values,starting){const sel=$(id), old=sel.value;sel.replaceChildren(...starting.map(([v,l])=>option(v,l)),...values.map(v=>option(v,v)));if([...sel.options].some(x=>x.value===old))sel.value=old}
function loadRoster(raw){if(!Array.isArray(raw.heroes))throw Error('Expected a roster exporter JSON with a heroes array.');const counts={};for(const h of raw.heroes){if(typeof h.id==='string'&&h.id)counts[h.id]=(counts[h.id]||0)+1}if(!Object.keys(counts).length)throw Error('No hero IDs in roster');owned=counts;clearSavedPool();localStorage.setItem('hoda-roster-v1',JSON.stringify(counts));showRoster()}
function showRoster(){let total=Object.values(owned).reduce((x,y)=>x+y,0);let known=catalog.reduce((n,c)=>n+(owned[c.ID]||0),0);$('roster').textContent=total?'Roster · '+fmt(known):'Import roster';$('source').options[1].disabled=!known;$('roster').title=fmt(known)+' matched copies, '+fmt(total-known)+' unmatched';if(!known&&$('source').value==='mine')$('source').value='all';updateCount()}
function pool(ignoreOwnership=false){if(savedPool&&$('source').value==='saved')return (ignoreOwnership&&savedPool.OppPool?.length?savedPool.OppPool:savedPool.Pool).slice();return catalog.map((c,i)=>[c,i]).filter(([c,i])=>{if(!ignoreOwnership&&$('source').value==='mine'&&!own(i))return false;if(c.Giant&&$('anyGiant').checked)return true;if($('screen').checked&&c.Screened)return false;const r=$('rarity').value;if(r==='bronze'&&!['Common','Uncommon'].includes(c.Rarity))return false;if(r&&r!=='bronze'&&r!==c.Rarity)return false;const f=$('faction').value;if(f&&!c.Faction.split('/').includes(f)&&c.Faction!==f)return false;const g=$('group').value;if(g&&!(c.Groups||[]).includes(g))return false;return true}).map(([,i])=>i)}
function updateCount(){if(!catalog.length)return;let p=pool(),regular=p.filter(i=>!catalog[i].Giant).length;$('count').textContent=fmt(regular)+' regular heroes · '+fmt(p.length-regular)+' giants eligible'+(savedPool&&$('source').value==='saved'?' · saved restrictions':'');}
function switchMode(m){mode=m;for(const x of $('modes').children)x.classList.toggle('active',x.dataset.mode===m);const t=modes.find(x=>x[0]===m);$('modeTitle').textContent=t[1];$('help').textContent=t[2];$('poolControls').hidden=!pools();$('squadA').hidden=pools();$('squadB').hidden=!['counter','duel','positions'].includes(mode);$('bossBox').hidden=!isBoss();$('buffHelp').textContent=isBoss()?'Applies to matching heroes in your squad. Boss stats are set above.':'Applies to matching heroes on both sides.';$('start').textContent=pools()?'Start optimisation':'Run simulation';updateCount()}
for(const [m,title] of modes){const x=btn(title,()=>{if(active())return toast('Stop or complete the current run before changing modes.');clearSavedPool();switchMode(m)});x.dataset.mode=m;$('modes').append(x)}
const extra=node('label',undefined,'check'), ag=node('input');ag.type='checkbox';ag.id='anyGiant';extra.append(ag,document.createTextNode('Allow any giant (ignore event filters)'));$('count').before(extra);
function clearSavedPool(){if($('source').value==='saved')$('source').value=savedPool?.Copies&&Object.keys(owned).length?'mine':'all';savedPool=null;$('source').options[2].disabled=true;$('source').options[2].hidden=true;}
for(const key of ['source','rarity','faction','group','screen','anyGiant'])$(key).onchange=()=>{clearSavedPool();updateCount()};
for(const key of ['duplicates','distinct'])$(key).onchange=updateCount;
$('roster').onclick=()=>{const d=dialog('Your roster','roster');d.append(node('p',$('roster').title||'Load your latest roster export to restrict searches to your available copies.','hint'),btn('Import roster JSON',()=>$('file').click(),'primary'),btn('Use bundled roster snapshot',async()=>{try{loadRoster(await api('owned'));$('source').value='mine';updateCount();$('dialog').close();toast('Bundled roster loaded.')}catch(e){toast(e.message)}}),btn('Clear saved roster',()=>{owned={};clearSavedPool();localStorage.removeItem('hoda-roster-v1');showRoster();$('dialog').close()}))};
$('file').onchange=async()=>{try{const f=$('file').files[0];if(f){loadRoster(JSON.parse(await f.text()));$('source').value='mine';updateCount();$('dialog').close();toast('Roster imported successfully.')}}catch(e){toast(e.message)}finally{$('file').value=''}};
function idOf(id){return catalog.findIndex(c=>c.ID==='UNIT_'+id)}
function teamOf(ids){return ids.map((id,i)=>{const v=idOf(id);return v>=0?v:catalog.findIndex(c=>c.Giant===(i===4))})}
async function refreshCatalog(){let ids=old=>old.map(i=>catalog[i]?.ID),aa=ids(a),bb=ids(b),oldBoss=catalog[boss]?.ID;const v=await api('catalog');catalog=v.Cards;version=v.Version;cpus=v.CPUs;const remap=(old,defs)=>old.every(Boolean)?old.map((id,i)=>{let k=catalog.findIndex(c=>c.ID===id);return k>=0?k:defs[i]}):defs;
 a=remap(aa,teamOf(['DIVINEVIVIENNE','IRONBULL','DIVINEVIVIENNE','SPIRITOFCOLE','SUNDERMOUNTVARTERRAL']));b=remap(bb,teamOf(['REDLYRIUMBARTRAND','TRANQUILMADDOX','REDLYRIUMIRONBULL','SABOTEURMARIANHAWKE','HAKKONWINTERSBREATH']));boss=catalog.findIndex(c=>c.ID===oldBoss);if(boss<0)boss=Math.max(0,idOf('GREATERRAGEDEMON'));
 const uniq=arr=>[...new Set(arr)].filter(Boolean).sort();let groups=uniq(catalog.flatMap(c=>c.Groups||[])),factions=uniq(catalog.flatMap(c=>c.Faction.split('/')));setChoices('rarity',uniq(catalog.map(c=>c.Rarity)),[['','All rarities'],['bronze','Common + Uncommon']]);setChoices('faction',factions,[['','All factions']]);setChoices('group',groups,[['','All groups']]);setChoices('buff',uniq([...catalog.map(c=>c.Faction),...groups]),[['','No bonus'],['All','All heroes']]);$('workers').max=Math.min(128,cpus);$('version').textContent=fmt(catalog.length)+' heroes · Data '+version+' · Battle Lab 1.3';renderTeams();showRoster();}
function config(){let p=pools()?pool():[];let copies=pools()&&$('source').value==='saved'?savedPool?.Copies||null:pools()&&$('source').value==='mine'?Object.fromEntries(p.map(i=>[i,own(i)])):null;return {Mode:mode,A:a.slice(),B:b.slice(),Pool:p,OppPool:mode==='search'?pool(true):null,Copies:copies,Duplicates:$('duplicates').checked,Distinct:$('distinct').checked,Battles:number('battles'),Workers:number('workers'),Seed:number('seed'),Boss:boss,HP:number('hp'),Power:number('power'),Target:number('target'),Rounds:number('rounds'),Immune:$('immune').checked,Buff:$('buff').value,PowerPct:$('buff').value?number('powerPct'):0,HealthPct:$('buff').value?number('healthPct'):0}}
function loadConfig(c){clearSavedPool();switchMode(c.Mode);if(pools()&&c.Pool?.length){savedPool={Pool:c.Pool.slice(),OppPool:c.OppPool?.slice()||[],Copies:c.Copies||null};$('source').options[2].disabled=false;$('source').options[2].hidden=false;$('source').value='saved';updateCount()}a=c.A.slice();b=c.B.slice();boss=c.Boss;for(const [id,key]of [['battles','Battles'],['workers','Workers'],['seed','Seed'],['hp','HP'],['power','Power'],['target','Target'],['rounds','Rounds'],['powerPct','PowerPct'],['healthPct','HealthPct']])if(c[key]!==undefined&&(c[key]>0||['PowerPct','HealthPct'].includes(key)))$(id).value=c[key];$('buff').value=c.Buff||'';$('immune').checked=c.Immune;$('duplicates').checked=c.Duplicates;$('distinct').checked=c.Distinct;renderTeams()}
$('setup').onsubmit=async e=>{e.preventDefault();if(busy||active())return;busy=true;display=null;rankTrail=[];error('');$('start').disabled=true;try{let c=config();await api('start',c);await poll()}catch(e){error(e.message)}finally{busy=false;$('start').disabled=active()}};
async function command(cmd){if(busy)return;busy=true;try{await api(cmd,{});await poll()}catch(e){error(e.message)}finally{busy=false}}
$('pause').onclick=()=>command(state.Status==='paused'?'resume':'pause');$('stop').onclick=()=>command('stop');
function duration(seconds){if(!Number.isFinite(seconds)||seconds<0)return '—';let s=Math.ceil(seconds);return s>=3600?Math.floor(s/3600)+'h '+Math.floor(s%3600/60)+'m':s>=60?Math.floor(s/60)+'m '+s%60+'s':s+'s'}
function rows(s){const list=$('rows');list.replaceChildren();let c=s.Config||{},bossMode=c.Mode?.startsWith('boss'),rr=s.Rows||[];$('resultTitle').textContent=c.Mode==='counter'?'Counter rankings':display?'Past results':bossMode?'Boss results':'Live rankings';$('export').disabled=!rr.length;$('counterTarget').hidden=c.Mode!=='counter';$('counterTarget').textContent=c.Mode==='counter'?'Against: '+c.B.map(hero).join(' / '):'';$('backRankings').hidden=!rankTrail.length;$('backRankings').disabled=active();$('resultHelp').textContent=rr.length?(bossMode?'Ranked by success rate, speed of successful runs, then average damage.':'Win rate includes attacks and defences. Final optimiser rankings use a shared test panel.'):'Your tested teams will appear here.';
 if(!rr.length){const empty=node('div',undefined,'empty');empty.append(node('strong','Ready for battle'),node('p','Choose a mode and simulation budget to begin. Every result comes from the combat engine.'));list.append(empty);return}
 for(const [i,r]of rr.entries()){const el=node('div',undefined,'rank'),team=node('div',undefined,'team'),score=node('div',undefined,'score');for(const [label,idx]of [['Back row',[0,2]],['Front row',[1,3]],['Giant',[4]]]){const d=node('div');d.append(node('small',label));for(const k of idx)d.append(node('span',hero(r.Team[k])));team.append(d)}
 if(bossMode){score.append(node('b',(100*r.Wins/r.Battles).toFixed(1)+'%'),node('div',fmt(r.Damage)+' avg dmg','hint'),node('div',r.Wins?r.Rounds.toFixed(2)+' rounds to goal':'Goal not reached','hint'))}else{score.append(node('b',(100*r.Wins/r.Battles).toFixed(1)+'%'),node('div',fmt(r.Attack)+' atk · '+fmt(r.Defense)+' def wins','hint'))}
 score.append(node('div',fmt(r.Battles)+' battles','hint'));const actions=node('div',undefined,'rank-actions');if(!bossMode){actions.append(btn('Counters',()=>openCounters(s,r.Team.slice(),i+1),'soft counter-button'))}if(!active())actions.append(btn('Use team',()=>{loadConfig(c);a=r.Team.slice();clearSavedPool();switchMode(bossMode?'boss':'duel');display=null;rankTrail=[];renderTeams();render(state);window.scrollTo({top:0,behavior:'smooth'})},'soft'));score.append(actions);el.append(node('div',String(i+1),'num'),team,score);list.append(el)}
}
function render(s){const r=display||s,c=r.Config||{},done=r.Done||0,total=c.Battles||number('battles'),speed=r.Elapsed>0?done/r.Elapsed:0,percent=Math.min(100,total?done/total*100:0);$('done').textContent=fmt(done);$('rate').textContent=speed?fmt(speed):'—';$('eta').textContent=r.Status==='running'&&speed?duration((total-done)/speed):r.Status==='complete'?'Done':'—';$('progress').style.width=percent+'%';$('total').textContent=fmt(total)+' requested battles';$('percent').textContent=percent.toFixed(1)+'%';$('status').textContent=display?'History · '+r.Status:r.Status==='running'?(r.Reranking?'Finalist retesting':'Running'):r.Status==='paused'?'Paused · checkpoint saved':r.Status==='complete'?'Completed':r.Status==='stopped'?'Stopped':r.Status==='error'?'Error':'Ready';$('pause').hidden=!active();$('pause').textContent=s.Status==='paused'?'Resume':'Pause';$('stop').hidden=!active();$('inputs').disabled=active()||!catalog.length;$('start').disabled=active()||busy||!catalog.length;if(s.Error)error(s.Error);rows(r)}
async function poll(){if(polling)return;polling=true;try{const v=await api('state');if(v.Version!==version){rankTrail=[];display=null;clearSavedPool();await refreshCatalog();}let prev=state.Status;state=v;if(active()&&prev!==v.Status&&v.Config?.Mode&&!display)loadConfig(v.Config);render(v)}catch(e){$('status').textContent='Disconnected';error('Local engine unavailable: '+e.message)}finally{polling=false}}
$('export').onclick=()=>{const s=display||state;const quote=v=>'"'+String(v??'').replaceAll('"','""')+'"';let cols=['Rank',...slotNames,'Battle count','Wins','Win rate','Attack wins','Defence wins','Average damage','Rounds on wins','Mode','Version','Seed'];let csv=[cols,...(s.Rows||[]).map((r,i)=>[i+1,...r.Team.map(hero),r.Battles,r.Wins,r.Wins/r.Battles,r.Attack,r.Defense,r.Damage,r.Rounds,s.Config.Mode,s.Version,s.Config.Seed])].map(r=>r.map(quote).join(',')).join('\r\n');let u=URL.createObjectURL(new Blob([csv],{type:'text/csv'})),link=node('a');link.href=u;link.download='HoDA-'+s.Config.Mode+'-'+s.Config.Seed+'.csv';link.click();setTimeout(()=>URL.revokeObjectURL(u),1000)};
$('history').onclick=async()=>{try{let h=await api('history'),d=dialog('Simulation history','history');if(!h.length)d.append(node('p','No completed or stopped runs yet.','hint'));for(const r of h){let d1=node('div',undefined,'panel section stack tight');d1.append(node('strong',modes.find(m=>m[0]===r.Config.Mode)?.[1]||r.Config.Mode),node('small',new Date(r.Time).toLocaleString()+' · '+fmt(r.Done)+' battles · '+r.Version));if(r.Rows?.length)d1.append(node('p',r.Rows[0].Team.map(hero).join(' / ')));d1.append(btn('View results',()=>{if(active())return toast('Finish or stop the active run first.');display=r;rankTrail=[];$('dialog').close();render(state)}));d.append(d1)}d.append(btn('Return to live results',()=>{display=null;rankTrail=[];$('dialog').close();render(state)}))}catch(e){toast(e.message)}};
async function updateDialog(){let d=dialog('Game data & versions','updates');d.append(node('p','Loading version details…','hint'));try{let v=await api('update/status');d.replaceChildren();let msg=node('p',v.Message,'hint');d.append(node('strong','Installed: '+v.Version),node('small','Available: '+(v.Available||'Not checked')+' · Previous: '+(v.Previous||'None')),msg,node('p','The updater retrieves compatible combat-data JSON from the community backend. It does not replace engine code. Older data can be restored.','hint'));const label=node('label',undefined,'check'),check=node('input');check.type='checkbox';check.checked=v.Auto;label.append(check,document.createTextNode('Automatically check and install compatible data on launch'));d.append(label);let controls=[];async function action(key,body={}){if(active())return toast('Stop or finish the active run first.');controls.forEach(x=>x.disabled=true);msg.textContent='Working…';try{let out=await api('update/'+key,body);if(out.Version!==version){display=null;await refreshCatalog();await poll()}toast(out.Message);await updateDialog()}catch(e){msg.textContent=e.message;controls.forEach(x=>x.disabled=false);check.checked=v.Auto}}
 check.onchange=()=>action(check.checked?'enable':'disable');controls.push(check);let f=node('input');f.type='file';f.accept='.zip';f.hidden=true;f.onchange=()=>{if(f.files[0])action('import',f.files[0])};for(const [txt,key,off] of [['Check for latest data','check',false],['Install downloaded version','install',!v.Available],['Restore previous version','rollback',!v.Previous]]){const x=btn(txt,()=>action(key));x.disabled=off;controls.push(x);d.append(x)}let u=btn('Import compatible game-data ZIP',()=>f.click());controls.push(u);d.append(u,f);if(active()){controls.forEach(x=>x.disabled=true);d.append(node('p','Finish or stop the current run to change game data.','hint'))}}catch(e){d.replaceChildren(node('p',e.message,'error'))}}
$('updates').onclick=updateDialog;
if(typeof window.labCheckAppUpdate==='function'){
 const b=$('appUpdates'); b.hidden=false;
 b.onclick=()=>{if(active())return toast('Stop or finish the simulation before installing an app update.');window.labCheckAppUpdate().catch(e=>toast(String(e)))};
 window.addEventListener('lab-app-update',e=>{b.textContent=e.detail.available?'Update available':'App updates';b.disabled=!!e.detail.busy;if(e.detail.message)toast(e.detail.message)});
}
$('backRankings').onclick=()=>{if(active()||!rankTrail.length)return;display=rankTrail.pop();render(state);window.scrollTo({top:0,behavior:'smooth'})};
function copySnapshot(s){return JSON.parse(JSON.stringify(s))}
function showCounterRanking(source,result){
 if(active()){toast('Finish or stop the active simulation first.');return}
 rankTrail.push(copySnapshot(source));display=copySnapshot(result);$('dialog').close();render(state);window.scrollTo({top:0,behavior:'smooth'});
}
function counterOptions(c){
 const all=catalog.map((_,i)=>i),eligible=(c.OppPool?.length?c.OppPool:c.Pool?.length?c.Pool:all).slice();
 const options=[];
 if(c.Pool?.length)options.push({value:'original',label:'Original candidate pool'+(c.Copies?' (saved roster)':''),pool:c.Pool.slice(),copies:c.Copies||null,allEligible:eligible});
 if(!c.Pool?.length||c.OppPool?.length)options.push({value:'eligible',label:c.Pool?.length?'All eligible heroes (same event pool)':'Full catalogue',pool:eligible,copies:null,allEligible:eligible});
 const mine=eligible.filter(i=>own(i)>0);
 if(mine.length)options.push({value:'mine',label:'My current roster'+(c.Pool?.length?' (eligible pool)':''),pool:mine,copies:Object.fromEntries(mine.map(i=>[i,own(i)])),allEligible:eligible});
 if(c.Pool?.length&&eligible.length!==all.length)options.push({value:'all',label:'Full catalogue (ignore original pool restrictions)',pool:all,copies:null,allEligible:all});
 return options;
}
function sameBonus(c,d){return (c.Buff||'')===(d.Buff||'')&&(c.PowerPct||0)===(d.PowerPct||0)&&(c.HealthPct||0)===(d.HealthPct||0)}
function legalInOriginal(c,t){
 if(!c.Pool?.length)return null;
 const eligible=new Set(c.Pool),used={};
 for(const id of t){if(!eligible.has(id))return false;used[id]=(used[id]||0)+1;if(c.Copies&&used[id]>(c.Copies[id]||0))return false;if(!c.Duplicates&&used[id]>1)return false}return true;
}
function counterTeamCard(t){
 const d=node('div',undefined,'team counter-formation');
 for(const [label,idx]of [['Back row',[0,2]],['Front row',[1,3]],['Giant',[4]]]){
  const group=node('div');group.append(node('small',label));for(const k of idx)group.append(node('span',hero(t[k])));d.append(group);
 }return d;
}
async function openCounters(source,target,rank){
 const body=dialog('Counters to team #'+rank,'counters'),c=source.Config||{};
 body.append(counterTeamCard(target));
 const scope=counterOptions(c),s=node('select');s.id='counterScope';
 for(const x of scope)s.append(option(x.value,x.label));
 const scopeLabel=node('label','Candidate pool');scopeLabel.append(s);
 const budget=node('input');budget.id='counterBudget';budget.type='number';budget.min=2048;budget.max=1000000000;budget.step=2;budget.value=String(Math.min(1000000,Math.max(100000,c.Battles||100000))&~1);
 const budgetLabel=node('label','Total battles');budgetLabel.append(budget);
 const duplicate=node('input');duplicate.type='checkbox';duplicate.checked=c.Pool?.length?!!c.Duplicates:true;
 const dupLabel=node('label',undefined,'check');dupLabel.append(duplicate,document.createTextNode('Allow duplicate heroes'));
 const grid=node('div',undefined,'grid');grid.append(scopeLabel,budgetLabel);
 const m=node('p',c.Buff?'Event bonus: '+c.Buff+' · +'+c.PowerPct+'% power · +'+c.HealthPct+'% health':'No event bonus · same fixed five-slot opponent.','hint');
 const count=node('p','','hint'), runError=node('p','','error');
 function selection(){return scope.find(x=>x.value===s.value)||scope[0]}
 function info(){const x=selection();const reg=x.pool.filter(i=>!catalog[i].Giant).length;count.textContent=fmt(reg)+' regular heroes · '+fmt(x.pool.length-reg)+' giants · '+Math.max(1,Math.min(cpus,number('workers')||cpus))+' workers'}
 s.onchange=info;info();
 const run=btn('Run counter search',async()=>{
  if(active()||busy)return toast('Finish or stop the active run first.');
  const n=Number(budget.value);
  if(!Number.isSafeInteger(n)||n<2048||n>1000000000||n%2)return runError.textContent='Enter an even battle budget from 2,048 to 1,000,000,000.';
  const x=selection();
  let cfg={...c,Mode:'counter',A:[-1,-1,-1,-1,-1],B:target.slice(),Pool:x.pool.slice(),OppPool:x.allEligible.slice(),Copies:x.copies,Duplicates:duplicate.checked,Distinct:false,Battles:n,Workers:Math.max(1,Math.min(cpus,128,number('workers')||cpus)),Seed:number('seed')||2026};
  busy=true;run.disabled=true;runError.textContent='';
  try{await api('start',cfg);rankTrail.push(copySnapshot(source));display=null;error('');loadConfig(cfg);$('dialog').close();await poll();window.scrollTo({top:0,behavior:'smooth'})}
  catch(e){runError.textContent=e.message}
  finally{busy=false;run.disabled=false;$('start').disabled=active()}
 },'primary');
 if(active()){run.disabled=true;body.append(node('p','An existing run is active. Finish or stop it before starting another search. Saved counters are still available below.','hint'))}
 body.append(grid,dupLabel,m,count,run,runError);
 const results=node('div',undefined,'counter-saved stack');
 results.append(node('h3','Saved counter searches'),node('p','Loading saved matchups…','hint'));body.append(results);
 try{
  let saved=await api('counters?team='+target.join(','));
  if(dialogKind!=='counters'||!$('dialog').open||!Array.from(body.children).includes(results))return;
  results.replaceChildren(node('h3','Saved counter searches'));
  if(!saved.length){results.append(node('p','None yet. Run a search above to discover counters to this exact formation.','hint'));return}
  saved.sort((a,b)=>Number(b.Version===version&&sameBonus(c,b.Config))-Number(a.Version===version&&sameBonus(c,a.Config))||Number(b.Status==='complete'&&b.Reranking)-Number(a.Status==='complete'&&a.Reranking)||b.Done-a.Done);
  for(const result of saved){
   const best=result.Rows[0],same=result.Version===version&&sameBonus(c,result.Config),card=node('div',undefined,'saved-matchup stack tight');
   const header=node('div',undefined,'flex spread wrap');
   header.append(node('strong',best?(100*best.Wins/best.Battles).toFixed(1)+'% best win rate':'No results','counter-win'),node('small',result.Status==='complete'&&result.Reranking?'Retested finalists':'Provisional / limited evaluation'));
   card.append(header,node('p',(same?'Matching combat settings':'Different data version or event bonus')+' · '+fmt(result.Done)+' total battles · '+(result.Config.Copies?'Owned pool':'Open pool')+' · '+fmt(result.Config.Pool?.length||0)+' candidates','hint'));
   if(best){
    const allowed=legalInOriginal(c,best.Team);
    card.append(counterTeamCard(best.Team),node('small',fmt(best.Wins)+' wins / '+fmt(best.Battles)+' finalist battles'+(best.Wins*2<=best.Battles?' · no majority-win counter found':'')));
    if(allowed!==null)card.append(node('small',allowed?'Best result fits original candidate pool.':'Best result is outside original candidate pool or copy limits.'));
   }
   const view=btn('View all counters',()=>showCounterRanking(source,result),'soft');view.disabled=active();card.append(view);results.append(card);
  }
 }catch(e){results.replaceChildren(node('h3','Saved counter searches'),node('p',e.message,'error'))}
}

async function boot(){try{await refreshCatalog();$('workers').value=Math.min(16,cpus);let stored=localStorage.getItem('hoda-roster-v1');if(stored){try{owned=JSON.parse(stored)||{}}catch{}}else{try{loadRoster(await api('owned'))}catch{}}showRoster();switchMode('search');await poll();setInterval(poll,700)}catch(e){error(e.message);$('status').textContent='Connection failed'}}
boot();
