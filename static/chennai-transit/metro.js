(()=>{
const stage=document.getElementById('metro-stage'),map=document.getElementById('metro-map'),pin=document.getElementById('metro-pin'),input=document.getElementById('map-search'),results=document.getElementById('map-results'),W=1515.27,H=1868.67
let x=0,y=0,k=1,labels=[],pointers=new Map(),distance=0,dragged=false
const paint=()=>{x=Math.max(stage.clientWidth*.15-W*k,Math.min(stage.clientWidth*.85,x));y=Math.max(stage.clientHeight*.15-H*k,Math.min(stage.clientHeight*.85,y));map.style.transform=`translate(${x}px,${y}px) scale(${k})`;map.style.setProperty('--map-scale',k)}
const fit=()=>{k=Math.min(stage.clientWidth/W,stage.clientHeight/H);x=(stage.clientWidth-W*k)/2;y=(stage.clientHeight-H*k)/2;paint()}
const zoom=(factor,cx=stage.clientWidth/2,cy=stage.clientHeight/2)=>{const next=Math.max(Math.min(stage.clientWidth/W,stage.clientHeight/H)*.8,Math.min(5,k*factor));factor=next/k;x=cx-(cx-x)*factor;y=cy-(cy-y)*factor;k=next;paint()}
const focus=(item)=>{k=Math.max(1.7,stage.clientWidth/320);x=stage.clientWidth/2-item[1]*W*k;y=stage.clientHeight/2-item[2]*H*k;pin.style.left=item[1]*100+'%';pin.style.top=item[2]*100+'%';pin.hidden=false;paint()}
fetch('stations.json').then(r=>r.ok?r.json():[]).then(stations=>{for(const st of stations)if(!labels.some(a=>a[0]===st.name))labels.push([st.name,st.x,st.y])}).catch(()=>{});
fetch('labels.json').then(r=>{if(!r.ok)throw Error();return r.json()}).then(data=>{labels.push(...data)}).catch(()=>{results.textContent='Search is unavailable. You can still move and zoom the map.'})
input.addEventListener('input',()=>{results.replaceChildren();const q=input.value.trim().toLowerCase();if(!q){results.textContent='Search the labels in the original drawing.';return}const found=labels.filter(a=>a[0].toLowerCase().includes(q)).slice(0,18);if(!found.length)results.textContent='No matching labels found.';for(const item of found){const b=document.createElement('button');b.type='button';b.textContent=item[0];b.onclick=()=>{focus(item);input.blur()};results.append(b)}})
document.getElementById('zoom-in').onclick=()=>zoom(1.4)
document.getElementById('zoom-out').onclick=()=>zoom(1/1.4)
document.getElementById('zoom-fit').onclick=fit
stage.addEventListener('wheel',e=>{e.preventDefault();const r=stage.getBoundingClientRect();zoom(Math.exp(-e.deltaY*.0015),e.clientX-r.left,e.clientY-r.top)},{passive:false})
stage.addEventListener('pointerdown',e=>{if(e.target.closest('button'))return;stage.setPointerCapture(e.pointerId);pointers.set(e.pointerId,[e.clientX,e.clientY]);distance=0;dragged=false})
stage.addEventListener('pointermove',e=>{const old=pointers.get(e.pointerId);if(!old)return;pointers.set(e.pointerId,[e.clientX,e.clientY]);if(pointers.size===2){const [a,b]=pointers.values();const d=Math.hypot(a[0]-b[0],a[1]-b[1]),r=stage.getBoundingClientRect();if(distance)zoom(d/distance,(a[0]+b[0])/2-r.left,(a[1]+b[1])/2-r.top);distance=d}else{x+=e.clientX-old[0];y+=e.clientY-old[1];dragged=true;paint()}})
stage.addEventListener('pointerup',e=>{if(!dragged&&pointers.size===1){const r=stage.getBoundingClientRect(),px=(e.clientX-r.left-x)/k/W,py=(e.clientY-r.top-y)/k/H;const found=labels.map(a=>({a,d:Math.hypot((a[1]-px)*W,(a[2]-py)*H)})).sort((a,b)=>a.d-b.d)[0];if(found&&found.d<24/k){input.value=found.a[0];input.dispatchEvent(new Event('input'));focus(found.a)}}pointers.delete(e.pointerId);distance=0});stage.addEventListener('pointercancel',e=>{pointers.delete(e.pointerId);distance=0})
stage.addEventListener('keydown',e=>{if(e.key==='+'||e.key==='=')zoom(1.3);else if(e.key==='-')zoom(1/1.3);else if(e.key.startsWith('Arrow')){e.preventDefault();x+=e.key==='ArrowLeft'?40:e.key==='ArrowRight'?-40:0;y+=e.key==='ArrowUp'?40:e.key==='ArrowDown'?-40:0;paint()}})
new ResizeObserver(()=>fit()).observe(stage);fit()
})();
(()=>{
const buttons=document.querySelectorAll('[data-route]'),overlay=document.getElementById('metro-routes-overlay'),shade=document.getElementById('metro-shade'),note=document.getElementById('route-note')
let selected='all'
const descriptions={all:'The original artwork includes future and proposed sections. Select a corridor to highlight its alignment as drawn.',blue:'Corridor 1 · Blue. The dotted Airport–Kilambakkam extension is a proposal and is not included in this highlight.',green:'Corridor 2 · Green. The highlight follows the original artwork.',purple:'Corridor 3 · Purple. Under construction. The highlighted route follows the original drawing.',yellow:'Corridor 4 · Yellow. Poonamallee Bypass–Vadapalani is open. Other portions are under construction. The original artwork shows this corridor in orange.',red:'Corridor 5 · Red. Under construction. The highlighted route follows the original drawing.'}
function apply(){buttons.forEach(b=>{b.setAttribute('aria-pressed',b.dataset.route===selected);b.classList.toggle('is-selected',b.dataset.route===selected)});shade.hidden=selected==='all';note.textContent=descriptions[selected];const svg=overlay;if(!svg.firstElementChild)return;svg.querySelectorAll('g[class^="route-"]').forEach(g=>g.style.display=g.classList.contains('route-'+selected)?'':'none')}
fetch('routes.svg').then(r=>{if(!r.ok)throw Error();return r.text()}).then(svg=>{overlay.innerHTML=svg;apply()}).catch(()=>{note.textContent='Route highlighting is unavailable. You can still explore the map.'});buttons.forEach(b=>b.addEventListener('click',()=>{selected=b.dataset.route;apply()}));apply()
})()

;(()=>{
const layer=document.getElementById('station-markers'), info=document.getElementById('station-info'),map=document.getElementById('metro-map')
const metro='https://travelplanner.chennaimetrorail.org/',yellow='https://chennaimetrorail.org/wp-content/uploads/2026/11/Sep-Oct-2026-Newsletter-Final.pdf#page=1',rail='https://sr.indianrailways.gov.in/sr-view/HQ/Head%20Quarter/1773409244655-No.PUB-MAS-2026-03-11.pdf#page=1'
fetch('stations.json').then(r=>{if(!r.ok)throw Error();return r.json()}).then(stations=>{
 const groups=new Map()
 for(const st of stations){const key=st.x+','+st.y;if(!groups.has(key))groups.set(key,[]);groups.get(key).push(st)}
 for(const entries of groups.values()){
  const st=entries[0],button=document.createElement('button')
  button.type='button';button.className='station-marker';button.style.left=(st.x*100)+'%';button.style.top=(st.y*100)+'%';button.setAttribute('aria-label',st.name+' · '+entries.map(e=>e.route).join(', '))
  const show=e=>{e.stopPropagation();info.replaceChildren();info.hidden=false;const title=document.createElement('strong');title.textContent=st.name;const detail=document.createElement('span');detail.textContent=entries.map(e=>e.route).join(' · ')+' · operating as reported by operator';const link=document.createElement('a');link.href=entries.some(e=>e.route==='Yellow open')?yellow:entries.some(e=>e.route==='MRTS')?rail:metro;link.textContent='Operator source ↗';link.target='_blank';link.rel='noopener';info.append(title,detail,link);info.scrollIntoView({block:'nearest'})}
  button.addEventListener('pointerdown',e=>e.stopPropagation());button.addEventListener('click',show);layer.append(button)
 }
}).catch(()=>{info.hidden=false;info.textContent='Station details could not be loaded. The map remains available.'})
})()

;(()=>{
const stories={
 central:{title:'Central · a city in motion',text:'Trams once passed through the Central station area, connecting the railway to neighbourhoods across Madras. Today, the Metro and suburban networks meet here.',source:'https://madrasmusings.com/vol-27-no-21/metros-ancestor-remembered/',query:'Central Metro',tram:'Central Station'},
 egmore:{title:'Egmore · a railway journey begins',text:'A 1913 railway guide describes a tram service between Egmore and Royapuram, passing Central and Custom House. Egmore remains a meeting place for railway and Metro journeys.',source:'https://kkv2025.blr1.cdn.digitaloceanspaces.com/GEN_144.pdf#page=21',query:'Egmore Metro',tram:'Egmore'},
 ticket:{title:'A Sunday ticket · four annas',text:'One passenger remembered a Sunday go-as-you-please tram ticket for four annas. Imagine setting out with a ticket and choosing where to get off along the way.',source:'https://madrasmusings.com/vol-27-no-21/metros-ancestor-remembered/',query:'Central Metro',tram:'Central Station'},
 triplicane:{title:'Triplicane · the ride to the coast',text:'Trams once served Triplicane and Barber’s Bridge. The MRTS now serves the neighbourhood at Tiruvallikeni, near the coast. The two maps are schematic and show different eras.',source:'https://www.ijmra.us/project%20doc/2020/IJRSS_FEBRUARY2020/IJRSS22-Feb20-PoonamAsk.pdf#page=12',query:'Thiruvallikeni',tram:'Triplicane'}
}
let active='central'
const tabs=document.querySelectorAll('[data-story]'),title=document.getElementById('story-title'),text=document.getElementById('story-text'),source=document.getElementById('story-source'),tram=document.getElementById('story-tram'),show=document.getElementById('story-show')
function select(key){active=key;const s=stories[key];tabs.forEach(b=>b.setAttribute('aria-pressed',b.dataset.story===key));title.textContent=s.title;text.textContent=s.text;source.href=s.source;tram.href=new URL('../madras-tramways/?stop='+encodeURIComponent(s.tram)+'#map',location.href).href}
tabs.forEach(b=>b.addEventListener('click',()=>select(b.dataset.story)))
show.addEventListener('click',()=>{const input=document.getElementById('map-search');input.value=stories[active].query;input.dispatchEvent(new Event('input'));const result=document.querySelector('#map-results button');if(result)result.click();document.getElementById('metro-stage').scrollIntoView({behavior:matchMedia('(prefers-reduced-motion: reduce)').matches?'instant':'smooth',block:'center'})})
})()
