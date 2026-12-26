import * as T from '../madras-tramways/three.mjs'
import {OrbitControls} from '../madras-tramways/OrbitControls.mjs'
const stage=document.getElementById('station-stage'),fallback=document.getElementById('station-fallback'),choice=document.getElementById('station-choice'),title=document.getElementById('feature-title'),copy=document.getElementById('feature-copy'),buttons=[...document.querySelectorAll('[data-feature]')]
const meta={central:['Central','Underground','phase1'],egmore:['Egmore','Underground','phase1'],alandur:['Alandur','Elevated interchange','phase1'],airport:['Chennai Airport','Elevated','phase1'],poonamallee:['Poonamallee Bypass','Elevated · Phase 2','c4']}
const explanations={platform:['Platform & track','The rails and platform are a simplified illustration. The underlying footprint comes from the CMRL KML, which does not show platform interiors.'],concourse:['Concourse','The concourse and the gates are illustrative. Their precise locations and dimensions have not been verified from a floor plan.'],access:['Street connection','Entrances, stairs and lifts are illustrated to explain movement through a station. They do not show actual exit positions.'],context:['CMRL footprint','The green base shows the CMRL polygon matched to this station by location. The KML does not name these polygons, so the match needs independent confirmation. Colours and vertical heights are illustrative.']}
try{
 const res=await fetch('station-footprints.json');if(!res.ok)throw Error('Footprints unavailable');const footprints=await res.json()
 const renderer=new T.WebGLRenderer({antialias:true,alpha:true});renderer.setPixelRatio(Math.min(window.devicePixelRatio,2));renderer.outputColorSpace=T.SRGBColorSpace;renderer.shadowMap.enabled=true;renderer.shadowMap.type=T.PCFSoftShadowMap;stage.append(renderer.domElement);fallback.hidden=true
 const scene=new T.Scene(),camera=new T.PerspectiveCamera(35,1,.1,150),orbit=new OrbitControls(camera,renderer.domElement)
 orbit.enableDamping=true;orbit.dampingFactor=.08;orbit.minDistance=10;orbit.maxDistance=60;orbit.maxPolarAngle=Math.PI*.49
 scene.add(new T.HemisphereLight(0xfff9ed,0x9aa99e,2.1))
 const sun=new T.DirectionalLight(0xfff4dd,2.4);sun.position.set(12,22,10);sun.castShadow=true;sun.shadow.mapSize.set(1024,1024);sun.shadow.camera.left=-20;sun.shadow.camera.right=20;sun.shadow.camera.top=20;sun.shadow.camera.bottom=-20;scene.add(sun)
 const mats={footprint:new T.MeshStandardMaterial({color:0x8da991,roughness:.9}),concrete:new T.MeshStandardMaterial({color:0xd0c7b6,roughness:.9}),edge:new T.MeshStandardMaterial({color:0xe7e3d5}),dark:new T.MeshStandardMaterial({color:0x435653,roughness:.8}),track:new T.MeshStandardMaterial({color:0x596563,metalness:.5,roughness:.5}),accent:new T.MeshStandardMaterial({color:0xd5a431}),ground:new T.MeshStandardMaterial({color:0xcac4b5}),roof:new T.MeshStandardMaterial({color:0xb9c8c5,metalness:.25,roughness:.55,side:T.DoubleSide}),train:new T.MeshStandardMaterial({color:0xdde4e1}),blue:new T.MeshStandardMaterial({color:0x307ab0}),glass:new T.MeshStandardMaterial({color:0x789e99,transparent:true,opacity:.55,side:T.DoubleSide})}
 let model,rayObjects=[],elevated=false
 const box=(parent,key,x,y,z,w,h,d,mat)=>{const o=new T.Mesh(new T.BoxGeometry(w,h,d),mat.clone());o.position.set(x,y,z);o.castShadow=true;o.receiveShadow=true;o.userData.feature=key;parent.add(o);if(key)rayObjects.push(o);return o}
 const beam=(parent,key,a,b,r,material)=>{const v=new T.Vector3(...b).sub(new T.Vector3(...a)),o=new T.Mesh(new T.CylinderGeometry(r,r,v.length(),8),material.clone());o.position.copy(new T.Vector3(...a).add(new T.Vector3(...b)).multiplyScalar(.5));o.quaternion.setFromUnitVectors(new T.Vector3(0,1,0),v.normalize());o.userData.feature=key;parent.add(o);rayObjects.push(o)}
 function footprint(parent,pts,y){const shape=new T.Shape();pts.forEach(([x,z],i)=>i?shape.lineTo(x,z):shape.moveTo(x,z));shape.closePath();const geo=new T.ExtrudeGeometry(shape,{depth:.16,bevelEnabled:false}),o=new T.Mesh(geo,mats.footprint.clone());o.rotation.x=-Math.PI/2;o.position.y=y;o.receiveShadow=true;o.userData.feature='context';parent.add(o);rayObjects.push(o)}
 function tracks(y,z){for(const dz of [-.26,.26])box(model,'platform',0,y+.18,z+dz,11.3,.06,.06,mats.track);for(let x=-5.4;x<5.5;x+=.42)box(model,'platform',x,y+.14,z,.09,.06,.8,mats.dark)}
 function roof(y,width){const points=[];for(let i=0;i<=20;i++){const z=-width/2+width*i/20;points.push([z,y+.4+1.1*(1-(2*z/width)**2)])}
 const vertices=[],indices=[];for(const [z,h] of points)vertices.push(-6.1,h,z,6.1,h,z);for(let j=0;j<points.length-1;j++){let n=j*2;indices.push(n,n+1,n+2,n+1,n+3,n+2)}const geo=new T.BufferGeometry();geo.setAttribute('position',new T.Float32BufferAttribute(vertices,3));geo.setIndex(indices);geo.computeVertexNormals();const canopy=new T.Mesh(geo,mats.roof.clone());canopy.userData.feature='platform';canopy.castShadow=true;model.add(canopy);rayObjects.push(canopy)
 for(let x=-5;x<=5;x+=2.5)for(let i=0;i<points.length-1;i++)beam(model,'platform',[x,points[i][1]-.07,points[i][0]],[x,points[i+1][1]-.07,points[i+1][0]],.035,mats.dark)
 }
 function build(){
  if(model){scene.remove(model);model.traverse(o=>{if(o.geometry)o.geometry.dispose();if(o.material)o.material.dispose()})}
  model=new T.Group();scene.add(model);rayObjects=[];const key=choice.value,fp=footprints[key],spec=meta[key];elevated=['alandur','airport','poonamallee'].includes(key);const depth=Math.max(2,Math.min(6,12*fp.depthMetres/fp.widthMetres))
  const ground=elevated?0:-2.7;footprint(model,fp.points,ground)
  if(elevated){
   for(const x of [-4.6,-2.3,0,2.3,4.6])for(const z of [-depth*.32,depth*.32])box(model,'concourse',x,1.15,z,.25,2.3,.25,mats.concrete)
   box(model,'concourse',0,2.35,0,11.5,.22,depth*.8,mats.concrete)
  }else{
   box(model,'context',-6.6,-1.3,0,.3,2.6,depth+1,mats.ground)
   box(model,'context',0,-1.3,-depth/2-.3,13,2.6,.3,mats.ground)
   box(model,'concourse',-3.5,-1.2,0,4.7,.18,depth*.8,mats.concrete)
  }
  const lower=elevated?2.6:-2.5
  box(model,'platform',0,lower,0,11.5,.2,depth*.7,mats.edge);tracks(lower,0)
  for(const z of [-depth*.3,depth*.3])box(model,'platform',0,lower+.13,z,11.2,.02,.06,mats.accent)
  if(key==='alandur'){
   for(const x of [-5,-2.5,0,2.5,5])for(const z of [-depth*.35,depth*.35])box(model,'platform',x,4.3,z,.18,3.2,.18,mats.dark)
   box(model,'platform',0,5.7,0,11.6,.25,depth*.82,mats.concrete);tracks(5.84,0);roof(6,depth*.85)
  }else if(elevated){for(const x of [-5,-2.5,0,2.5,5])for(const z of [-depth*.35,depth*.35])box(model,'platform',x,lower+1.35,z,.13,2.7,.13,mats.dark);roof(lower+2.6,depth*.82)}
  for(let i=0;i<10;i++){const x=-4+i*.38,y=elevated?.1+i*.24:-2.45+i*.14;box(model,'access',x,y,depth*.25,.4,.09,.48,mats.edge)}
  box(model,'access',4,elevated?1.2:-.6,depth*.35,.7,elevated?2.3:1.2,.7,mats.glass)
  if(key==='alandur')for(let i=0;i<10;i++)box(model,'access',-2+i*.3,2.8+i*.29,depth*.2,.32,.09,.46,mats.edge)
  orbit.target.set(0,elevated?2.1:-.8,0);camera.position.set(16,14,20);orbit.update()
  title.textContent=spec[0]+' · '+spec[1];copy.textContent='Candidate outline matched by location from CMRL’s '+(spec[2]==='phase1'?'Phase 1':'Phase 2')+' map. The selected polygon spans roughly '+Math.round(fp.widthMetres)+' × '+Math.round(fp.depthMetres)+' metres after geographic projection. The 3D structure is a simplified reconstruction.'
  buttons.forEach(b=>b.setAttribute('aria-pressed','false'))
 }
 function resize(){if(!stage.clientWidth||!stage.clientHeight)return;renderer.setSize(stage.clientWidth,stage.clientHeight,false);camera.aspect=stage.clientWidth/stage.clientHeight;camera.updateProjectionMatrix()}
 new ResizeObserver(resize).observe(stage)
 function show(key){buttons.forEach(b=>b.setAttribute('aria-pressed',String(b.dataset.feature===key)));title.textContent=explanations[key][0];copy.textContent=explanations[key][1];model.traverse(o=>{if(o.isMesh&&o.userData.feature)o.material.emissive?.setHex(o.userData.feature===key?0x22200b:0)})}
 buttons.forEach(b=>b.addEventListener('click',()=>show(b.dataset.feature)));choice.addEventListener('change',build)
 document.getElementById('station-reset').addEventListener('click',()=>{camera.position.set(16,14,20);orbit.target.set(0,elevated?2.1:-.8,0);orbit.update()})
 document.getElementById('station-plan').addEventListener('click',()=>{camera.position.set(.01,32,.01);orbit.target.set(0,elevated?2.1:-.8,0);orbit.update()})
 let start;renderer.domElement.addEventListener('pointerdown',e=>start=[e.clientX,e.clientY]);renderer.domElement.addEventListener('pointerup',e=>{if(!start||Math.hypot(e.clientX-start[0],e.clientY-start[1])>5)return;const b=renderer.domElement.getBoundingClientRect(),v=new T.Vector2((e.clientX-b.left)/b.width*2-1,-(e.clientY-b.top)/b.height*2+1),ray=new T.Raycaster();ray.setFromCamera(v,camera);const hit=ray.intersectObjects(rayObjects)[0];if(hit?.object.userData.feature)show(hit.object.userData.feature)})
 build();resize();let visible=false;new IntersectionObserver(entries=>{visible=entries[0].isIntersecting;if(visible)resize()}).observe(stage);renderer.setAnimationLoop(()=>{if(visible){orbit.update();renderer.render(scene,camera)}})
}catch(error){console.error(error);fallback.textContent='The station view could not be loaded. You can still explore the map and linked CMRL plans.'}
