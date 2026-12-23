// Agent feedback after a trip, and the Discoveries tab. Reads shared state from journey.js.

// The only record of what the agent brought home. `trip` and `previous` support a new plan and undo.
const discoveryState={found:false,status:'new',asked:[],trip:'',previous:'new'};
const discoveryStatuses={
 new:'New',saved:'Saved',passed:'Passed',asked:'Follow-up asked',waiting:'Waiting for mutual consent in this demo'
};
// Which screen result() shows, and which follow-up answer is open. Neither needs saving.
let discoveryView='outcome',discoveryQuestion='';

// Voices change these lines only. Facts come from discoveryFacts().
const discoveryVoices=[
 {open:person=>`I think you might feel at ease with ${person}.`,close:'There’s no rush. We’ll go at your pace.'},
 {open:person=>`One person stood out to me. Meet ${person}.`,close:'Take a quiet look. I’ll wait.'},
 {open:person=>`I did the legwork, and I bring you ${person}!`,close:'My feet hurt. The choosing is all yours.'},
 {open:person=>`I found a possible match: ${person}.`,close:'That’s what fits and what’s missing. Your call.'},
 {open:person=>`What do you think about meeting ${person}?`,close:'Could this be worth a closer look?'},
 {open:person=>`I looked at the timing first. Meet ${person}.`,close:'Next step: choose one option below.'}
];

/** Structured facts for a plan. Takes no voice, so wording can never change them. */
function discoveryFacts(plan,when,preference){
 const fits=[plan.fact,`You’re both free on ${when}.`],unknown=[];
 if(preference===2)fits.push('You’re open to one-on-one or a small group.');
 if(preference===0)unknown.push(`You prefer one-on-one. I don’t know ${plan.question}.`);
 if(preference===1)unknown.push('You prefer a small group. I’ve only found one person.');
 if(preference===-1)unknown.push('I don’t have a meeting preference from you.');
 unknown.push(`I don’t know ${plan.where}.`);
 return {person:plan.person,activity:plan.activity,when,fits,unknown};
}
// A restricted meeting preference stays out of updates. No wording matches 3.
const sharedPace=()=>levelOf('meeting')==='restricted'?3:pace;
const currentFacts=()=>discoveryFacts(plans[goal],timeText(),sharedPace());

/** Follow-up questions with answers taken from the facts, or an honest "I don’t know". */
function discoveryQuestions(){
 const p=plans[goal],ask=`I’d need to ask ${p.person}, and this demo contacts no one.`;
 return {
  time:{text:'When could we meet?',answer:`You’re both free on ${timeText()}. I don’t have an exact start time.`},
  company:sharedPace()===1
   ?{text:'Is there a small group?',answer:`Not yet. I’ve only found ${p.person}, so this doesn’t match your preference for a small group.`}
   :{text:'Would it be one-on-one?',answer:`I don’t know ${p.question}. ${ask}`},
  place:{text:'Where would we meet?',answer:`I don’t know ${p.where}. ${ask}`}
 };
}

const currentTrip=()=>goal+':'+time;
const hasDiscovery=()=>discoveryState.found&&discoveryState.trip===currentTrip();
const statusChip=()=>`<span class="discovery-status">${discoveryStatuses[discoveryState.status]}</span>`;
const noContact='<p class="discovery-note"><strong>Simulation only.</strong> No one has been contacted.</p>';

/** Shows a World sheet and keeps the agent in the open map above it. */
function discoveryPanel(html){
 panel(`<div class="discovery">${html}</div>`);
 const sheet=stage.firstChild,gap=parseFloat(getComputedStyle(stage).bottom)||0;
 const top=innerHeight-gap-sheet.offsetHeight-16;
 cx=x;cy=y+(innerHeight*.39-Math.max(120,Math.min(255,top-24)))/scale;camera();
}

function feedback(){
 mode='feedback';
 if(!hasDiscovery()){
  Object.assign(discoveryState,{found:true,status:'new',asked:[],trip:currentTrip(),previous:'new'});
  discoveryQuestion='';window.saveDemo?.();
 }
 // The agent can arrive while another tab is open. The World shows the update when it is opened.
 if(atlas.hidden){if(screen==='discoveries')renderDiscoveries();return}
 const facts=currentFacts(),style=discoveryVoices[voice],status=discoveryState.status;
 const list=(title,items,kind)=>`<div class="discovery-${kind}"><h3>${title}</h3><ul>${items.map(item=>`<li>${item}</li>`).join('')}</ul></div>`;
 const save=btn('Save','outcome(1)',''),pass=btn('Pass','outcome(2)',''),ask=btn('Ask a follow-up','askFollowUp()','');
 const introduce=btn('Ask for an introduction','outcome(3)');
 const [hint,actions]={
  new:['An introduction needs a yes from both of you before a chat opens. Save keeps this in Discoveries. Pass sets it aside, and you can undo it.',save+pass+ask],
  asked:['An introduction needs a yes from both of you before a chat opens. Save keeps this in Discoveries. Pass sets it aside, and you can undo it.',save+pass+ask],
  saved:['This is saved in Discoveries. An introduction needs a yes from both of you before a chat opens. Pass sets it aside, and you can undo it.',pass+ask],
  passed:['You passed on this. Undo pass brings your choices back.',''],
  waiting:['A chat opens only if you both agree. Pass withdraws your demo request.',pass+ask]
 }[status];
 const primary=status==='passed'?btn('Undo pass','undoPass()'):status==='waiting'?'':introduce;
 discoveryPanel(`<div class="speaker">${pet(look,'')}<div><small>Simulation · No one contacted</small><h2>I’m back${human?', '+esc(human):''}!</h2></div></div>
 ${status==='new'?'':statusChip()}<p>${style.open(facts.person)} The plan: ${facts.activity} on ${facts.when}.</p>
 <div class="discovery-facts">${list('What fits',facts.fits,'fits')}${list('What I don’t know yet',facts.unknown,'unknown')}</div>
 <p class="discovery-close">${style.close}</p><p class="discovery-note">${hint}</p>
 ${noContact}<div class="discovery-actions">${primary}${actions?`<div class="pair">${actions}</div>`:''}</div>`)
}

/** 0 opens the follow-up questions, 1 saves, 2 passes, 3 asks for an introduction. */
function outcome(k){
 if(k===0)return askFollowUp();
 if(k===2&&discoveryState.status!=='passed'){
  // Passing withdraws a demo request, so undo never restores one.
  discoveryState.previous=discoveryState.status==='waiting'?openStatus():discoveryState.status;
 }
 setDiscoveryStatus(['','saved','passed','waiting'][k]);
 discoveryView='outcome';result()
}
const openStatus=()=>discoveryState.asked.length?'asked':'new';
function setDiscoveryStatus(status){
 discoveryState.status=status;saved=status==='saved';asked=discoveryState.asked.length>0;
 window.saveDemo?.()
}
function undoPass(){
 setDiscoveryStatus(discoveryState.previous);
 if(screen==='discoveries')renderDiscoveries();else feedback()
}
function askFollowUp(){discoveryView='ask';discoveryQuestion='';result()}
function answerFollowUp(id){
 discoveryQuestion=id;
 if(!discoveryState.asked.includes(id))discoveryState.asked.push(id);
 // A question never replaces a choice the user already made.
 setDiscoveryStatus(discoveryState.status==='new'?'asked':discoveryState.status);
 result()
}

function result(){
 mode='result';
 if(discoveryView==='ask')return followUp();
 const {person}=currentFacts(),status=discoveryState.status;
 const outcomes={
  saved:['Saved',`I’ve kept ${person} in Discoveries. You can come back and choose later.`],
  passed:['Passed',`I’ve set ${person} aside. This stays in Discoveries, marked Passed, in case you change your mind.`],
  waiting:['Waiting for mutual consent',`I’ve noted that you’d like to meet ${person}. A chat opens only if you both agree. In this demo no request is sent, so no reply will come.`]
 };
 if(!outcomes[status])return feedback();
 const [title,text]=outcomes[status];
 discoveryPanel(`<small>${esc(name)} · Demo discovery</small><h2>${title}</h2><p>${text}</p>${noContact}<div class="discovery-actions">${status==='passed'?btn('Undo pass','undoPass()'):btn('Back to the update','feedback()')}<div class="pair">${btn('See it in Discoveries',"demoNav.show('discoveries')",'')}</div></div>`)
}
function followUp(){
 const questions=discoveryQuestions(),open=questions[discoveryQuestion];
 discoveryPanel(`<small>${esc(name)} · Demo follow-up</small><h2>What should I clear up?</h2>
 ${open?`<div class="discovery-answer" role="status"><strong>${open.text}</strong><p>${open.answer}</p></div>`:'<p>Tap a question. I’ll answer from what I found.</p>'}
 <div class="discovery-questions">${Object.entries(questions).map(([id,q])=>`<button aria-pressed="${id===discoveryQuestion}" onclick="answerFollowUp('${id}')">${q.text}</button>`).join('')}</div>
 ${noContact}<div class="discovery-actions">${btn('Back to the update','feedback()')}</div>`)
}

function renderDiscoveries(){
 const back=()=>history.back();
 if(!hasDiscovery())return show('discoveries',`<div class="discovery"><small class="kicker">Demo · Discoveries</small><h2>No discoveries yet</h2><p>${esc(name)} hasn’t brought anything home. Send ${esc(name)} exploring in the World, and what comes back will appear here.</p>${btn('Go to the World',"demoNav.show('world')")}</div>`,back,'paper');
 const {person,activity,when}=currentFacts(),passed=discoveryState.status==='passed',count=discoveryState.asked.length;
 show('discoveries',`<div class="discovery"><small class="kicker">Demo · Discoveries</small><h2>What ${esc(name)} found</h2>
 <article class="discovery-card">${statusChip()}<h3>${person}</h3><p>For your plan to ${activity} on ${when}.</p>${count?`<p>${count===1?'1 follow-up question':count+' follow-up questions'} asked.</p>`:''}</article>
 ${noContact}${btn('Open this discovery','openDiscovery()')}${passed?btn('Undo pass','undoPass()','skip'):''}</div>`,back,'paper')
}
// A repeat search still under way ends first, so the agent is home to show the update.
function openDiscovery(){if(mode==='away')callHome();mode='feedback';demoNav.show('world')}
Object.assign(window,{feedback,outcome,result,undoPass,askFollowUp,answerFollowUp,renderDiscoveries,openDiscovery});
