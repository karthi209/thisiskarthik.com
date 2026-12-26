import * as T from './three.mjs'
import {OrbitControls} from './OrbitControls.mjs'
import {GLTFLoader} from './GLTFLoader.mjs'
const view=document.querySelector('#studio'), renderer=new T.WebGLRenderer({antialias:true,alpha:true})
const scene=new T.Scene(), camera=new T.PerspectiveCamera(32,1,.04,150)
const controls=new OrbitControls(camera,renderer.domElement)
controls.minDistance=.4
controls.maxDistance=70
renderer.setPixelRatio(Math.min(devicePixelRatio,2))
const key=new T.DirectionalLight(0xfff4de,2.3)
key.position.set(8,10,6)
scene.add(key,new T.HemisphereLight(0xffffff,0xe3d5c8,1.95))

const mat=(color,roughness=.9,metalness=0)=>new T.MeshStandardMaterial({color,roughness,metalness})
const road=mat(0xb4a999), pavement=mat(0xd1c1a5), iron=mat(0x474b48,.5,.7), rail=mat(0x90918a,.3,.75)
function box(x,y,z,a,b,c,m){let o=new T.Mesh(new T.BoxGeometry(a,b,c),m);o.position.set(x,y,z);scene.add(o);return o}
function pole(x,z){box(x,3,z,.1,6,.1,iron);box(x,6,z,.25,.12,.25,iron)}
box(0,-.09,0,22,.17,8,road)
for(const z of [-3.55,3.55]){box(0,.03,z,22,.16,.9,pavement);box(0,.12,z-Math.sign(z)*.48,22,.18,.08,iron)}
for(const z of [-.82,.82]){box(0,.015,z,22,.03,.16,iron);box(0,.035,z,22,.025,.055,rail)}
for(let x=-10;x<=10;x+=.52)for(const z of [-.82,.82])box(x,.022,z,.06,.01,.28,iron)
for(const x of [-9,9]){pole(x,-3.1);box(x,5.9,0,.06,.06,6.2,iron)}
box(0,5.85,0,19,.035,.035,iron)
const rng=(n)=>{let v=Math.sin(n*156.27)*43758.545;return v-Math.floor(v)}
for(let j=0;j<100;j++){let x=rng(j)*21-10.5,z=rng(j+500)*6.5-3.25;if(Math.abs(Math.abs(z)-.82)<.12)continue;box(x,.003,z,.05+rng(j+4)*.16,.006,.015,mat(j%3?0x9d9283:0xc2b5a2))}
view.append(renderer.domElement)
let model,active,angle=0
const render=()=>{if(model&&view.clientWidth)renderer.render(scene,camera)}
controls.addEventListener('change',render)
function resize(){
 if(!view.clientWidth)return
 camera.aspect=view.clientWidth/view.clientHeight
 camera.updateProjectionMatrix()
 renderer.setSize(view.clientWidth,view.clientHeight)
 preset(angle)
}
new ResizeObserver(resize).observe(view)
export function preset(i){
 angle=i
 let d=Math.max(active==='long'?15:12,(active==='long'?26:20)/camera.aspect)
 let [x,y,z,h]=[[.56*d,.26*d,.84*d,2.2],[0,0,d,2.25],[6+Math.max(5,6/camera.aspect),0,0,1.9],[0,.15,.01,1.72],[2,Math.max(23,20/camera.aspect),2,2.4]][i]
 if(i===3){camera.position.set(active==='long'?3.9:2.45,1.91,.03);controls.target.set(0,1.42,0);camera.fov=68}else{camera.position.set(x,h+y,z);controls.target.set(0,h,0);camera.fov=32}
 camera.updateProjectionMatrix()
 controls.update()
 render()
}
const models={}
export async function select(id){
 active=id
 view.querySelector('canvas').hidden=true
 models[id]??=new GLTFLoader().loadAsync('./'+id+'.glb')
 const car=(await models[id]).scene
 if(active!==id)return
 if(model)scene.remove(model)
 model=car
 scene.add(car)
 resize()
 preset(0)
 view.querySelector('img').hidden=true
 renderer.domElement.hidden=false
}
