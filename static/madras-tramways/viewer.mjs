
const $=id=>document.getElementById(id),st=[["Washermanpet", 321.5605, 19.0, ["#0e3623"]], ["Royapuram", 403.4505, 11.8, ["#9784bd", "#7b217f"]], ["Custom House", 403.4505, 76.3, ["#9784bd", "#7b217f"]], ["Mannady Street", 361.4105, 87.37, ["#0e3623"]], ["Purasawalkam", 207.4205, 133.0, ["#e52320", "#7ab67b"]], ["Choolai Post Office", 260.71049999999997, 137.3, ["#e52320", "#7ab67b"]], ["Elephant Gate Police Station", 313.9105, 142.0, ["#e52320", "#0e3623"]], ["Broadway", 348.6905, 167.7, ["#e52320", "#0e3623", "#9784bd", "#7b217f", "#f6a316"]], ["Pachaiyappa\u2019s", 356.3205, 167.7, ["#e52320", "#0e3623", "#9784bd", "#7b217f", "#f6a316"]], ["Parry\u2019s Corner", 393.8305, 169.4, ["#e52320", "#9784bd", "#7b217f", "#f6a316"]], ["Egmore", 211.2505, 208.96, ["#9784bd", "#7b217f", "#0e3623", "#f6a316"]], ["Central Station", 282.0605, 192.1, ["#7ab67b", "#9784bd", "#7b217f", "#0e3623", "#f6a316"]], ["Chintadripet", 192.1105, 243.5, ["#9784bd", "#0e3623", "#f6a316"]], ["Harris Bridge", 225.1605, 268.8, ["#f6a316", "#0e3623", "#9784bd"]], ["Mount Road Round Tana", 283.5405, 314.79, ["#f6a316", "#9784bd", "#0e3623"]], ["Triplicane", 298.8005, 367.58, ["#0e3623"]], ["Ice House Road", 289.9505, 411.67, ["#0e3623"]], ["Barber\u2019s Bridge", 289.9505, 453.68, ["#0e3623"]], ["Govt. Royapettah Hospital", 228.20049999999998, 421.52, ["#f6a316", "#9784bd"]], ["Royapettah Police Station", 228.20049999999998, 431.24, ["#f6a316", "#9784bd"]], ["Luz Church Road", 229.6705, 504.0, ["#f6a316", "#9784bd"]], ["Mylapore", 266.3705, 504.0, ["#f6a316", "#9784bd", "#0e3623"]], ["San Thome", 335.71049999999997, 503.22, ["#0e3623"]]],svg=$('svg1'),tabs=[...document.querySelectorAll('#map-panel nav button')],routes=[
['Mylapore – Royapuram','Parry’s Corner','#9784bd',[58],[21,20,19,18,14,13,12,10,11,7,8,9,2,1]],
['Triplicane – Washermanpet','China Bazaar','#0e3623',[70,67,78],[15,14,13,12,10,11,6,7,8,3,0]],
['Purasawalkam – Parry’s Corner','Elephant Gate','#e52320',[66],[4,5,6,7,8,9]],
['Purasawalkam – Central Station','Wall Tax Road','#7ab67b',[64],[4,5,11]],
['Parry’s Corner – Mount Road','Chintadripet','#f6a316',[73,72],[9,8,7,11,10,12,13,14]],
['Egmore – Royapuram','Parry’s Corner','#7b217f',[65],[10,11,7,8,9,2,1]]],
places=[['George Town',880,441],['Egmore & Central',630,692],['Purasawalkam',440,575],['Fort St George',905,700],['Triplicane',675,1050],['Mylapore & San Thome',701,1410],['Royapuram',975,242]]

let mode=0,x,y,k,sel=-1,W,H,drag=false,pts=new Map,dist
const w=()=>stage.clientWidth,h=()=>stage.clientHeight
function paint(){x=Math.min(w()*.83,Math.max(w()*.17-W*k,x));y=Math.min(h()*.83,Math.max(h()*.17-H*k,y));canvas.style.transform='translate('+x+'px,'+y+'px) scale('+k+')'}
function focusAt(a,b,s){k=s;x=w()/2-(a+4)*k;y=h()/2+18-(b+4)*k;paint()}
function fit(){k=Math.min(w()/W,(h()-70)/H);x=(w()-W*k)/2;y=(h()-H*k)/2+29;paint()}
function home(){if(mode===0)focusAt(293,211,w()<560?w()/227:Math.min(w()/306,h()/252));else if(mode===1)focusAt(774,810,Math.max(w()/950,h()/1240));else fit()}
function zoom(f,a=w()/2,b=h()/2){f=Math.min(mode===1?4:18,Math.max(Math.min(w()/W,(h()-70)/H),k*f))/k;x=a+(x-a)*f;y=b+(y-b)*f;k*=f;paint()}
function mark(i){sel=i;routes.forEach((r,j)=>r[3].forEach(n=>{$('path'+n).style.opacity=i<0||i===j?1:.12}));svg.querySelectorAll('[data-stop]').forEach(e=>e.style.opacity=i<0||st[e.dataset.stop][3].includes(routes[i][2])?1:.24)}
function sw(c){return '<i style="background:'+c+'"></i>'}
function stopAt(i){const [name,a,b,cols]=st[i];focusAt(a,b,Math.min(7,w()/105));y-=h()*.1;paint();popup.hidden=false;popup.innerHTML='<button aria-label="Close" onclick="popup.hidden=true">×</button><h3>'+name+'</h3>'+routes.map(r=>cols.includes(r[2])?'<div>'+sw(r[2])+r[0]+(r[4].includes(i)?'':' · dashed')+'</div>':'').join('')}
function route(i){document.querySelector('#map-panel aside').scrollTop=0;popup.hidden=true;q.value='';mark(i);const ps=routes[i][4].map(n=>st[n]),xs=ps.map(p=>p[1]),ys=ps.map(p=>p[2]),l=Math.min(...xs),t=Math.min(...ys),r=Math.max(...xs),b=Math.max(...ys);focusAt((l+r)/2,(t+b)/2,Math.min((w()-48)/(r-l+75),(h()-80)/(b-t+35)));render()}
function row(html,fn){let el=document.createElement('button');el.innerHTML='<span>'+html+'</span>';el.onclick=fn;list.append(el)}
function render(){list.innerHTML='';let text=q.value.toLowerCase().replace(/[’']/g,'');category.textContent=mode===1?'Jump to a district':mode===2?'Original artwork':text?'Matching stops':sel<0?'Services':'Stops on this route'
note.innerHTML=mode===0?'<i class=dash></i> Earlier or uncertain through service':mode===1?'Baedeker’s 1914 plan · Select an area to zoom in.':'The complete print edition, including the key and source links.'
if(mode===2){row('Fit poster to screen',fit);return}
if(mode===1)places.forEach(([name,a,b])=>{if(name.toLowerCase().includes(text))row(name,()=>focusAt(a*1.245,b*1.245,Math.max(1.3,w()/650)))})
else if(text||sel>=0){if(!text)list.innerHTML='<h3 style="margin:10px 0">'+sw(routes[sel][2])+routes[sel][0]+'</h3>';(text?st.map((_,i)=>i):routes[sel][4]).forEach(i=>{if(st[i][0].toLowerCase().replace(/[’']/g,'').includes(text))row(st[i][0],()=>{if(text)mark(-1);q.blur();stopAt(i)})})}
else routes.forEach(([name,via,c],i)=>{row(name+'<em>via '+via+'</em>',()=>route(i));list.lastChild.insertAdjacentHTML('afterbegin',sw(c))})
if(!list.children.length)list.textContent='No matches. Try a shorter name.'}
function change(i){mode=i;mark(-1);q.value='';popup.hidden=true;svg.hidden=i!==0;svg.style.display=i===0?'block':'none';plan.hidden=i!==1;poster.hidden=i!==2;canvas.className=i===0?'net':'';W=i===1?1432:499.13068;H=i===1?2380:558;canvas.style.width=W+'px';canvas.style.height=H+'px';tabs.forEach((t,j)=>{t.classList.toggle('active',i===j);t.setAttribute('aria-pressed',i===j)});year.textContent=['Madras · 1950','Madras · 1914','1895 — 1953'][i];heading.textContent=['Tram routes','The city plan','Original poster'][i];q.parentNode.hidden=i===2;q.placeholder=i===1?'Find a district':'Find a stop';reset.hidden=i===2;render();home();document.querySelector('#map-panel aside').scrollTop=0}
tabs.forEach((t,i)=>t.onclick=()=>change(i));reset.onclick=()=>change(mode);q.oninput=render
routes.forEach((r,i)=>r[3].forEach(n=>{$('path'+n).classList.add('line');$('path'+n).onclick=()=>{if(!mode&&!drag)route(i)}}))
svg.onclick=e=>{let t=e.target.closest('[data-stop]');if(!mode&&!drag&&t)stopAt(+t.dataset.stop)}
stage.onwheel=e=>{e.preventDefault();let b=stage.getBoundingClientRect();zoom(Math.exp(-e.deltaY*.0016),e.clientX-b.left,e.clientY-b.top)}
stage.onpointerdown=e=>{if(e.target.closest('a'))return;pts.set(e.pointerId,e);drag=pts.size>1;dist=0;e.target.setPointerCapture(e.pointerId)}
stage.onpointermove=e=>{let prev=pts.get(e.pointerId);if(!prev)return;let dx=e.clientX-prev.clientX,dy=e.clientY-prev.clientY;if(!drag&&Math.hypot(dx,dy)<4)return;drag=true;pts.set(e.pointerId,e);if(pts.size===2){let [a,b]=pts.values(),d=Math.hypot(a.clientX-b.clientX,a.clientY-b.clientY),box=stage.getBoundingClientRect();if(dist)zoom(d/dist,(a.clientX+b.clientX)/2-box.left,(a.clientY+b.clientY)/2-box.top);dist=d}else{x+=dx;y+=dy;paint()}}
stage.onpointerup=stage.onpointercancel=e=>pts.delete(e.pointerId)
stage.onkeydown=e=>{let a=e.key;if(a==='+'||a==='=')zoom(1.3);if(a==='-')zoom(.77);if(a.startsWith('Arrow')){e.preventDefault();x+=a==='ArrowLeft'?50:a==='ArrowRight'?-50:0;y+=a==='ArrowUp'?50:a==='ArrowDown'?-50:0;paint()}}
window.onresize=()=>{if(document.activeElement!==q&&popup.hidden)home()};change(0)


const carButtons=[...document.querySelectorAll('#types button')],views=[...document.querySelectorAll('#angles button')]
let selectedCar='long',viewer
async function car(id){
 selectedCar=id
 const long=id==='long'
 carButtons.forEach((btn,i)=>btn.setAttribute('aria-pressed',i===Number(!long)))
 carname.textContent=long?'Custom House':'Triplicane'
 cartext.textContent=long?'Look for the regulator handle on the front platform and the pulley at the end of the raised pole. A wartime photograph shows the Lodhra advertisement and destination board. K. Balakesari remembered grey sides and red and grey ends.':'K. Balakesari recalls shorter cars in crowded Triplicane. This study borrows the long car’s details to suggest a shorter body. The Triplicane board and window count are conjectural.'
 glb.href=id+'.glb'
 const img=studio.querySelector('img')
 img.src=id+'.png';img.hidden=false;angles.hidden=true
 try{
 viewer=await import('./inspect.mjs')
 await viewer.select(id)
 if(id!==selectedCar)return
 how.textContent='Drag to rotate · Scroll or pinch to zoom · Right-drag or use two fingers to pan'
 angles.hidden=false
 highlight(0)
 }catch(err){how.textContent='Showing a Blender still. Open the GLB in a 3D viewer to inspect the model.'}
}
function highlight(i){views.forEach((btn,j)=>btn.setAttribute('aria-pressed',i===j))}
views.forEach((btn,i)=>btn.onclick=()=>{viewer.preset(i);highlight(i)})
function showPanel(){
 const key=['cars','sources'].includes(location.hash.slice(1))?location.hash.slice(1):'map'
 document.querySelectorAll('#map-panel,#cars,#sources').forEach(el=>el.hidden=el.id!==(key==='map'?'map-panel':key))
 document.querySelectorAll('.tram-links a').forEach(el=>el.setAttribute('aria-pressed',el.hash==='#'+key))
 if(key==='cars')car(selectedCar)
 if(key==='map')home()
}
window.addEventListener('hashchange',showPanel);showPanel()

;(()=>{const name=new URLSearchParams(location.search).get('stop');if(!name)return;const index=st.findIndex(row=>row[0].toLowerCase()===name.toLowerCase());if(index<0)return;requestAnimationFrame(()=>{showPanel();stopAt(index)})})()
