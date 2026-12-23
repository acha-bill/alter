const stage=$('stage'),atlas=$('atlas'),terrain=$('terrain'),journal=$('journal');
const esc=s=>String(s).replaceAll('&','&amp;').replaceAll('<','&lt;').replaceAll('>','&gt;').replaceAll('"','&quot;');
const looks=['Sprout','Fold','Orbit'];
const voices=['Warm encourager','Quiet observer','Playful sidekick','Straight shooter','Curious explorer','Practical planner'];
const samples=['We’ll take this at your pace.','I’ll notice the little things you have in common.','You bring the curiosity. I’ll do the legwork.','I’ll tell you what fits and what doesn’t.','Shall we try somewhere unexpected?','I’ll check the details before we make plans.'];
const plans=[
 {site:3,goal:'Find a beginner tennis partner',person:'Daniel',activity:'play tennis',fact:'He’s learning too and prefers relaxed rallies.',question:'whether he’d like to play singles',where:'which court works for him'},
 {site:2,goal:'Meet someone over coffee',person:'Maya',activity:'meet for coffee',fact:'She likes small cafés and long conversations about books.',question:'whether she’d prefer to meet one-on-one',where:'which café she likes'},
 {site:9,goal:'Find a sketching buddy',person:'Sam',activity:'sketch outdoors',fact:'They’re new to drawing and enjoy sketching city streets.',question:'whether they’d like to draw as a pair',where:'where they’d like to sketch'}
];
const rhythms=['Just the two of us','A small group','I’m open to either'];
// Mid-sentence wording. Day names keep their capital letter.
const timeText=()=>times[time].replace('Weekday','weekday');
const times=['Saturday mornings','Weekday evenings','Sunday afternoons'];
const profiles=['The quiet adventurer','The circle builder','The curious wanderer'];
const descriptions=['You’d rather get to know one person well than work a room. A shared plan might make that first hello easier.','You like having a few people around to keep a conversation moving. A small gathering could be a good place to begin.','You’re open to seeing where a conversation goes. You might like trying something familiar with someone new.'];
const skippedSummary='You skipped the questions. Choose the companion you like, and we’ll learn as we go.';
let opener=-1,support=-1,human='',name='',pace=-1,goal=-1,time=-1,look=0,voice=0,summary='',saved=false,asked=false,screen='';
// Saved by store.js. Steps 0–2 are the questions, then greet, reveal, meet, naming, privacyReview and plan.
let demoStep=0,worldEntered=false;
// A level for each detail, defined in intention.js. Null means every default applies.
let privacy=null;
const pet=(i=look,cls='pet')=>`<svg class="${cls}" viewBox="0 0 160 160" aria-label="${looks[i]}"><use href="#${['pip','tuck','orb'][i]}"/></svg>`;
const btn=(text,fn,cls='primary')=>`<button class="${cls}" onclick="${fn}">${text}</button>`;
function show(id,html,back=null,cls=''){
 screen=id;
 document.body.className=id==='welcome'?'welcome':atlas.hidden?'':'world';
 $('back').hidden=!back;$('back').onclick=back;
 $('book').hidden=!name||!['plan','map'].includes(id);
 $('reset').hidden=id==='welcome';
 stage.innerHTML=`<section class="${cls}" tabindex="-1">${html}</section>`;
 stage.firstChild.focus({preventScroll:true});window.scrollTo(0,0);
 demoStep={hello:3,reveal:4,meet:5,custom:5,name:6,privacy:7,plan:8}[id]??demoStep;
 if(id!=='welcome')saveDemo();
}
/** Asks first, because restarting deletes everything the visitor entered. */
function restart(){
 if(!hasChoices())return startOver();
 journal.innerHTML=`<h2>Delete everything and restart?</h2><p>This deletes your name, answers, private notes, companion, privacy settings, plan and any demo discoveries from this browser. You can’t undo it.</p>${btn('Delete and restart','startOver()')}<div style="margin-top:10px">${btn('Keep everything','journal.close()','skip')}</div>`;
 openJournal()
}
// Blocked storage never held a copy, so the reload alone forgets the choices.
function startOver(){clearDemo();location.reload()}
function openJournal(){if(!journal.open)journal.showModal()}
const steps=['the personality check','the personality check','the personality check','your name','your results','meeting your companion','naming your companion','your privacy review','choosing an activity and time'];
function welcomeBack(){
 const next=worldEntered?'Continue to return to the World.':`Next up: ${steps[demoStep]}.`;
 show('welcome',`<h1>Welcome back${human?',<br><em>'+esc(human)+'</em>':''}</h1><p>We kept your choices${name?' and '+esc(name):''} in this browser only. ${next}</p>${btn(name?'Continue with '+esc(name):'Continue setup','resume()')}${btn('Start over','restart()','skip')}<p style="font-size:14px;margin-top:0">Starting over deletes your saved choices. We’ll ask you to confirm.</p>`,null,'intro')
}
function resume(){
 if(worldEntered)return enterWorld();
 if(demoStep<3)return question(demoStep);
 [greet,reveal,meet,naming,privacyReview,plan][demoStep-3]()
}
function intro(){
 show('welcome',`<h1>Your world is<br><em>about to grow.</em></h1><p>Answer three quick questions about your personality. We’ll use your answers to match you with an AI companion.</p>${btn('Start personality check','question(0)')}`,null,'intro')
}
function greet(){
 show('hello',`<small class="kicker">Personality check complete</small><h1>What should your companion call you?</h1><p>A nickname is fine. Next, see what we learned about you.</p><form onsubmit="event.preventDefault();human=this.elements.first.value.trim();reveal()"><input name="first" aria-label="Your name" maxlength="28" autocomplete="off" placeholder="Your name" value="${esc(human)}"><button class="primary">See my results</button></form>${btn('Skip for now',"human='';reveal()",'skip')}`,()=>question(2))
}
function question(n){
 demoStep=n;
 const titles=['When you meet someone new, what feels most comfortable?',pace===1?'How do you join a group conversation?':'How do you usually start a conversation?', 'What would help you take the first step?'];
 const options=[rhythms,['I break the ice with a joke','I listen until I find a connection','I ask a question'],['A little encouragement','A clear plan','A fresh idea']][n];
 show('question',`<small class="kicker">Personality check · 0${n+1} / 03</small><h1>${titles[n]}</h1>${n===0?'<p>Imagine a conversation that comes easily.</p>':''}<div class="choices">${options.map((x,i)=>btn(x,'answer('+n+','+i+')','choice')).join('')}</div>${btn('Skip this question','answer('+n+',-1)','skip')}`,n?()=>question(n-1):intro)
}
function answer(n,i){
 if(n===0){pace=i;look=[1,0,2][i]??0;voice=[1,2,4][i]??0}
 if(n===1)opener=i;
 if(n===2)support=i;
 if(n<2)return question(n+1);
 voice=[0,5,4][support]??[2,1,4][opener]??voice;
 summary=[descriptions[pace],['Humour helps you break the ice.','You listen for common ground before jumping in.','You start with curiosity.'][opener],['You appreciate a gentle nudge.','Knowing the plan helps you feel ready.','An unexpected idea can get you moving.'][support]].filter(Boolean).join(' ')||skippedSummary;
 greet()
}
function reveal(){
 show('reveal',`<div class="seal"><svg viewBox="0 0 100 100"><rect width="100" height="100" fill="#efaa85"/><circle cx="55" cy="44" r="23" fill="#ffedb8"/><path d="M0 50Q33 34 70 66T110 52V100H0" fill="#8c849b"/><path d="M0 79Q47 76 100 44V100H0" fill="#345c68"/><path d="M0 68Q42 64 104 96V100H0" fill="#203847"/></svg></div><small class="kicker">A first impression · Private</small><h1>${profiles[pace]||'A fresh start'}</h1><p id="reflection">${esc(summary)}</p>${btn('Change this','editSummary()','skip')}${btn('Meet your companion','meet()')}`,greet,'paper')
}
function editSummary(){
 journal.innerHTML=`<form onsubmit="event.preventDefault();summary=this.elements.notes.value.trim();journal.close();reveal()"><label for="notes">How would you describe yourself?</label><textarea id="notes" name="notes" maxlength="300" required>${esc(summary)}</textarea><button class="primary">Save my words</button></form>`;openJournal()
}
function meet(){
 show('meet',`<small class="kicker">Your companion · ${voices[voice]}</small>${pet()}<h1>${human?'Hello, '+esc(human)+'!':'Hello there!'}</h1><p>${pace===0?'You like getting to know one person at a time. I can help with that first hello.':pace===1?'I hear you like a little company. I can look for people who’d enjoy meeting in a small group.':'I’d love to explore with you. We can decide where to go together.'}</p><p class="sample">“${samples[voice]}”</p>${btn('Give me a name','naming()')}${btn('Change my look or personality','customize()','skip')}`,reveal)
}
function customize(){
 show('custom',`<h2>Make me yours</h2><p>Choose a look and hear how I’d help. Any personality works with any look, and you can change both later.</p>${lookChoices('form')}${choices('style','Personality',voices,voice)}<p class="sample" id="sample" aria-live="polite">${samples[voice]}</p>${btn('That feels right','meet()')}`,meet,'paper')
}
function lookChoices(id){
 return `<div class="line" id="${id}" role="group" aria-label="Look" data-index="${look}">${looks.map((x,i)=>`<button aria-pressed="${look===i}" onclick="pick(this,${i})">${pet(i,'').replace(/aria-label="[^"]*"/,'aria-hidden="true"')}${x}</button>`).join('')}</div>`
}
function naming(){
 show('name',`${pet()}<h1>What would you like to call me?</h1><p>Pick a name that feels like ours. You can change it later.</p><form novalidate onsubmit="event.preventDefault();setAgentName(this.elements.nickname.value)">${nameField('Agent name')}<button class="primary">That’s your name</button></form>`,meet)
}
function nameField(label){
 return `<input aria-label="${label}" name="nickname" maxlength="24" autocomplete="off" value="${esc(name)}" placeholder="Give me a name" aria-describedby="name-error" oninput="nameError(this,'')"><p id="name-error" role="alert" style="font-weight:650;margin:10px 0 0"></p>`
}
function nameError(input,message){
 input.setAttribute('aria-invalid',String(!!message));
 input.style.borderColor=message?'#c8431f':'';input.style.borderWidth=message?'2px':'';
 input.form.querySelector('#name-error').textContent=message
}
/** Returns the trimmed name, or '' after showing why it was rejected. */
function readName(input){
 const value=cleanName(input.value);
 if(!value){nameError(input,'Type at least one letter, number or symbol for my name.');input.focus()}
 return value
}
function markChoice(button){
 for(const b of button.parentElement.children)b.setAttribute('aria-pressed',String(b===button))
}
function pick(button,i){
 markChoice(button);
 const group=button.parentElement;
 group.dataset.index=i;
 if(group.id==='style'){
  voice=i;$('sample').textContent=samples[i];saveDemo();
 }else if(group.id==='form'){
  look=i;saveDemo();
 }else if(group.id==='new-style'){
  $('new-sample').textContent=samples[i];
 }
}
function choices(id,title,items,index){
 return `<fieldset><legend>${title}</legend><div class="picks" id="${id}" data-index="${index}">${items.map((x,i)=>`<button aria-pressed="${i===index}" onclick="pick(this,${i})">${x}</button>`).join('')}</div></fieldset>`
}
function notebook(){
 journal.innerHTML=`<button class="close" aria-label="Close" onclick="journal.close()">×</button><small>Private · This demo only</small><h2>My notebook</h2><label for="memory">What I remember about you</label><textarea id="memory" maxlength="300">${esc(summary)}</textarea>${choices('rhythm','How you like to meet',[...rhythms,'No preference'],pace<0?3:pace)}<p>${saveDemo()?'Saved notes stay in this browser until you choose Restart.':'This browser is blocking storage, so your notes last until you reload or close this page.'}</p>${btn('Save changes','saveNotes()')}<div style="margin-top:10px">${btn('Save, then change my name or look','saveNotes();openCompanionSettings()','skip')}${btn('Save, then review who can see this','saveNotes();openPrivacy()','skip')}</div>`;
 openJournal()
}
/** Renames the companion or changes its look and personality. Nothing changes until Save. */
function openCompanionSettings(){
 if(!name)return;
 journal.innerHTML=`<button class="close" aria-label="Close without saving" onclick="journal.close()">×</button><h2>Change ${esc(name)}</h2><form novalidate onsubmit="event.preventDefault();saveCompanion(this)"><label for="new-name">Name</label>${nameField('Companion name').replace('<input','<input id="new-name"')}</form><p style="font-weight:650;font-size:15px;margin:15px 0 7px">Look</p>${lookChoices('new-form')}${choices('new-style','Personality',voices,voice)}<p class="sample" id="new-sample" aria-live="polite">${samples[voice]}</p><p>Personality changes how I talk. It never changes the facts I share or what I’m allowed to do.</p>${btn('Save changes',"saveCompanion(journal.querySelector('form'))")}`;
 openJournal();journal.scrollTop=0
}
function saveCompanion(form){
 const value=readName(form.elements.nickname);if(!value)return;
 name=value;look=Number($('new-form').dataset.index);voice=Number($('new-style').dataset.index);
 saveDemo();journal.close();refreshCompanion()
}
/** Redraws the companion on the island and in the open panel. */
function refreshCompanion(){
 if(screen==='plan')return plan();
 if(!worldEntered)return;
 $('traveler').innerHTML=pet(look,'');window.setMotion?.(lastMotion);
 // A walk redraws its own panel when it ends, so never interrupt it.
 if(mode==='moving')return;
 const tab=document.documentElement.dataset.demoTab;
 if(tab==='world')renderWorldTab();else renderDemoTab(tab)
}
function saveNotes(){
 summary=$('memory').value.trim();pace=Number($('rhythm').dataset.index);if(pace===3)pace=-1;
 saveDemo();journal.close();if(screen==='map'&&mode==='feedback')feedback()
}
let scale=1,cx=0,cy=0,x=420,y=498,mode='',frame=0,destination=0;
function camera(){
 const w=innerWidth,h=innerHeight;
 scale=Math.max(.48,Math.min(1.85,scale));
 cx=Math.max(0,Math.min(1500,cx));cy=Math.max(0,Math.min(1080,cy));
 terrain.style.transform=`translate(${w/2-cx*scale}px,${h*.39-cy*scale}px) scale(${scale})`;
 terrain.style.setProperty('--label',Math.min(1.48,1/scale));
 window.syncIsland?.(x,y);
 $('traveler').style.left=x+'px';$('traveler').style.top=y+'px'
}
function follow(){cx=x;cy=y;camera()}
function zoom(f){scale*=f;camera()}
function enterWorld(){
 if(goal<0||time<0)return;destination=plans[goal].site;worldEntered=true;
 drawMap();$('traveler').innerHTML=pet(look,'');atlas.hidden=false;
 loadRenderer().then(()=>window.mountIsland?.()).catch(()=>console.warn('Using local illustrated fallback'));
 scale=Math.min(1.05,Math.max(.68,innerWidth/1550));demoNav.init();if(innerWidth>900){cx=740;cy=470;camera()}
}
function panel(html){show('map',html,null,'paper')}
function home(){
 mode='home';follow();
 if(!canSearch())return panel(`<small>Home · Search paused</small><p>${pausedText()}</p>${btn('Open Intentions',"demoNav.show('intentions')")}`);
 if(hasDiscovery())return panel(`<small>Home · ${esc(name)}</small><p>I already found ${plans[goal].person} for this plan (${discoveryStatuses[discoveryState.status]}). Open what I found, or follow me to act out the same search again.</p>${btn('Open my discovery','openDiscovery()')}${btn('Follow '+esc(name),'travel(false)','')}`);
 panel(`<small>Home · ${esc(name)}</small><p>Drag to explore, or follow me to ${sites[destination][0]}. I’ll look for someone to ${plans[goal].activity} with on ${timeText()}.</p>${btn('Follow '+esc(name),'travel(false)')}`)
}
function visit(i){
 if(mode==='moving')return;
 const [title,a,b,description]=sites[i];cx=a;cy=b;camera();
 const resume=mode==='home'?'home()':mode==='away'?'arrive()':mode==='feedback'?'feedback()':'result()';
 panel(`<button class="close" aria-label="Return to agent" onclick="follow();${resume}">×</button><small>District · ${i+1} / 10</small><h2>${title}</h2><p>${description}</p>${btn('Back to '+esc(name),'follow();'+resume)}`)
}
const pointers=new Map();
atlas.onpointerdown=e=>{
 if(e.target.closest('#tools')||mode==='moving')return;
 pointers.set(e.pointerId,[e.clientX,e.clientY]);if(!e.target.closest('.pin'))atlas.setPointerCapture(e.pointerId)
};
atlas.onpointermove=e=>{
 const a=pointers.get(e.pointerId);if(!a)return;
 const b=[e.clientX,e.clientY];pointers.set(e.pointerId,b);
 if(e.target.closest('.pin')&&Math.hypot(b[0]-a[0],b[1]-a[1])>3)atlas.setPointerCapture(e.pointerId);
 if(pointers.size===1){cx-=(b[0]-a[0])/scale;cy-=(b[1]-a[1])/scale;camera()}
 else{const c=[...pointers.values()].find(v=>v!==b);zoom(Math.hypot(c[0]-b[0],c[1]-b[1])/Math.max(1,Math.hypot(c[0]-a[0],c[1]-a[1])))}
};
atlas.onpointerup=atlas.onpointercancel=e=>pointers.delete(e.pointerId);
atlas.onwheel=e=>{e.preventDefault();zoom(Math.exp(-e.deltaY*.0015))};
window.addEventListener('resize',()=>atlas.hidden?landscape():camera());
// Remember the current motion so a new look can replay it.
let lastMotion='idle';
if(window.setMotion){const play=window.setMotion;window.setMotion=action=>{lastMotion=action;play(action)}}
// Follow never starts a search the privacy levels don't allow.
const startTravel=window.travel;
window.travel=reverse=>!reverse&&!canSearch()?home():startTravel(reverse);
// The notebook can change details and levels that are shown behind it.
journal.addEventListener('close',()=>{
 pauseSearch();
 if(screen==='plan'&&!describing&&goal>=0)plan();
 else if(levelsChanged&&screen==='map'&&mode==='home')home();
 levelsChanged=false;
});
function setAgentName(value){
 const input=stage.querySelector('[name=nickname]');
 const next=input?readName(input):cleanName(value);
 if(next){name=next;privacyReview()}
}

function renderWorldTab(){
 atlas.hidden=false;
 if(mode==='away')arrive();
 else if(mode==='feedback')feedback();
 else if(mode==='result')result();
 else home();
}
function renderDemoTab(tab){
 atlas.hidden=true;
 if(tab==='agent'&&window.renderAgentChat)return renderAgentChat();
 if(tab==='discoveries'&&window.renderDiscoveries)return renderDiscoveries();
 if(tab==='intentions')return renderIntentions();
 show('chats',`<small class="kicker">Local demo · Chats</small><h2>No chats yet</h2><p>A chat with another person opens only after you both agree to an introduction. This demo never contacts anyone, so it never opens one.</p>${btn('Return to World',"demoNav.show('world')")}`,()=>history.back(),'paper');
}

// The map stays usable during loading and on devices without hardware acceleration.
function loadRenderer(){
 if(window.PIXI)return Promise.resolve();
 return new Promise((resolve,reject)=>{
  const script=document.createElement('script');
  script.src='/pixi.js';script.onload=resolve;script.onerror=reject;
  document.head.append(script);
 });
}
Object.assign(window,{restart,answer,editSummary,customize,pick,notebook,saveNotes,enterWorld,visit,outcome,setAgentName,renderWorldTab,renderDemoTab,resume,startOver,nameError,openCompanionSettings,saveCompanion,refreshCompanion});
const savedDemo=loadDemo();
if(savedDemo){applySaved(savedDemo);welcomeBack()}else intro();
