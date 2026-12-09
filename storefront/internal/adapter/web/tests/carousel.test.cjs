const test = require('node:test');
const assert = require('node:assert/strict');
const fs = require('node:fs');
const path = require('node:path');
let JSDOM;
try { ({JSDOM} = require('jsdom')); }
catch (_) { try { ({JSDOM} = require(path.resolve(__dirname, '../../../../../manager/web/node_modules/jsdom'))); } catch (_) {} }
const source=fs.readFileSync(path.join(__dirname,'../assets/storefront.js'),'utf8');
const css=fs.readFileSync(path.join(__dirname,'../assets/storefront.css'),'utf8');
const heroSource=source.slice(source.indexOf('function heroMarkup('),source.indexOf('\nfunction countdowns()'));
const domTest=(name,fn)=>test(name,{skip:!JSDOM&&'jsdom is required for DOM interaction tests'},fn);
function fixture(t,{reduced=false,count=3}={}){
  const dom=new JSDOM('<!doctype html><html lang="fa" dir="rtl"><head><style>'+css+'</style></head><body><main id="app"></main><button id="outside">بیرون</button></body></html>',{url:'http://shoptest.localhost/',runScripts:'outside-only',pretendToBeVisual:true});
  t.after(()=>dom.window.close());const w=dom.window,intervals=new Map(),timers=new Map();let id=0,clock=1000;
  w.setInterval=fn=>{const key=++id;intervals.set(key,fn);return key;};w.clearInterval=key=>intervals.delete(key);
  w.setTimeout=fn=>{const key=++id;timers.set(key,fn);return key;};w.clearTimeout=key=>timers.delete(key);
  w.performance.now=()=>clock;
  Object.defineProperty(w.document,'hidden',{value:false,writable:true,configurable:true});
  const motion=new w.EventTarget();motion.matches=reduced;w.matchMedia=()=>motion;
  w.eval(`var heroTimer;const $=(s,r=document)=>r.querySelector(s),$$=(s,r=document)=>[...r.querySelectorAll(s)];const esc=v=>String(v??'').replace(/[&<>"']/g,c=>({'&':'&amp;','<':'&lt;','>':'&gt;','"':'&quot;',"'":'&#39;'}[c]));const image=esc,num=v=>new Intl.NumberFormat('fa-IR').format(v),icon=()=>'<svg class="icon" viewBox="0 0 24 24"><path d="m15 5-7 7 7 7"/></svg>';const state={settings:{name:'فروشگاه نمونه',banners:Array.from({length:${count}},(_,i)=>({active:true,image:'/assets/desktop-'+i+'.jpg',mobileImage:'/assets/mobile-'+i+'.jpg',href:'/campaign/'+i,alt:'پیشنهاد '+i}))},products:[]};function promoSlides(){return state.settings.banners;} ${heroSource}\nwindow.carousel={mount(){document.getElementById('app').innerHTML=heroMarkup();hero();},destroy(){heroCleanup();}};`);
  w.carousel.mount();const root=w.document.querySelector('[data-carousel]'),stage=root?.querySelector('.hero-stage');
  if(stage)stage.getBoundingClientRect=()=>({width:600,height:300,left:0,right:600,top:0,bottom:300});
  const active=()=>Number(root.querySelector('.hero-slide.is-current').dataset.heroSlide);
  const click=el=>el.dispatchEvent(new w.MouseEvent('click',{bubbles:true,cancelable:true}));
  let captureOwner=null;
  const captureLost=owner=>{const e=new w.MouseEvent('lostpointercapture',{bubbles:true});Object.defineProperty(e,'pointerId',{value:7});owner.dispatchEvent(e);};
  if(stage){
    stage.setPointerCapture=()=>{const previous=captureOwner;captureOwner=stage;if(previous&&previous!==stage)captureLost(previous);};
    stage.hasPointerCapture=()=>captureOwner===stage;
    stage.releasePointerCapture=()=>{if(captureOwner===stage){captureOwner=null;captureLost(stage);}};
  }
  const pointer=(type,x,y=100,extra={})=>{const target=extra.target||stage;const e=new w.MouseEvent(type,{bubbles:true,cancelable:true,clientX:x,clientY:y,button:0});Object.defineProperties(e,{pointerId:{value:7},pointerType:{value:extra.pointerType||'touch'},isPrimary:{value:true}});if(type==='pointerdown'&&e.pointerType==='touch')captureOwner=target;target.dispatchEvent(e);return e;};
  const touch=(type,x,y=100,extra={})=>{const item={identifier:3,clientX:x,clientY:y},touches=type==='touchend'||type==='touchcancel'?[]:[item,...(extra.additional||[])],event=new w.TouchEvent(type,{bubbles:true,cancelable:true,touches,changedTouches:[item]});(extra.target||stage).dispatchEvent(event);return event;};
  const finish=()=>{const e=new w.Event('transitionend',{bubbles:true});Object.defineProperty(e,'propertyName',{value:'transform'});stage.querySelector('.is-current').dispatchEvent(e);};
  return {w,root,stage,active,click,pointer,touch,finish,intervals,timers,motion,tick(ms){clock+=ms;}};
}

domTest('hero uses separate responsive slides with only the current campaign reachable by keyboard',t=>{
  const {root}=fixture(t);assert.equal(root.querySelectorAll('.hero-slide').length,3);
  assert.equal(root.querySelectorAll('.hero-slide:not([inert])').length,1);
  assert.equal(root.querySelector('#hero-link').getAttribute('href'),'/campaign/0');
  assert.equal(root.querySelector('#hero-mobile').getAttribute('srcset'),'/assets/mobile-0.jpg');
  assert.equal(root.querySelector('[data-slide="0"]').getAttribute('aria-current'),'true');
  assert.equal(root.getAttribute('aria-roledescription'),'اسلایدر');
});

domTest('arrows reveal the incoming slide from their own side and animate the outgoing slide oppositely',t=>{
  const {w,root,active,click,finish}=fixture(t);const next=root.querySelector('.hero-next'),prev=root.querySelector('.hero-prev');
  assert.equal(w.getComputedStyle(next).right,'12px');assert.equal(w.getComputedStyle(prev).left,'12px');
  assert.equal(w.getComputedStyle(next.querySelector('svg')).transform,'rotate(180deg)');
  click(next);assert.equal(active(),1);assert.equal(root.classList.contains('is-animating'),true);
  assert.equal(root.querySelector('[data-hero-slide="0"]').style.transform,'translate3d(-600px,0,0)');
  assert.equal(root.querySelector('[data-hero-slide="1"]').style.transform,'translate3d(0px,0,0)');
  assert.equal(root.querySelectorAll('.is-visible').length,2);finish();assert.equal(root.querySelectorAll('.is-visible').length,1);
  click(prev);assert.equal(active(),0);assert.equal(root.querySelector('[data-hero-slide="1"]').style.transform,'translate3d(600px,0,0)');finish();
});

domTest('mobile drag follows the finger and RTL swipes advance in either direction including wrap',t=>{
  const {root,active,pointer,finish,tick}=fixture(t);
  pointer('pointerdown',100);tick(500);const move=pointer('pointermove',250);
  assert.equal(move.defaultPrevented,true);assert.equal(root.classList.contains('is-dragging'),true);
  assert.equal(root.querySelector('.is-current').style.transform,'translate3d(150px,0,0)');
  pointer('pointerup',250);assert.equal(active(),2);finish();
  pointer('pointerdown',250);tick(500);pointer('pointermove',100);pointer('pointerup',100);assert.equal(active(),0);finish();
  pointer('pointerdown',250);tick(500);pointer('pointermove',100);pointer('pointerup',100);assert.equal(active(),1);finish();
});

domTest('short slow drags snap back and canceled drags never navigate campaigns',t=>{
  const {root,active,pointer,finish,tick}=fixture(t);
  pointer('pointerdown',100);tick(1000);pointer('pointermove',125);pointer('pointerup',125);assert.equal(active(),0);assert.equal(root.classList.contains('is-animating'),true);finish();
  pointer('pointerdown',100);pointer('pointermove',280);pointer('pointercancel',280);assert.equal(active(),0);finish();
});

domTest('vertical mobile gestures retain page scrolling and do not turn into horizontal swipes',t=>{
  const {root,active,pointer,click}=fixture(t);
  pointer('pointerdown',100,100);const move=pointer('pointermove',110,180);assert.equal(move.defaultPrevented,false);
  pointer('pointerup',110,180);assert.equal(active(),0);assert.equal(root.classList.contains('is-dragging'),false);
  root.querySelector('#hero-link').addEventListener('click',event=>event.preventDefault());
  let reached=false;root.addEventListener('click',()=>reached=true);click(root.querySelector('#hero-link'));assert.equal(reached,true);
});

domTest('horizontal drag suppresses the accidental campaign click, ordinary later clicks still work',t=>{
  const {root,pointer,click,finish,tick}=fixture(t);
  pointer('pointerdown',100);pointer('pointermove',260);pointer('pointerup',260);finish();
  let reached=0;root.addEventListener('click',()=>reached++);const link=root.querySelector('#hero-link');link.addEventListener('click',e=>e.preventDefault());
  assert.equal(click(link),false);assert.equal(reached,0);tick(600);click(link);assert.equal(reached,1);
});

domTest('keyboard and dot navigation update the link, responsive image and announced current slide',t=>{
  const {w,root,active,click,finish}=fixture(t);
  click(root.querySelector('[data-slide="2"]'));assert.equal(active(),2);finish();
  assert.equal(root.querySelector('#hero-image').getAttribute('src'),'/assets/desktop-2.jpg');
  assert.equal(root.querySelector('#hero-mobile').getAttribute('srcset'),'/assets/mobile-2.jpg');
  assert.equal(root.querySelector('#hero-link').getAttribute('href'),'/campaign/2');
  assert.match(root.querySelector('.hero-announcement').textContent,/۳.*۳/);
  root.querySelector('#hero-link').dispatchEvent(new w.KeyboardEvent('keydown',{key:'ArrowRight',bubbles:true,cancelable:true}));assert.equal(active(),0);finish();
  root.querySelector('#hero-link').dispatchEvent(new w.KeyboardEvent('keydown',{key:'End',bubbles:true,cancelable:true}));assert.equal(active(),2);finish();
});

domTest('autoplay pauses for interaction and page visibility without a play/pause control',async t=>{
  const {w,root,active,click,finish,intervals}=fixture(t);assert.equal(intervals.size,1);
  [...intervals.values()][0]();assert.equal(active(),1);assert.equal(root.querySelector('.hero-announcement').textContent,'');finish();
  root.dispatchEvent(new w.MouseEvent('mouseenter'));assert.equal(intervals.size,0);root.dispatchEvent(new w.MouseEvent('mouseleave'));assert.equal(intervals.size,1);
  root.querySelector('#hero-link').focus();assert.equal(intervals.size,0);w.document.getElementById('outside').focus();await Promise.resolve();assert.equal(intervals.size,1);
  w.document.hidden=true;w.document.dispatchEvent(new w.Event('visibilitychange'));assert.equal(intervals.size,0);w.document.hidden=false;w.document.dispatchEvent(new w.Event('visibilitychange'));assert.equal(intervals.size,1);
  assert.equal(root.querySelector('.hero-pause'),null);
  w.carousel.destroy();assert.equal(intervals.size,0);
});

domTest('reduced motion disables automatic playback and moves immediately without animation',t=>{
  const {w,root,active,click,intervals,motion}=fixture(t,{reduced:true});assert.equal(intervals.size,0);assert.equal(root.querySelector('.hero-pause'),null);
  click(root.querySelector('.hero-next'));assert.equal(active(),1);assert.equal(root.classList.contains('is-animating'),false);assert.equal(root.querySelectorAll('.is-visible').length,1);
  motion.matches=false;motion.dispatchEvent(new w.Event('change'));assert.equal(intervals.size,1);
});

domTest('single campaign is a usable image link with no misleading navigation controls',t=>{
  const {root,intervals}=fixture(t,{count:1});assert.equal(root.querySelectorAll('.hero-slide').length,1);assert.equal(root.querySelector('.hero-next'),null);assert.equal(root.querySelector('.hero-pause'),null);assert.equal(intervals.size,0);
});


domTest('mobile browser height changes do not cancel an in-progress horizontal gesture',t=>{
 const {w,stage,root,active,pointer,tick,finish}=fixture(t);
 w.dispatchEvent(new w.Event('resize')); // Establish measured layout after the test stage is installed.
 pointer('pointerdown',200);tick(200);pointer('pointermove',120);
 w.innerHeight=700;w.dispatchEvent(new w.Event('resize'));
 assert.equal(root.classList.contains('is-dragging'),true);assert.equal(root.querySelector('.is-current').style.transform,'translate3d(-80px,0,0)');
 pointer('pointerup',120);assert.equal(active(),1);finish();
});

domTest('a short quick flick advances smoothly while a deliberate short drag snaps back',t=>{
 const {active,pointer,tick,finish,root}=fixture(t);
 pointer('pointerdown',200);tick(25);pointer('pointermove',170);pointer('pointerup',170);assert.equal(active(),1);assert.equal(root.classList.contains('is-animating'),true);finish();
 pointer('pointerdown',200);tick(1000);pointer('pointermove',175);tick(300);pointer('pointerup',175);assert.equal(active(),1);assert.equal(root.classList.contains('is-animating'),true);finish();
});


domTest('touches on the picture transfer capture to the stage and child capture loss cannot cancel a swipe',t=>{
  const {w,root,stage,pointer,active,finish}=fixture(t),picture=root.querySelector('#hero-link picture');
  pointer('pointerdown',250,100,{target:picture});
  assert.equal(stage.hasPointerCapture(7),false,'an ordinary tap keeps its original link target');
  pointer('pointermove',180);assert.equal(stage.hasPointerCapture(7),true,'horizontal dragging captures the stage');
  // Mobile capture handoff events bubble from the original hit target.
  const lost=new w.MouseEvent('lostpointercapture',{bubbles:true});Object.defineProperty(lost,'pointerId',{value:7});picture.dispatchEvent(lost);
  pointer('pointermove',100);pointer('pointerup',100);assert.equal(active(),1);assert.equal(stage.hasPointerCapture(7),false);finish();
  pointer('pointerdown',100,100,{target:root.querySelector('#hero-link picture')});pointer('pointermove',250);pointer('pointerup',250);assert.equal(active(),0);finish();
});

domTest('losing stage capture cancels a drag, and vertical gestures release capture for page scrolling',t=>{
  const {root,stage,pointer,active,finish}=fixture(t);
  pointer('pointerdown',200,100,{target:root.querySelector('#hero-link picture')});pointer('pointermove',100);
  stage.releasePointerCapture(7);assert.equal(active(),0);assert.equal(root.classList.contains('is-dragging'),false);finish();
  pointer('pointerdown',200,100,{target:root.querySelector('#hero-link picture')});const move=pointer('pointermove',210,200);
  assert.equal(move.defaultPrevented,false);assert.equal(stage.hasPointerCapture(7),false);assert.equal(active(),0);
});

domTest('unmounting during a touch releases capture and timers',t=>{
  const {w,root,stage,pointer,intervals,timers}=fixture(t);
  pointer('pointerdown',200,100,{target:root.querySelector('#hero-link picture')});pointer('pointermove',100);
  w.carousel.destroy();assert.equal(stage.hasPointerCapture(7),false);assert.equal(intervals.size,0);assert.equal(timers.size,0);
});

test('the actual banner hit surface reserves horizontal gestures for the carousel',()=>{
  assert.match(css,/\.hero-slider\[data-carousel\] \.hero-stage[^}]*touch-action:pan-y/);
  assert.match(css,/\.hero-slider\[data-carousel\] \.hero-slide[^}]*touch-action:pan-y/);
  assert.match(heroSource,/data-hero-slide="\$\{i\}" draggable="false"/);
});

domTest('native touch events swipe the banner when pointer events are absent',t=>{
 const {root,stage,touch,active,finish}=fixture(t),picture=root.querySelector('#hero-link picture');
 touch('touchstart',250,100,{target:picture});const move=touch('touchmove',120,101,{target:picture});assert.equal(move.defaultPrevented,true);assert.match(root.querySelector('.is-current').style.transform,/-130px/);
 touch('touchend',120,101,{target:picture});assert.equal(active(),1);finish();
 touch('touchstart',100);touch('touchmove',240);touch('touchend',240);assert.equal(active(),0);finish();assert.equal(stage.hasPointerCapture(7),false);
});

domTest('a touch sequence survives native pointer cancellation without committing twice',t=>{
 const {root,pointer,touch,active,finish,click,tick}=fixture(t),picture=root.querySelector('#hero-link picture');
 pointer('pointerdown',250,100,{target:picture});touch('touchstart',250,100,{target:picture});
 pointer('pointermove',190);touch('touchmove',120,100,{target:picture});pointer('pointercancel',120);touch('touchend',120,100,{target:picture});pointer('pointerup',120);
 assert.equal(active(),1);assert.equal(click(root.querySelector('#hero-link')),false,'the compatibility click after dragging is suppressed');finish();
 tick(100);touch('touchstart',100);touch('touchend',100);assert.equal(click(root.querySelector('#hero-link')),true,'a fresh intentional tap is immediately available');
});

domTest('vertical touch and multi-touch preserve page scrolling and pinch zoom',t=>{
 const {touch,active,root}=fixture(t);
 touch('touchstart',100);const vertical=touch('touchmove',104,200);assert.equal(vertical.defaultPrevented,false);touch('touchend',104,200);assert.equal(active(),0);
 touch('touchstart',100);touch('touchmove',140);const pinch=touch('touchstart',140,100,{additional:[{identifier:4,clientX:240,clientY:100}]});assert.equal(pinch.defaultPrevented,false);touch('touchend',140);assert.equal(active(),0);assert.equal(root.classList.contains('is-dragging'),false);
});
