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
const times=['Saturday mornings','Weekday evenings','Sunday afternoons'];
const profiles=['The quiet adventurer','The circle builder','The curious wanderer'];
const descriptions=['You’d rather get to know one person well than work a room. A shared plan might make that first hello easier.','You like having a few people around to keep a conversation moving. A small gathering could be a good place to begin.','You’re open to seeing where a conversation goes. You might like trying something familiar with someone new.'];
let opener=-1,support=-1,human='',name='',pace=-1,goal=-1,time=-1,look=0,voice=0,summary='',saved=false,asked=false,screen='',prev=null;
const pet=(i=look,cls='pet')=>`<svg class="${cls}" viewBox="0 0 160 160" aria-label="${looks[i]}"><use href="#${['pip','tuck','orb'][i]}"/></svg>`;
const btn=(text,fn,cls='primary')=>`<button class="${cls}" onclick="${fn}">${text}</button>`;
function show(id,html,back=null,cls=''){
 screen=id;prev=back;
 document.body.className=id==='welcome'?'welcome':atlas.hidden?'':'world';
 $('back').hidden=!back;$('back').onclick=back;
 $('book').hidden=!name||!['plan','map'].includes(id);
 $('reset').hidden=id==='welcome';
 stage.innerHTML=`<section class="${cls}" tabindex="-1">${html}</section>`;
 stage.firstChild.focus({preventScroll:true});window.scrollTo(0,0);
}
function restart(){location.reload()}
function intro(){
 show('welcome',`<h1>Your world is<br><em>about to grow.</em></h1><p>Answer three quick questions about your personality. We’ll use your answers to match you with an AI companion.</p>${btn('Start personality check','question(0)')}`,null,'intro')
}
function greet(){
 show('hello',`<small class="kicker">Personality check complete</small><h1>What should your companion call you?</h1><p>A nickname is fine. Next, see what we learned about you.</p><form onsubmit="event.preventDefault();human=this.elements.first.value.trim();reveal()"><input name="first" aria-label="Your name" maxlength="28" autocomplete="off" placeholder="Your name" value="${esc(human)}"><button class="primary">See my results</button></form>${btn('Skip for now',"human='';reveal()",'skip')}`,()=>question(2))
}
function question(n){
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
 summary=[descriptions[pace],['Humour helps you break the ice.','You listen for common ground before jumping in.','You start with curiosity.'][opener],['You appreciate a gentle nudge.','Knowing the plan helps you feel ready.','An unexpected idea can get you moving.'][support]].filter(Boolean).join(' ')||'You skipped the questions. Choose the companion you like, and we’ll learn as we go.';
 greet()
}
function reveal(){
 show('reveal',`<div class="seal"><svg viewBox="0 0 100 100"><rect width="100" height="100" fill="#efaa85"/><circle cx="55" cy="44" r="23" fill="#ffedb8"/><path d="M0 50Q33 34 70 66T110 52V100H0" fill="#8c849b"/><path d="M0 79Q47 76 100 44V100H0" fill="#345c68"/><path d="M0 68Q42 64 104 96V100H0" fill="#203847"/></svg></div><small class="kicker">A first impression · Private</small><h1>${profiles[pace]||'A fresh start'}</h1><p id="reflection">${esc(summary)}</p>${btn('Change this','editSummary()','skip')}${btn('Meet your companion','meet()')}`,greet,'paper')
}
function editSummary(){
 journal.innerHTML=`<form onsubmit="event.preventDefault();summary=this.elements.notes.value.trim();journal.close();reveal()"><label for="notes">How would you describe yourself?</label><textarea id="notes" name="notes" maxlength="300" required>${esc(summary)}</textarea><button class="primary">Save my words</button></form>`;journal.showModal()
}
function meet(){
 show('meet',`<small class="kicker">Your companion · ${voices[voice]}</small>${pet()}<h1>${human?'Hello, '+esc(human)+'!':'Hello there!'}</h1><p>${pace===0?'You like getting to know one person at a time. I can help with that first hello.':pace===1?'I hear you like a little company. I can look for people who’d enjoy meeting in a small group.':'I’d love to explore with you. We can decide where to go together.'}</p><p class="sample">“${samples[voice]}”</p>${btn('Give me a name','naming()')}${btn('Change my look or personality','customize()','skip')}`,reveal)
}
function customize(){
 show('custom',`<h2>Make me yours</h2><p>Choose a look and hear how I’d help.</p><div class="line">${looks.map((x,i)=>`<button aria-pressed="${look===i}" onclick="look=${i};markChoice(this)">${pet(i,'')}${x}</button>`).join('')}</div>${choices('style','Personality',voices,voice)}<p class="sample" id="sample">${samples[voice]}</p>${btn('That feels right','meet()')}`,meet,'paper')
}
function naming(){
 show('name',`${pet()}<h1>What would you like to call me?</h1><p>Pick a name that feels like ours.</p><form onsubmit="event.preventDefault();setAgentName(this.elements.nickname.value)"><input aria-label="Agent name" name="nickname" maxlength="24" value="${esc(name)}" placeholder="Give me a name" required oninput="this.form.querySelector('button').disabled=!this.value.trim()"><button class="primary" ${name?'':'disabled'}>That’s your name</button></form>`,meet)
}
function markChoice(button){
 for(const b of button.parentElement.children)b.setAttribute('aria-pressed',String(b===button))
}
function pick(button,i){
 markChoice(button);
 const group=button.parentElement;
 group.dataset.index=i;
 if(group.id==='style'){
  voice=i;$('sample').textContent=samples[i];
 }else if(group.id==='objective'||group.id==='when'){
  if(group.id==='objective')goal=i;else time=i;
  stage.querySelector('.primary').disabled=goal<0||time<0;
 }
}
function choices(id,title,items,index){
 return `<fieldset><legend>${title}</legend><div class="picks" id="${id}" data-index="${index}">${items.map((x,i)=>`<button aria-pressed="${i===index}" onclick="pick(this,${i})">${x}</button>`).join('')}</div></fieldset>`
}
function plan(){
 show('plan',`<div class="speaker">${pet(look,'')}<h2>I’m ${esc(name)}!</h2></div><p>Choose an activity and a time. Then we’ll explore the World together.</p>${choices('objective','What should I explore?',plans.map(p=>p.goal),goal)}${choices('when','When are you free?',times,time)}<p>Only this activity and availability are used for the demo. Your notes stay private.</p>${btn('Enter the World','enterWorld()')}`,naming,'paper')
 stage.querySelector('.primary').disabled=goal<0||time<0;
}
function notebook(){
 journal.innerHTML=`<button class="close" aria-label="Close" onclick="journal.close()">×</button><small>Private · This demo only</small><h2>My notebook</h2><label for="memory">What I remember about you</label><textarea id="memory" maxlength="300">${esc(summary)}</textarea>${choices('rhythm','How you like to meet',[...rhythms,'No preference'],pace<0?3:pace)}<p>These notes stay here until you restart or reload.</p>${btn('Save changes','saveNotes()')}`;
 journal.showModal()
}
function saveNotes(){
 summary=$('memory').value.trim();pace=Number($('rhythm').dataset.index);if(pace===3)pace=-1;
 journal.close();if(screen==='map'&&mode==='feedback')feedback()
}
let scale=1,cx=0,cy=0,x=420,y=498,mode='',frame=0,destination=0;
function camera(){
 const w=innerWidth,h=innerHeight;
 scale=Math.max(.48,Math.min(1.85,scale));
 cx=Math.max(0,Math.min(1500,cx));cy=Math.max(0,Math.min(1080,cy));
 terrain.style.transform=`translate(${w/2-cx*scale}px,${h*.39-cy*scale}px) scale(${scale})`;
 terrain.style.setProperty('--label',Math.min(1.48,1/scale));
 $('traveler').style.left=x+'px';$('traveler').style.top=y+'px'
}
function follow(){cx=x;cy=y;camera()}
function zoom(f){scale*=f;camera()}
function enterWorld(){
 if(goal<0||time<0)return;destination=plans[goal].site;
 drawMap();$('traveler').innerHTML=pet(look,'');atlas.hidden=false;
 scale=Math.min(1.05,Math.max(.68,innerWidth/1550));home();if(innerWidth>900){cx=740;cy=470;camera()}
}
function panel(html){show('map',html,null,'paper')}
function home(){
 mode='home';follow();panel(`<small>Home · ${esc(name)}</small><p>Drag to explore, or follow me to ${sites[destination][0]}. I’ll look for someone to ${plans[goal].activity} with on ${times[time].toLowerCase()}.</p>${btn('Follow '+esc(name),'travel(false)')}`)
}
function visit(i){
 if(mode==='moving')return;
 const [title,a,b,description]=sites[i];cx=a;cy=b;camera();
 const resume=mode==='home'?'home()':mode==='away'?'arrive()':mode==='feedback'?'feedback()':'result()';
 panel(`<button class="close" aria-label="Return to agent" onclick="follow();${resume}">×</button><small>District · ${i+1} / 10</small><h2>${title}</h2><p>${description}</p>${btn('Back to '+esc(name),'follow();'+resume)}`)
}
function travel(reverse){
 mode='moving';const route=(destination===2?[0,2]:destination===3?[0,1,3]:[0,1,6,9]);if(reverse)route.reverse();
 panel(`<small>Simulated journey</small><p>${esc(name)} is ${reverse?'heading home to tell you what happened.':'on the way to '+sites[destination][0]+'.'}</p>${btn('Skip walk','finishTrip('+reverse+')','skip')}`);
 const start=performance.now(),duration=matchMedia('(prefers-reduced-motion: reduce)').matches?0:4200;
 function tick(now){
  if(!duration||now-start>=duration)return finishTrip(reverse);
  const t=(now-start)/duration*(route.length-1),i=Math.floor(t),r=t-i;
  const [,a,b]=sites[route[i]],[,c,d]=sites[route[i+1]];
  x=a+(c-a)*r;y=b+(d-b)*r;follow();frame=requestAnimationFrame(tick)
 }
 frame=requestAnimationFrame(tick)
}
function finishTrip(reverse){
 cancelAnimationFrame(frame);[,x,y]=sites[reverse?0:destination];follow();reverse?feedback():arrive()
}
function arrive(){
 mode='away';panel(`<small>${sites[destination][0]} · Demo</small><p>I found someone who’s free on ${times[time].toLowerCase()}. There’s one thing I’d like to check with you.</p>${btn('Come home and tell me','travel(true)')}`)
}
function feedback(){
 mode='feedback';cy=y+Math.max(0,innerHeight*.39-255)/scale;camera();const p=plans[goal];
 const opening=['I think you might feel at ease with','One person stood out to me. Meet','Guess who’s free when you are?','I found a possible match. Meet','What do you think about meeting','I checked schedules with'][voice];
 const note=pace===1?'You like small groups. So far I’ve only found one person. Should I keep looking for a third?':pace===0?'You prefer one-on-one time. Shall I ask '+p.question+'?':'I haven’t checked '+p.where+'. Want me to ask?';
 panel(`<div class="speaker">${pet(look,'')}<div><small>${esc(name)} · Demo discovery</small><h2>I’m back${human?', '+esc(human):''}!</h2></div></div><p>${opening} ${p.person}${voice===4?'?':'.'} ${p.fact} You’re both free on ${times[time].toLowerCase()}.</p><p>${note}</p><div class="pair">${btn('Yes, check','outcome(0)','')}${btn('Save','outcome(1)','')}${btn('Pass','outcome(2)','')}</div>${btn('Ask for an introduction','outcome(3)')}<p style="font-size:13px">You both need to agree before a chat opens.</p>`)
}
let last=0;
function outcome(k){last=k;saved=k===1;asked=k===0;result()}
function result(){
 mode='result';panel(`<small>${esc(name)} · Simulation only</small><p>${['I’ll check that before suggesting a plan.','I’ve saved this discovery for this session.','I’ll pass on this introduction.','I’ll wait for mutual consent before opening a chat.'][last]} No one has been contacted.</p>${btn(saved?'Open saved discovery':asked?'Review my question':'Review this demo','feedback()')}`)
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
intro()
function setAgentName(value){name=value.trim();if(name)plan()}
