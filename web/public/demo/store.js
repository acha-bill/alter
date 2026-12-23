// Keeps the demo's choices in this browser only. Reads shared state from journey.js.
// Change the version when the saved shape changes. Data under other versions is ignored.
const storeKey='alter.demo.v2';
const oldKeys=['alter.demo.v1'];
const visibleName=/[\p{L}\p{N}\p{S}\p{P}]/u;
/** Trims a name. Returns '' when nothing visible is left, so blank names are rejected. */
const cleanName=value=>{const text=String(value).trim();return visibleName.test(text)?text:''};

function snapshot(){
 return {human,name,look,voice,pace,opener,support,summary,goal,time,step:demoStep,entered:worldEntered,
  discovery:typeof discoveryState==='undefined'?null:discoveryState,
  privacy}
}
/** True once there is something worth keeping or deleting. */
function hasChoices(){
 return !!(human||name||summary)||[pace,opener,support,goal,time].some(i=>i>=0)
}
/** Returns false when the browser blocks storage. The demo keeps working without it. */
function saveDemo(){
 if(!hasChoices())return true;
 try{localStorage.setItem(storeKey,JSON.stringify(snapshot()));return true}catch{return false}
}
function clearDemo(){
 try{for(const key of [storeKey,...oldKeys])localStorage.removeItem(key);return true}catch{return false}
}
/** Returns checked data, or null when nothing usable was saved. */
function loadDemo(){
 try{return checkSaved(JSON.parse(localStorage.getItem(storeKey)))}catch{return null}
}
function checkSaved(data){
 if(!data||typeof data!=='object'||Array.isArray(data))return null;
 const index=(value,min,length)=>Number.isInteger(value)&&value>=min&&value<length;
 const text=(value,max)=>typeof value==='string'&&value.length<=max;
 const valid=text(data.human,28)&&text(data.name,24)&&text(data.summary,300)
  &&data.name===cleanName(data.name)
  &&index(data.look,0,looks.length)&&index(data.voice,0,voices.length)
  &&index(data.pace,-1,rhythms.length)&&index(data.opener,-1,3)&&index(data.support,-1,3)
  &&index(data.goal,-1,plans.length)&&index(data.time,-1,times.length)
  &&index(data.step,0,9)&&typeof data.entered==='boolean'
  // Later steps need a name, and the World also needs a goal and a time.
  &&(data.step<7||data.name)&&(!data.entered||(data.name&&data.goal>=0&&data.time>=0));
 if(!valid)return null;
 return {...data,discovery:checkDiscovery(data.discovery),privacy:checkPrivacy(data.privacy)}
}
/** Checks the record defined in discovery.js. Anything unexpected becomes null. */
function checkDiscovery(value){
 if(!value||typeof value!=='object'||typeof discoveryStatuses==='undefined')return null;
 const {found,status,asked,trip,previous}=value;
 const known=key=>typeof key==='string'&&Object.hasOwn(discoveryStatuses,key);
 const valid=typeof found==='boolean'&&known(status)&&known(previous)&&typeof trip==='string'&&trip.length<=20
  &&Array.isArray(asked)&&asked.length<=3&&new Set(asked).size===asked.length&&asked.every(id=>['time','company','place'].includes(id));
 return valid?{found,status,asked,trip,previous}:null
}
/** Keeps known levels for known details. Anything else falls back to the protective default. */
function checkPrivacy(value){
 if(!value||typeof value!=='object'||Array.isArray(value))return null;
 const known=Object.keys(privacyDefaults).filter(key=>Object.hasOwn(value,key)
  &&typeof value[key]==='string'&&Object.hasOwn(privacyLevels,value[key]));
 return known.length?{...privacyDefaults,...Object.fromEntries(known.map(key=>[key,value[key]]))}:null
}
/** Copies checked data into the shared state. */
function applySaved(data){
 ({human,name,look,voice,pace,opener,support,summary,goal,time,privacy}=data);
 demoStep=data.step;worldEntered=data.entered;
 if(data.discovery&&typeof discoveryState!=='undefined')Object.assign(discoveryState,data.discovery)
}
Object.assign(window,{saveDemo,loadDemo,clearDemo});
