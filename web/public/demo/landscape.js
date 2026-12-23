// Local G1 illustrations. All positions are in the same map coordinate system.
const $=id=>document.getElementById(id);
let seed=123;
function rand(){seed=seed*16807%2147483647;return seed/2147483647}
const many=(n,f)=>Array.from({length:n},(_,i)=>f(i)).join('');
let ratio=1;
const group=(x,y,s,art)=>`<g transform="translate(${x},${y}) scale(${s},${s*ratio})">${art}</g>`;
function pine(x,y,s,c){
 return group(x,y,s,`<path fill="${c}" d="M-2 0v-10h-20l10-15h-6l10-16h-5L0-72 13-41H8l10 16h-6l10 15H2V0Z"/>`);
}
function house(x,y,s,roof='#b8674c',wall='#ffdf9f'){
 return group(x,y,s,`<path fill="#384d662e" d="M-48 0 7 22 83 1 18-16Z"/><path fill="${wall}" d="M-40-46 0-75 40-46V0L0 16-40 0Z"/><path fill="#51385535" d="M0-30 40-46V0L0 16Z"/><path fill="${roof}" d="M-48-45 -16-84 22-97 48-59 2-34Z"/><path fill="#ffe7ad" d="M-38-46 -16-77 4-35Z"/><path fill="#492f443d" d="M-16-84 22-97 48-59 2-34Z"/><path d="M-44-46 -16-84 3-34 48-57" stroke="#fff2cb" stroke-width="4" fill="none"/><path fill="#735366" d="M-30 4v-27q8-10 14 3V9Z"/>${[-6,10,25].map(a=>`<rect x="${a}" y="${a===25?-32:-23}" width="9" height="15" rx="3" fill="#fff6ae" stroke="#8d6060" stroke-width="2"/>`).join('')}`);
}
function landscape(){
 seed=123;
 const h=Math.min(1070,Math.max(780,1440*innerHeight/innerWidth)),Y=h*.64;
 const mountains=(start,color,delta)=>`<path fill="${color}" d="M0 ${h} V${start} ${many(49,i=>'L'+(i*30)+' '+(start+delta*Math.sin(i*.17)+Math.sin(i*.45)*19+rand()*19))} V${h}Z"/>`;
 const ridge=(x,right)=>Y+68+(right?1440-x:x)*(h*.00052)+26*Math.sin(x*.008);
 ratio=Math.min(1.2,h*innerWidth/(1440*innerHeight));
 $('sky').innerHTML=`<svg viewBox="0 0 1440 ${h}" preserveAspectRatio="none" xmlns="http://www.w3.org/2000/svg">
 <defs><linearGradient id="dusk" x2="0" y2="1"><stop stop-color="#10204b"/><stop offset=".34" stop-color="#40518b"/><stop offset=".53" stop-color="#af83aa"/><stop offset=".64" stop-color="#ffa98a"/><stop offset=".73" stop-color="#ffdc9e"/><stop offset="1" stop-color="#475589"/></linearGradient>
 <linearGradient id="sea" x2="0" y2="1"><stop stop-color="#ffc3a0"/><stop offset=".29" stop-color="#a497bf"/><stop offset="1" stop-color="#344b77"/></linearGradient>
 <radialGradient id="light"><stop stop-color="#fffacc"/><stop offset=".26" stop-color="#ffcd81" stop-opacity=".5"/><stop offset="1" stop-color="#ffe4b0" stop-opacity="0"/></radialGradient></defs>
 <rect width="1440" height="${h}" fill="url(#dusk)"/>
 ${many(210,()=>`<circle cx="${rand()*1440}" cy="${rand()*Y}" r="${rand()*1.65+.45}" fill="#fff3ce" opacity="${.35+rand()*.65}" style="animation:twinkle ${2+rand()*5}s ${-rand()*6}s ease-in-out infinite"/>`)}
 ${many(17,()=>group(rand()*1440,rand()*Y*.85,.3+rand()*.7,'<path fill="#fff2ca" d="M0-10Q1 0 8 0Q0 1 0 10Q-1 0-8 0Q0-1 0-10"/>'))}
 ${group(1190,Y*.20,innerWidth<650?1.48:.87,'<circle r="135" fill="url(#light)" opacity=".28"/><path d="M19-35A41 41 0 1 0 42 18A39 39 0 0 1 19-35" fill="#ffe7b0"/>')}
 ${many(20,()=>`<ellipse cx="${rand()*1440}" cy="${Y-85+rand()*120}" rx="${30+rand()*155}" ry="${rand()*4+1}" fill="#ffdfb0" opacity=".24"/>`)}
 ${mountains(Y-7,'#a57899',49)}${mountains(Y+21,'#726a98',35)}
 <rect y="${Y+68}" width="1440" height="${h}" fill="url(#sea)"/>
 ${many(135,()=>`<rect x="${rand()*1440}" y="${Y+70+rand()*h*.32}" width="${rand()*68}" height="2" rx="1" fill="#ffe9bc" opacity=".48"/>`)}
 ${[false,true].map(right=>{
 let xs=Array.from({length:64},(_,i)=>right?1440-i*10:i*10);
 return '<path fill="#414f78" d="M'+xs[0]+' '+h+xs.map(x=>'L'+x+' '+ridge(x,right)).join('')+'L'+(right?620:820)+' '+h+'Z"/>'+xs.map(x=>pine(x,ridge(x,right)+6,.22+rand()*.68,'#414f78')).join('')+
 xs.filter((_,i)=>i%(innerWidth<650?9:5)===0).map(x=>house(x,ridge(x,right)+28,(innerWidth<650?.68:.35)+rand()*.42,'#633e65','#f9b383')).join('');
 }).join('')}
 <path d="M0 ${h}V${Y+90} Q430 ${h-15} 720 ${h-44} T1440 ${Y+130}V${h}Z" fill="#172e50"/>
 ${many(72,i=>{let x=i*21;return pine(x,h+32,.25+Math.pow(Math.abs(x-720)/720,2)*(2+rand()*3),'#102846')})}
 ${many(54,()=>{let x=rand()*1440,y=h-rand()*94;return group(x,y,rand()+.35,'<circle r="13" fill="url(#light)" opacity=".33"/><circle r="2" fill="#ffe7a0"/>')})}
 </svg>`;
 ratio=1;
}
landscape();
const sites=[
 ['Home',420,498,'Your private retreat. Your notes and conversations stay here.'],
 ['The Plaza',758,507,'A fountain marks the crossroads of the island.'],
 ['The Café',566,722,'A quiet terrace for a first conversation.'],
 ['The Arena',1090,397,'Two courts for casual rallies and friendly games.'],
 ['The District',1070,654,'A workspace for founders and collaborators.'],
 ['The Garden',314,287,'A secluded garden. Romantic introductions require a separate opt-in.'],
 ['The Library',689,237,'A place to learn with a study partner or mentor.'],
 ['The Harbour',812,880,'A port for finding travel companions.'],
 ['The Pavilion',1210,824,'An open-air stage for group events.'],
 ['The Studio',970,199,'A workshop for drawing, making and collaborating.']
];
const paths=[[0,1],[1,3],[0,2],[0,5],[5,6],[6,1],[6,9],[9,3],[3,4],[4,8],[1,4],[1,2],[2,7],[7,8],[1,7]];
function tree(x,y,s){
 let colors=[['#428965','#79b76c'],['#4b8f7c','#90c981'],['#bf7961','#f3ae78'],['#668e48','#b5cb64']][Math.floor(rand()*4)];
 return group(x,y,s,`<ellipse rx="29" ry="10" fill="#38645632"/><path stroke="#745844" stroke-width="6" d="M0 0v-38"/><ellipse cy="-43" rx="24" ry="33" fill="${colors[0]}"/><ellipse cx="-6" cy="-51" rx="19" ry="25" fill="${colors[1]}"/><ellipse cx="-11" cy="-62" rx="8" ry="5" fill="#fffcce55"/>`);
}
function landmark(i){
 const hall=house(0,0,1.18,['#cc6444','','#de7956','','#608894','#c77886','#607fa1','#508da1','#cf7774','#be7b48'][i]);
 switch(i){
 case 1:return '<ellipse rx="104" ry="57" fill="#edd3a2"/><ellipse rx="61" ry="31" fill="#80cacc" stroke="#fff1c9" stroke-width="9"/><path d="M-42 0Q0-99 0-6Q0-99 42 0M0-8V-77" fill="none" stroke="#e6ffff" stroke-width="6" stroke-linecap="round"/>';
 case 3:return '<g transform="matrix(1 .38 -1 .38 -28 -75)"><rect width="178" height="117" rx="6" fill="#479288" stroke="#f5da99" stroke-width="11"/><path fill="none" stroke="#fffde5" stroke-width="3" d="M10 10H168V107H10ZM10 23H168M10 94H168M45 23V94M133 23V94M45 58H133"/><path stroke="#2d6162" stroke-width="6" d="M89 0V117"/></g>';
 case 4:return house(-46,-26,.9,'#6a88ab')+house(28,-28,1.52,'#477e8a','#bee0db')+house(-21,13,.87,'#d07849');
 case 5:return '<ellipse rx="95" ry="46" fill="#86b56f"/>'+many(16,j=>group(76*Math.cos(j*.393),32*Math.sin(j*.393),1,'<circle r="14" fill="#eb949b"/><circle cy="-4" r="7" fill="#ffceaf"/>'))+'<path d="M-26 10V-25A26 26 0 0 1 26-25V10" stroke="#fff5d0" stroke-width="10" fill="none"/>';
 case 6:return house(-47,-8,.85,'#55789d')+house(47,-8,.85,'#55789d')+hall;
 case 7:return '<path d="M-10-12L62 102" stroke="#a16d4a" stroke-width="32"/><path d="M-10-12L62 102" stroke="#f1bd85" stroke-width="29" stroke-dasharray="8 3"/>'+hall;
 case 8:return '<ellipse rx="85" ry="32" fill="#e1a467"/><path d="M-60 0V-66M60 0V-66M0 18V-55" stroke="#fdf2d0" stroke-width="9"/><path d="M-90-50Q-35-75 0-123Q20-79 90-50L0-23Z" fill="#dd725c"/><path d="M-42-36 0-123 42-36 0-23Z" fill="#fff3d2"/>';
 case 2:return hall+many(2,j=>group(j*113-59,16,1,'<path stroke="#814934" stroke-width="4" d="M0 0v-36"/><ellipse cy="-36" rx="27" ry="14" fill="#ec7955"/><path d="M-7-23 0-50 7-23Z" fill="#fff1cf"/>'));
 case 9:return hall+'<path d="M45 8 70-67 97 8M54-28H87" stroke="#76533a" stroke-width="6" fill="none"/><rect x="52" y="-57" width="37" height="42" fill="#fff8e1"/><circle cx="72" cy="-38" r="12" fill="#e68859"/>';
 default:return hall;
 }
}
window.drawMap = function drawMap(){
 seed=45;
 const island='M150 402Q108 309 224 225T509 158Q643 50 810 102Q1056 31 1115 208Q1367 260 1275 484Q1395 548 1307 668Q1458 831 1226 927L1052 910Q812 995 650 923Q452 923 425 811Q171 824 236 660Q44 582 150 402Z';
 const roads=paths.map(([a,b])=>'M'+sites[a][1]+' '+sites[a][2]+'L'+sites[b][1]+' '+sites[b][2]).join('');
 const grove=many(570,()=>{
  let x=rand()*1500,y=rand()*1080;
  if(sites.some(([,a,b])=>Math.hypot(x-a,y-b)<125))return '';
  for(let [k,l] of paths){
   let [,a,b]=sites[k],[,c,d]=sites[l],t=Math.max(0,Math.min(1,((x-a)*(c-a)+(y-b)*(d-b))/((c-a)**2+(d-b)**2)));
   if(Math.hypot(x-a-t*(c-a),y-b-t*(d-b))<38)return '';
  }
  return tree(x,y,.45+rand()*.76);
 });
 $('terrain').innerHTML=`<svg width="1500" height="1080" viewBox="0 0 1500 1080">
 <defs><clipPath id="shore"><path d="${island}"/></clipPath></defs>
 ${many(350,()=>group(rand()*1500,rand()*1080,rand()+.3,'<path d="M-18 0q9 5 18 0t18 0" fill="none" stroke="#bcf0eb" opacity=".63" stroke-width="3"/>'))}
 <path d="${island}" stroke="#a0e1d3" stroke-width="65" fill="#a1cb7d"/>
 <path d="${island}" stroke="#ffdfa4" stroke-width="29" fill="#b8d989"/>
 <g clip-path="url(#shore)">${many(330,()=>`<ellipse cx="${rand()*1500}" cy="${rand()*1080}" rx="${rand()*90}" ry="${rand()*45}" fill="${rand()>.5?'#699760':'#fff3a7'}" opacity=".15"/>`)}
 ${many(1200,()=>`<circle cx="${rand()*1500}" cy="${rand()*1080}" r="2.5" fill="#fffbcb"/>`)}
 <path d="${roads}" stroke="#dfbb7a" stroke-width="34"/><path d="${roads}" stroke="#ffedbf" stroke-width="29"/>
 ${grove}</g>
 ${sites.map(([,x,y],i)=>group(x,y-20,1,landmark(i))).join('')}
 ${[[125,790],[1340,222],[623,1000]].map(([x,y])=>group(x,y,1,'<path fill="#8b5741" d="M-38 0H38L21 14H-18Z"/><path d="M-30-5H0V-62Z" fill="#fff5ce"/><path d="M5-5V-50L32-5Z" fill="#ea886e"/>')).join('')}</svg>
 ${sites.map(([name,x,y],i)=>`<button class="pin" style="left:${x}px;top:${y+26}px" onclick="visit(${i})">${name}</button>`).join('')}
 <div id="traveler"></div>`;
};
