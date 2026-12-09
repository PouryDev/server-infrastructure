const test=require('node:test'),assert=require('node:assert/strict'),fs=require('node:fs'),path=require('node:path');
let JSDOM;try{({JSDOM}=require('jsdom'));}catch{try{({JSDOM}=require(path.resolve(__dirname,'../../../../../manager/web/node_modules/jsdom')));}catch{}}
const source=fs.readFileSync(path.join(__dirname,'../assets/storefront.js'),'utf8');
const railSource=source.slice(source.indexOf('const railDragRoots='),source.indexOf('\nfunction bindCards()'));
const domTest=(name,fn)=>test(name,{skip:!JSDOM&&'jsdom required'},fn);
function fixture(t,{rtl=true,overflow=true}={}){
 const dom=new JSDOM('<!doctype html><html dir="'+(rtl?'rtl':'ltr')+'"><body><div class="product-rail"><article><a href="#product"><picture><img src="/one.jpg"></picture></a><button data-wish="one">پسندیدن</button></article></div><div id="outside"></div></body></html>',{url:'http://test.localhost/',runScripts:'outside-only',pretendToBeVisual:true});
 t.after(()=>dom.window.close());const w=dom.window,d=w.document,rail=d.querySelector('.product-rail'),picture=rail.querySelector('picture');let scroll=0,captured=false;
 Object.defineProperties(rail,{clientWidth:{value:300},scrollWidth:{value:overflow?1000:300},scrollLeft:{get:()=>scroll,set:value=>{scroll=rtl?Math.max(-700,Math.min(0,value)):Math.max(0,Math.min(700,value));}}});
 rail.setPointerCapture=()=>{captured=true;};rail.hasPointerCapture=()=>captured;rail.releasePointerCapture=()=>{captured=false;const event=new w.Event('lostpointercapture',{bubbles:true});Object.defineProperty(event,'pointerId',{value:7});rail.dispatchEvent(event);};
 w.eval(`const $$=(s,r=document)=>[...r.querySelectorAll(s)];${railSource};window.mount=bindHorizontalRails;window.cleanup=()=>railDragCleanup();`);w.mount();
 const pointer=(type,x,y=100,{target=picture,kind='mouse'}={})=>{const event=new w.MouseEvent(type,{bubbles:true,cancelable:true,clientX:x,clientY:y,button:0});Object.defineProperties(event,{pointerId:{value:7},pointerType:{value:kind},isPrimary:{value:true}});target.dispatchEvent(event);return event;};
 const touch=(type,x,y=100,{target=picture,additional=[]}={})=>{const item={identifier:3,clientX:x,clientY:y},event=new w.TouchEvent(type,{bubbles:true,cancelable:true,touches:type==='touchend'||type==='touchcancel'?[]:[item,...additional],changedTouches:[item]});target.dispatchEvent(event);return event;};
 const click=()=>rail.querySelector('a').dispatchEvent(new w.MouseEvent('click',{bubbles:true,cancelable:true}));
 return {w,d,rail,picture,pointer,touch,click,captured:()=>captured};
}
domTest('product rails drag in RTL from linked images and finish outside the rail',t=>{
 const {w,d,rail,pointer,captured,click}=fixture(t);assert.equal(rail.classList.contains('drag-scroll-ready'),true);
 pointer('pointerdown',100);const move=pointer('pointermove',240);assert.equal(move.defaultPrevented,true);assert.equal(rail.scrollLeft,-140);assert.equal(captured(),true);assert.equal(rail.classList.contains('is-rail-dragging'),true);
 pointer('pointerup',240,100,{target:d.querySelector('#outside')});assert.equal(captured(),false);assert.equal(rail.classList.contains('is-rail-dragging'),false);assert.equal(click(),false);
 pointer('pointerdown',120);pointer('pointerup',120);assert.equal(click(),true,'a fresh tap immediately after dragging still opens the product');
 const nativeDrag=new w.Event('dragstart',{bubbles:true,cancelable:true});rail.querySelector('img').dispatchEvent(nativeDrag);assert.equal(nativeDrag.defaultPrevented,true);
});
domTest('LTR rails follow the finger in either direction and keep browser scroll bounds',t=>{
 const {rail,pointer}=fixture(t,{rtl:false});pointer('pointerdown',250);pointer('pointermove',100);pointer('pointerup',100);assert.equal(rail.scrollLeft,150);
 pointer('pointerdown',100);pointer('pointermove',300);pointer('pointerup',300);assert.equal(rail.scrollLeft,0);
});
domTest('actual TouchEvents scroll rails even if native pointer events are canceled',t=>{
 const {rail,pointer,touch,click}=fixture(t);pointer('pointerdown',100,100,{kind:'touch'});touch('touchstart',100);pointer('pointercancel',100,100,{kind:'touch'});
 const move=touch('touchmove',260);assert.equal(move.defaultPrevented,true);assert.equal(rail.scrollLeft,-160);touch('touchend',260);pointer('pointerup',260,100,{kind:'touch'});assert.equal(click(),false);assert.equal(rail.scrollLeft,-160);
 touch('touchstart',260);touch('touchmove',180);touch('touchend',180);assert.equal(rail.scrollLeft,-80);
});
domTest('pointer-only touch devices retain swipe support',t=>{
 const {rail,pointer}=fixture(t);pointer('pointerdown',100,100,{kind:'touch'});pointer('pointermove',220,100,{kind:'touch'});pointer('pointerup',220,100,{kind:'touch'});assert.equal(rail.scrollLeft,-120);
});
domTest('vertical gestures and pinch zoom preserve scrolling while wish taps remain usable',t=>{
 const {rail,pointer,touch}=fixture(t);touch('touchstart',100);const vertical=touch('touchmove',104,200);assert.equal(vertical.defaultPrevented,false);touch('touchend',104,200);assert.equal(rail.scrollLeft,0);
 touch('touchstart',100);touch('touchmove',140);const before=rail.scrollLeft;const pinch=touch('touchstart',140,100,{additional:[{identifier:4,clientX:240,clientY:100}]});assert.equal(pinch.defaultPrevented,false);assert.equal(rail.classList.contains('is-rail-dragging'),false);touch('touchmove',200);assert.equal(rail.scrollLeft,before);
 const wish=rail.querySelector('[data-wish]');let wished=0;wish.addEventListener('click',()=>wished++);
 pointer('pointerdown',100,100,{target:wish});pointer('pointerup',100,100,{target:wish});wish.dispatchEvent(new rail.ownerDocument.defaultView.MouseEvent('click',{bubbles:true,cancelable:true}));assert.equal(wished,1);assert.equal(rail.scrollLeft,before);
 pointer('pointerdown',100,100,{target:wish});pointer('pointermove',200,100,{target:wish});pointer('pointerup',200,100,{target:wish});wish.dispatchEvent(new rail.ownerDocument.defaultView.MouseEvent('click',{bubbles:true,cancelable:true}));assert.equal(wished,1,'dragging from the wish button cannot accidentally toggle it');assert.equal(rail.scrollLeft,before-100);
});
domTest('mounting is idempotent and route cleanup cancels active document listeners',t=>{
 const {w,rail,touch,pointer}=fixture(t);w.mount();w.mount();touch('touchstart',100);touch('touchmove',180);assert.equal(rail.scrollLeft,-80);w.cleanup();assert.equal(rail.classList.contains('is-rail-dragging'),false);touch('touchmove',240);touch('touchend',240);assert.equal(rail.scrollLeft,-80);
 pointer('pointerdown',100);pointer('pointermove',200);w.dispatchEvent(new w.Event('blur'));assert.equal(rail.classList.contains('is-rail-dragging'),false);
});
domTest('non-overflowing rows leave normal touch scrolling untouched',t=>{
 const {rail,touch}=fixture(t,{overflow:false});touch('touchstart',100);const move=touch('touchmove',240);touch('touchend',240);assert.equal(move.defaultPrevented,false);assert.equal(rail.scrollLeft,0);
});
