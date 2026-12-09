const test = require('node:test');
const assert = require('node:assert/strict');
const fs = require('node:fs');
const vm = require('node:vm');
const path = require('node:path');

function style() {
  const values = new Map();
  return {
    getPropertyValue:name => values.get(name)?.[0] || '',
    getPropertyPriority:name => values.get(name)?.[1] || '',
    setProperty:(name,value,priority='') => values.set(name,[value,priority]),
    removeProperty:name => values.delete(name),
    snapshot:() => Object.fromEntries(values),
  };
}

function fixture(origin='https://store.example',options={}) {
  const handlers = new Map(), viewportHandlers = new Map(), messages = [], frames = [], restoredScroll = [], clearedTimers = [];
  const viewport = {width:options.width || 1280,height:options.height || 900,offsetTop:0,offsetLeft:0,addEventListener:(type,fn) => viewportHandlers.set(type,fn),removeEventListener:type => viewportHandlers.delete(type)};
  const window = {scrollX:options.scrollX || 0,scrollY:options.scrollY || 0,visualViewport:viewport,scrollTo:(x,y) => {restoredScroll.push([x,y]);window.scrollX=x;window.scrollY=y;},addEventListener:(type, fn) => handlers.set(type,fn),removeEventListener:(type) => handlers.delete(type)};
  const document = {title:'فروشگاه',referrer:'',documentElement:{style:style()},createElement:() => ({style:{},contentWindow:{postMessage:(data,targetOrigin) => messages.push({data,targetOrigin})},remove(){this.isConnected=false;}}),body:{style:style(),appendChild(frame){frame.isConnected=true;frames.push(frame);}}};
  const context = {window,document,location:{origin,href:origin+'/account',pathname:options.pathname || '/account'},innerWidth:viewport.width,innerHeight:viewport.height,URL,setInterval:() => 1,clearInterval:id => clearedTimers.push(id),CustomEvent:class{}};
  vm.runInNewContext(fs.readFileSync(path.join(__dirname,'../assets/gapchi.js'),'utf8'),context);
  const notify = data => handlers.get('message')({origin:new URL(frames.at(-1).src).origin,source:frames.at(-1).contentWindow,data:{source:'saadat-widget',...data}});
  return {window,document,handlers,viewportHandlers,viewport,context,messages,frames,restoredScroll,clearedTimers,notify};
}

test('Gapchi embed uses its channel route and sends identity only to the trusted frame',async () => {
  const f=fixture(), identity={external_id:'signed-user',phone:'+989121234567',timestamp:123,signature:'signed'};
  let calls=0;
  f.window.StoreGapchi.mount({modules:{support:true},gapchiUrl:'https://chat.example/widget.js',gapchiChannel:'my-store'},{user:{id:'user'}},async route => {calls++;assert.equal(route,'/api/support/identity');return identity;});
  const frame=f.frames[0], url=new URL(frame.src), message=f.handlers.get('message');
  assert.equal(url.pathname,'/widget/my-store');
  assert.equal(url.searchParams.get('parent_origin'),'https://store.example');
  assert.equal(url.searchParams.has('identity'),false);
  assert.equal(frame.src.includes(identity.phone),false);
  message({origin:'https://evil.example',source:frame.contentWindow,data:{source:'saadat-widget',type:'ready'}});
  message({origin:'https://chat.example',source:{},data:{source:'saadat-widget',type:'ready'}});
  await Promise.resolve();assert.equal(calls,0);
  message({origin:'https://chat.example',source:frame.contentWindow,data:{source:'saadat-widget',type:'ready'}});
  await Promise.resolve();await Promise.resolve();
  assert.equal(calls,1);
  const identified=f.messages.find(m=>m.data.type==='identify');
  assert.equal(identified.targetOrigin,'https://chat.example');
  assert.equal(identified.data.identity,identity);
  message({origin:'https://chat.example',source:frame.contentWindow,data:{source:'saadat-widget',type:'ready'}});
  await Promise.resolve();assert.equal(calls,1,'ready after identify must not start an identification loop');
});

test('Disabled Gapchi does not mount or fetch personal identity',()=>{
  const f=fixture();
  f.window.StoreGapchi.mount({modules:{support:false},gapchiUrl:'https://chat.example',gapchiChannel:'store'},{user:{id:'user'}},()=>{throw new Error('unexpected identity request');});
  assert.equal(f.frames.length,0);
});

test('anonymous local stores can embed local HTTP Gapchi without identification',()=>{
  const f=fixture('http://shop.localhost');
  f.window.StoreGapchi.mount({modules:{support:true},gapchiUrl:'http://gapchi.localhost',gapchiChannel:'store'},{user:{}},()=>{throw new Error('guest identity fetched');});
  assert.equal(f.frames.length,1);
  f.handlers.get('message')({origin:'http://gapchi.localhost',source:f.frames[0].contentWindow,data:{source:'saadat-widget',type:'ready'}});
  assert.equal(f.messages.some(message=>message.data.type==='identify'),false);
  const publicStore=fixture('https://store.example');
  publicStore.window.StoreGapchi.mount({modules:{support:true},gapchiUrl:'http://gapchi.localhost',gapchiChannel:'store'},{user:{}},()=>{});
  assert.equal(publicStore.frames.length,0);
});

test('Gapchi placement respects native visibility and expanded dimensions',()=>{
  const f=fixture();
  f.window.StoreGapchi.mount({modules:{support:true},gapchiUrl:'https://chat.example',gapchiChannel:'store'},{user:{}},()=>{});
  const frame=f.frames[0],message=f.handlers.get('message');
  const notify=data=>message({origin:'https://chat.example',source:frame.contentWindow,data:{source:'saadat-widget',...data}});
  notify({type:'resize',open:true});assert.equal(frame.style.width,'400px');
  notify({type:'visibility',visible:false});assert.equal(frame.style.display,'none');
  notify({type:'visibility',visible:true});assert.equal(frame.style.display,'block');
});

test('mobile Gapchi fills the visual viewport through keyboard resize and restores the page after close',()=>{
  const f=fixture('http://iliywstore.localhost',{width:390,height:844,scrollX:7,scrollY:463,pathname:'/products'});
  const html=f.document.documentElement.style,body=f.document.body.style;
  html.setProperty('overflow','auto','important');body.setProperty('overflow','scroll','important');
  body.setProperty('position','relative');body.setProperty('left','3px');body.setProperty('width','92%');
  const initialHtml=html.snapshot(),initialBody=body.snapshot();
  f.window.StoreGapchi.mount({modules:{support:true},gapchiUrl:'http://gapchi.localhost',gapchiChannel:'store'},{user:{}},()=>{});
  const frame=f.frames[0];
  assert.equal(frame.style.bottom,'max(76px, env(safe-area-inset-bottom, 0px))');
  f.notify({type:'resize',open:true});
  assert.equal(frame.style.width,'390px');assert.equal(frame.style.height,'844px');
  assert.equal(frame.style.left,'0px');assert.equal(frame.style.top,'0px');
  assert.equal(frame.style.right,'auto');assert.equal(frame.style.bottom,'auto');
  assert.equal(f.messages.at(-1).data.fullscreen,true);
  assert.equal(body.getPropertyValue('position'),'fixed');assert.equal(body.getPropertyValue('top'),'-463px');
  assert.equal(html.getPropertyValue('overflow'),'hidden');
  body.setProperty('color','blue');
  Object.assign(f.viewport,{width:387,height:370,offsetLeft:3,offsetTop:54});
  f.viewportHandlers.get('resize')();
  assert.equal(frame.style.width,'387px');assert.equal(frame.style.height,'370px');
  assert.equal(frame.style.left,'3px');assert.equal(frame.style.top,'54px');
  f.window.GapchiChat.close();
  assert.equal(frame.style.height,'370px','close command keeps the full frame until the child finishes its animation');
  assert.equal(body.getPropertyValue('position'),'fixed');
  f.notify({type:'resize',open:false});
  assert.equal(frame.style.width,'76px');assert.equal(frame.style.height,'76px');
  assert.equal(f.messages.at(-1).data.fullscreen,false);
  assert.deepEqual(html.snapshot(),initialHtml);
  assert.deepEqual(body.snapshot(),{...initialBody,color:['blue','']});
  assert.deepEqual(f.restoredScroll,[[7,463]]);
});

test('mobile visibility, desktop resizing and SPA remount release and reacquire the scroll lock',()=>{
  const f=fixture('http://iliywstore.localhost',{width:430,height:932,scrollY:215});
  const config={modules:{support:true},gapchiUrl:'http://gapchi.localhost',gapchiChannel:'store'};
  f.window.StoreGapchi.mount(config,{user:{}},()=>{});
  f.notify({type:'resize',open:true});
  f.notify({type:'visibility',visible:false});
  assert.equal(f.frames[0].style.display,'none');assert.equal(f.document.body.style.getPropertyValue('position'),'');
  f.notify({type:'visibility',visible:true});
  assert.equal(f.frames[0].style.height,'932px');assert.equal(f.document.body.style.getPropertyValue('position'),'fixed');
  f.context.innerWidth=1200;f.context.innerHeight=900;Object.assign(f.viewport,{width:1200,height:900});
  f.handlers.get('resize')();
  assert.equal(f.frames[0].style.width,'400px');assert.equal(f.frames[0].style.height,'680px');
  assert.equal(f.document.body.style.getPropertyValue('position'),'');assert.equal(f.messages.at(-1).data.fullscreen,false);
  f.context.innerWidth=430;f.context.innerHeight=932;Object.assign(f.viewport,{width:430,height:932});
  f.handlers.get('resize')();assert.equal(f.document.body.style.getPropertyValue('position'),'fixed');
  const previousFrame=f.frames[0];
  f.window.StoreGapchi.mount(config,{user:{}},()=>{});
  assert.equal(previousFrame.isConnected,false);assert.equal(f.frames[1].style.width,'76px');
  assert.equal(f.document.body.style.getPropertyValue('position'),'');
  assert.deepEqual(f.restoredScroll,[[0,215],[0,215],[0,215]]);
  assert.equal(f.clearedTimers.length,1);
});

test('mobile disabled settings and page lifecycle cannot leave the page scroll locked',()=>{
  const f=fixture('http://iliywstore.localhost',{width:767,height:1024,scrollY:80,pathname:'/cart'});
  f.window.StoreGapchi.mount({modules:{support:true},gapchiUrl:'http://gapchi.localhost',gapchiChannel:'store'},{user:{}},()=>{});
  assert.equal(f.frames[0].style.bottom,'max(132px, env(safe-area-inset-bottom, 0px))');
  f.notify({type:'resize',open:true});
  f.handlers.get('pagehide')();assert.equal(f.document.body.style.getPropertyValue('position'),'');
  f.handlers.get('pageshow')();assert.equal(f.document.body.style.getPropertyValue('position'),'fixed');
  f.notify({type:'settings',show_mobile:false});
  assert.equal(f.frames[0].hidden,true);assert.equal(f.document.body.style.getPropertyValue('position'),'');
  f.notify({type:'settings',show_mobile:true});assert.equal(f.frames[0].style.width,'767px');
  f.window.StoreGapchi.mount({modules:{support:false}}, {},()=>{});
  assert.equal(f.frames[0].isConnected,false);assert.equal(f.document.body.style.getPropertyValue('position'),'');
  assert.equal(f.handlers.has('resize'),false);assert.equal(f.handlers.has('message'),false);
  assert.equal(f.viewportHandlers.size,0);assert.equal(f.window.GapchiChat,undefined);
});
