// Privacy review and first intention. Reads shared state from journey.js.
const privacyLevels={
 private:['Private','Only you and I can see it. I use it when we talk, never to choose people for you.'],
 matching:['Matching only','I use it to check who fits. Other people and their agents can’t see it.'],
 ask:['Ask first','I use it to check who fits. Nobody else sees it unless I ask you and you say yes.'],
 shareable:['Shareable','I use it to check who fits. I may also tell those people and their agents.'],
 restricted:['Restricted','Nobody else can see it. I leave it out of searches, updates and introductions, and won’t ask to share it.']
};
// The search needs an activity and a time. Everything else starts Private.
const privacyDefaults={name:'private',summary:'private',meeting:'private',activity:'matching',availability:'matching'};
const levelOf=key=>privacy?.[key]??privacyDefaults[key];
const levelName=key=>privacyLevels[levelOf(key)][0];

/** Only what the user really gave, as [label, value] by key. */
function knownDetails(){
 return Object.fromEntries(Object.entries({
  name:['Your name',human],
  summary:['About you',summary===skippedSummary?'':summary],
  meeting:['How you like to meet',rhythms[pace]],
  activity:['Activity',plans[goal]?.goal],
  availability:['When you’re free',times[time]]
 }).filter(([,[,value]])=>value))
}
/** Search details the user has closed to matching. The search stays paused while there are any. */
const blockedDetails=()=>['activity','availability'].filter(key=>['private','restricted'].includes(levelOf(key)));
const canSearch=()=>!blockedDetails().length;
function pausedText(){
 const names=blockedDetails().map(key=>`${key==='activity'?'your activity':'when you’re free'} is ${levelName(key)}`).join(' and ');
 return `My search is paused because ${names}. To let me search, choose Matching only, Ask first or Shareable.`
}

// Privacy rows. One row is open at a time, and every change is saved at once.
function privacyList(keys){
 return `<div class="privacy" data-keys="${keys}">${privacyRows(keys)}</div>`
}
function privacyRows(keys,open='',message=''){
 const known=knownDetails();
 return keys.filter(key=>known[key]).map(key=>{
  const [label,value]=known[key],expanded=key===open;
  return `<div class="privacy-row" data-key="${key}"><div class="detail"><div><span class="detail-label">${label}</span><p>${esc(value)}</p></div><button aria-expanded="${expanded}" aria-label="${levelName(key)}. Change who can see: ${label}" onclick="toggleLevels(this)"><b>${levelName(key)}</b><span>${expanded?'Close':'Change'}</span></button></div>${expanded?`<div class="levels" role="group" aria-label="Who can see: ${label}">${Object.entries(privacyLevels).map(([level,[title,text]])=>`<button aria-pressed="${level===levelOf(key)}" onclick="setLevel(this,'${level}')"><b>${title}</b><span>${text}</span></button>`).join('')}</div>`:''}</div>`
 }).join('')+`<p class="saved-note" role="status">${message}</p>`
}
function drawPrivacy(list,open,message){list.innerHTML=privacyRows(list.dataset.keys.split(','),open,message)}
function focusRow(list,key){list.querySelector(`[data-key=${key}] button`).focus({preventScroll:true})}
function toggleLevels(button){
 const list=button.closest('.privacy'),{key}=button.closest('.privacy-row').dataset;
 drawPrivacy(list,button.getAttribute('aria-expanded')==='true'?'':key);focusRow(list,key)
}
function setLevel(button,level){
 const list=button.closest('.privacy'),{key}=button.closest('.privacy-row').dataset;
 privacy={...privacyDefaults,...privacy,[key]:level};levelsChanged=true;
 const kept=saveChoice(),[title,text]=privacyLevels[level];
 drawPrivacy(list,'',`<b>${kept} ${knownDetails()[key][0]}: ${title}.</b> ${text}${key in {activity:1,availability:1}&&!canSearch()?' '+pausedText():''}`);
 focusRow(list,key);
 list.querySelector('.saved-note').scrollIntoView({block:'nearest'});
 if(atlas.hidden)pauseSearch();
 drawPlanNote()
}
// The World sheet behind the notebook is redrawn only after a level changed.
let levelsChanged=false;
const saveChoice=()=>saveDemo()?'Saved.':'Changed until you reload.';

/** Brings the agent home when a level no longer allows the search. A finished discovery stays. */
function pauseSearch(){
 if(canSearch()||!worldEntered)return;
 if(!atlas.hidden)return window.callHome?.();
 if(mode==='away'){mode='home';[,x,y]=sites[0]}
}

function privacyReview(){
 const keys=['name','summary','meeting'],known=knownDetails(),any=keys.some(key=>known[key]);
 show('privacy',`<div class="speaker">${pet(look,'')}<h2>I’m ${esc(name)}!</h2></div>
 <small class="step-label">Privacy review</small>
 <p>${any?'This is everything I know about you. It’s all Private unless you change it: only you and I can see it.':'You haven’t told me anything about yourself, so there’s nothing to set yet.'}</p>
 ${any?privacyList(keys):''}
 <p class="note"><b>Next, I’ll ask what to look for.</b> I need your activity and when you’re free to search, so those start as Matching only: I use them to check who fits, and other people can’t see them.</p>
 <p class="note"><b>Never shared, at any level:</b> our private chat. If you tell me “I get nervous meeting new people”, that stays between us.</p>
 <p class="note">You can change these settings later in Intentions or the Notebook.</p>
 ${btn(any?'Keep these settings':'Continue','keepPrivacy()')}`,naming,'paper intention')
}
function keepPrivacy(){privacy={...privacyDefaults,...privacy};saveDemo();plan()}
/** The same settings from the notebook, inside the dialog. */
function openPrivacy(){
 journal.innerHTML=`<button class="close" aria-label="Close" onclick="journal.close()">×</button><h2>Who can see what</h2><p>Tap a level to change it. Changes apply at once. Our private chat is never shared.</p>${privacyList(Object.keys(privacyDefaults))}${btn('Done','journal.close()')}`;
 openJournal();journal.scrollTop=0
}

// Reading a request. Unclear details are asked for, never guessed.
const activityWords=[/\btennis\b/,/\b(coffees?|caf[eé]s?)(?![\w])/,/\b(sketch\w*|draw(ing)?)\b/];
const activityNames=['beginner tennis','meeting over coffee','sketching'];
const timeWords=[[/^sat/,/^morning/],[/^weekday/,/^(evening|night)/],[/^sun/,/^afternoon/]];
const anyTime=/\b(mon|tues?|wed(nes)?|thu(rs?)?|fri|sat(ur)?|sun)(days?)?\b|\b(weekdays?|weekends?|mornings?|afternoons?|evenings?|nights?|noon|midday|lunch\w*)\b|\b\d{1,2}(:\d\d)? ?(am|pm)\b|\bat \d{1,2}\b/g;
const refusal=/\b(hate|dislike|avoid|instead of|rather than|anything but|except|no more|not (interested|into|keen|play\w*|a fan)|(not|no) (tennis|coffee|sketch\w*|draw\w*)|(don't|do not|wouldn't|never) (really )?(want|like|enjoy|love))\b/;
const refusedTime=/\b(not|no|never|can't|cannot|won't|don't|isn't|except|busy|avoid|unavailable)\b/;

/** Pure. Returns every activity found, plus a time and meeting preference only when they are clear. */
function readRequest(message){
 const text=message.toLowerCase().replaceAll('’',"'").replace(/\b(table|desk) tennis\b/g,'');
 const parts=text.split(/[.,;!?\n]+|\bbut\b/);
 const wanted=parts.filter(part=>!refusal.test(part)).join(' , ');
 const heard=parts.flatMap(part=>(part.match(anyTime)??[]).map(word=>({word,refused:refusedTime.test(part)})));
 const exact=timeWords.findIndex(pair=>pair.every(word=>heard.some(h=>word.test(h.word)))
  &&heard.every(h=>!h.refused&&pair.some(word=>word.test(h.word))));
 const pair=/\b(one|1)[- ]on[- ](one|1)\b|\bjust the two of us\b/.test(wanted),group=/\bsmall groups?\b/.test(wanted);
 return {
  goals:activityWords.flatMap((word,i)=>word.test(wanted)?[i]:[]),
  time:exact,timeHeard:heard.length>0,
  meeting:pair===group||/\bnot\b/.test(wanted)?-1:pair?0:1,
  dating:/\b(dating|romance|romantic\w*|girlfriend|boyfriend)\b/.test(text)
 }
}

/**
 * The one way to change the active plan. Returns true when something changed.
 * A new plan starts from Home, and a discovery made for the old plan is discarded.
 * Call it while the World is hidden, as every tab does. events.js then clears the old trip.
 */
function setPlan(nextGoal,nextTime){
 if(!plans[nextGoal]||!times[nextTime]||(goal===nextGoal&&time===nextTime))return false;
 goal=nextGoal;time=nextTime;
 mode='home';destination=plans[goal].site;[,x,y]=sites[0];
 Object.assign(discoveryState,{found:false,status:'new',asked:[],trip:'',previous:'new'});
 discoveryView='outcome';discoveryQuestion='';saved=false;asked=false;
 saveDemo();
 return true
}

// Kept in memory only: the draft in the field, the request behind the plan, and how to read it.
let requestDraft='',requestText='',requestNote='',describing=false;
function plan(){
 const asking=goal<0||describing;
 show('plan',asking?askHtml():`<div class="speaker">${pet(look,'')}<h2>Here’s our plan</h2></div>
 ${requestText?`<p class="quote">You wrote: “${esc(requestText)}”</p>`:''}<p id="plan-intro">${requestNote||'Check each line. Tap Change to edit it.'}</p>
 ${planCard()}<h3>What I use, and who sees it</h3>${privacyList(['activity','availability','meeting'])}
 <p class="note" id="plan-note"></p>${btn('Enter the World','enterWorld()')}${btn('Describe something else','describeAgain()','skip')}`,
 asking&&goal>=0?()=>{describing=false;plan()}:privacyReview,'paper intention');
 drawPlanNote()
}
function askHtml(){
 return `<div class="speaker">${pet(look,'')}<h2>What would you like me to explore first?</h2></div>
 <p>Tap an idea or describe your own. Next, I’ll show you a plan you can edit. Nothing starts yet.</p>
 <fieldset><legend>Ideas</legend><div class="picks" id="objective">${plans.map((p,i)=>`<button onclick="pickIdea(${i})">${p.goal}</button>`).join('')}</div></fieldset>
 <form novalidate onsubmit="event.preventDefault();readIdea(this.elements.request)"><label for="request">Or describe it in your own words</label><textarea id="request" name="request" maxlength="300" aria-describedby="request-hint request-error" oninput="requestDraft=this.value">${esc(requestDraft)}</textarea><p class="note" id="request-hint">For example: “I’d like to learn tennis and make friends on Saturday mornings.”</p><p id="request-error" role="alert"></p><button class="primary">Make a plan</button></form>
 ${goal>=0?btn('Keep the current plan','describing=false;plan()','skip'):''}`
}
function describeAgain(){describing=true;plan()}
function changePlan(nextGoal,nextTime){
 if(nextGoal>=0&&nextTime>=0)setPlan(nextGoal,nextTime);
 else{goal=nextGoal;time=nextTime}
}
function pickIdea(i){
 requestText='';requestNote=time<0?'Good choice. One question: when are you free?':'';describing=false;
 changePlan(i,time);plan()
}
function readIdea(field){
 const text=requestDraft=field.value.trim(),read=readRequest(text),only='This demo supports beginner tennis, meeting over coffee and sketching.';
 const problem=!text?'Type what you’d like to do, or tap an idea above.'
  :read.dating?`I can’t help with dating. ${only} Nothing was saved. Edit your words or tap an idea above.`
  :!read.goals.length?`I can’t look for that. ${only} Nothing was saved. Edit your words or tap an idea above.`
  :read.goals.length>1?`You mentioned ${read.goals.map(i=>activityNames[i]).join(' and ')}. I can only look for one at a time. Edit your words or tap one idea above.`:'';
 field.setAttribute('aria-invalid',String(!!problem));
 if(problem){$('request-error').textContent=problem;field.focus({preventScroll:true});$('request-error').scrollIntoView({block:'nearest'});return}
 requestText=text;
 if(read.meeting>=0)pace=read.meeting;
 requestNote=read.time>=0?'Here’s what I understood. Tap Change to edit any line.'
  :read.timeHeard?'I can’t record that time exactly. Which of these times works for you?':'You didn’t say when. Which of these times works for you?';
 // A time from an earlier plan isn't part of this request, so ask again.
 describing=false;changePlan(read.goals[0],read.time);plan()
}

// The plan card, shared by onboarding and the Intentions tab. Missing details start open.
function planLines(){
 return {
  goal:['Activity',plans.map(p=>p.goal),goal],
  time:['When you’re free',times,time],
  meeting:['How you like to meet',[...rhythms,'No preference'],pace<0?3:pace]
 }
}
function planCard(){return `<div class="plan-card">${planRows()}</div>`}
function planRows(open='',message=''){
 return Object.entries(planLines()).map(([key,[label,options,index]])=>{
  const missing=index<0,expanded=missing||key===open;
  return `<div class="plan-row" data-key="${key}"><div class="detail"><div><span class="detail-label">${label}</span><p>${missing?'Choose one':options[index]}</p></div>${missing?'':`<button aria-expanded="${expanded}" aria-label="${expanded?'Close':'Change'}: ${label}" onclick="togglePlan(this)">${expanded?'Close':'Change'}</button>`}</div>${expanded?`<div class="picks" role="group" aria-label="${label}">${options.map((x,i)=>`<button aria-pressed="${i===index}" onclick="choosePlan(this,${i})">${x}</button>`).join('')}</div>`:''}</div>`
 }).join('')+`<p class="saved-note" role="status">${message}</p>`
}
function togglePlan(button){
 const card=button.closest('.plan-card'),{key}=button.closest('.plan-row').dataset;
 card.innerHTML=planRows(button.getAttribute('aria-expanded')==='true'?'':key);focusRow(card,key)
}
function choosePlan(button,i){
 const card=button.closest('.plan-card'),{key}=button.closest('.plan-row').dataset;
 const lost=hasDiscovery()?plans[goal].person:'',before=currentTrip();
 if(key==='meeting')pace=i===3?-1:i;
 else changePlan(key==='goal'?i:goal,key==='time'?i:time);
 const [label,options]=planLines()[key];
 let message=`<b>${saveChoice()} ${label}: ${options[i]}.</b>`;
 if(worldEntered&&before!==currentTrip())message+=` ${lost?`I removed the ${lost} discovery because it was for the old plan.`:''} My next search starts from Home when you tap Follow in the World.`;
 card.innerHTML=planRows('',message);focusRow(card,key);
 card.querySelector('.saved-note').scrollIntoView({block:'nearest'});
 if($('plan-intro'))$('plan-intro').textContent='Check each line. Tap Change to edit it.';
 for(const list of stage.querySelectorAll('.privacy'))drawPrivacy(list);
 drawPlanNote()
}
/** Says what happens next, and what is still missing. */
function drawPlanNote(){
 const note=$('plan-note');if(!note)return;
 const ready=goal>=0&&time>=0;
 if(screen==='plan')stage.querySelector('.primary').disabled=!ready;
 note.textContent=!ready?'Choose when you’re free to continue.'
  :!canSearch()?pausedText()
  :screen==='plan'?`Next, you’ll see me in the World. When you tap Follow, I’ll go to ${sites[plans[goal].site][0]} to look for someone. It’s a simulation, so nobody is contacted.`
  :hasDiscovery()?`I found ${plans[goal].person} for this plan. If you change the activity or time, I’ll remove that discovery and start again.`
  :'If you change the activity or time, I’ll start a new search from Home. It’s a simulation, so nobody is contacted.'
}
function renderIntentions(){
 show('intentions',`<small class="kicker">Local demo · One active intention</small><h2>Your intention</h2><p class="note" id="plan-note"></p>${planCard()}<h3>What I know, and who sees it</h3>${privacyList(Object.keys(privacyDefaults))}<p class="note">Never shared, at any level: our private chat.</p>${btn('Go to the World',"demoNav.show('world')")}`,()=>history.back(),'paper intention');
 drawPlanNote()
}
Object.assign(window,{setPlan,readRequest,renderIntentions,openPrivacy,privacyReview});
