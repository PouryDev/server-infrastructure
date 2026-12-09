const test=require('node:test');
const assert=require('node:assert/strict');
const fs=require('node:fs');
const path=require('node:path');
let JSDOM;
try{({JSDOM}=require('jsdom'));}catch{try{({JSDOM}=require(path.resolve(__dirname,'../../../../../manager/web/node_modules/jsdom')));}catch{}}
const css=fs.readFileSync(path.join(__dirname,'../assets/storefront-ux.css'),'utf8');

test('dragging a rail suspends snap and text selection, then restores ordinary scrolling', {skip:!JSDOM&&'jsdom required'}, t=>{
  const dom=new JSDOM('<!doctype html><style>.product-rail{scroll-snap-type:x mandatory;scroll-behavior:smooth}a{cursor:pointer}'+css+'</style><div class="product-rail drag-scroll-ready"><a href="/product"><img alt="محصول"></a></div>');
  t.after(()=>dom.window.close());
  const w=dom.window,rail=w.document.querySelector('.product-rail'),link=rail.querySelector('a');
  assert.equal(w.getComputedStyle(rail).scrollSnapType,'x mandatory');
  assert.equal(w.getComputedStyle(link).cursor,'pointer');
  rail.classList.add('is-rail-dragging');
  assert.equal(w.getComputedStyle(rail).scrollSnapType,'none');
  assert.equal(w.getComputedStyle(rail).scrollBehavior,'auto');
  assert.equal(w.getComputedStyle(link).userSelect,'none');
  assert.equal(w.getComputedStyle(link).cursor,'grabbing');
  rail.classList.remove('is-rail-dragging');
  assert.equal(w.getComputedStyle(rail).scrollSnapType,'x mandatory');
  assert.equal(w.getComputedStyle(rail).scrollBehavior,'smooth');
  assert.equal(w.getComputedStyle(link).cursor,'pointer');
});

test('only enhanced rails reserve horizontal finger gestures, including nested image and link hit targets', {skip:!JSDOM&&'jsdom required'}, t=>{
  const dom=new JSDOM('<!doctype html><style>'+css+'</style><div class="product-rail drag-scroll-ready"><article><a><picture><img></picture></a></article></div><div class="product-rail" id="native"><a><img></a></div>');
  t.after(()=>dom.window.close());
  const d=dom.window.document;
  // jsdom exposes touch-action through the CSSOM rather than computed styles.
  const touchAction=element=>[...d.styleSheets[0].cssRules].filter(rule=>rule.selectorText&&element.matches(rule.selectorText)&&rule.style.getPropertyValue('touch-action')).at(-1)?.style.getPropertyValue('touch-action');
  for(const node of d.querySelectorAll('.drag-scroll-ready,.drag-scroll-ready *')){
    assert.equal(touchAction(node),'pan-y pinch-zoom',node.tagName);
  }
  for(const node of d.querySelectorAll('#native,#native *'))assert.equal(touchAction(node),undefined);
});

test('product gallery hit surfaces retain vertical scrolling and pinch zoom', {skip:!JSDOM&&'jsdom required'}, t=>{
  const galleryCSS=fs.readFileSync(path.join(__dirname,'../assets/catalog-ux.css'),'utf8');
  const dom=new JSDOM('<!doctype html><style>'+galleryCSS+'</style><div class="gallery-main"><div class="product-gallery-track"><img alt="محصول"></div></div>');
  t.after(()=>dom.window.close());
  const d=dom.window.document;
  for(const node of d.querySelectorAll('.gallery-main,.product-gallery-track')){
    const rule=[...d.styleSheets[0].cssRules].find(rule=>rule.selectorText&&node.matches(rule.selectorText)&&rule.style.getPropertyValue('touch-action'));
    assert.equal(rule?.style.getPropertyValue('touch-action'),'pan-y pinch-zoom',node.className);
  }
});
