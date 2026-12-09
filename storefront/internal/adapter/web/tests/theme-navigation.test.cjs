const test=require('node:test'),assert=require('node:assert/strict'),fs=require('node:fs'),vm=require('node:vm'),path=require('node:path');
let JSDOM;try{({JSDOM}=require('jsdom'));}catch{({JSDOM}=require(path.resolve(__dirname,'../../../../../manager/web/node_modules/jsdom')));}
const source=fs.readFileSync(path.join(__dirname,'../assets/storefront.js'),'utf8');
const fn=source.slice(source.indexOf('function bottomNav()'),source.indexOf('\nlet suggestTimer'));
for(const [route,expected] of [['/','/'],['/shop','/categories'],['/search','/categories'],['/categories','/categories'],['/collections/sale','/categories'],['/order','/order'],['/checkout','/order'],['/account','/account'],['/account/profile','/account'],['/login','/account']]){
 test('mobile navigation identifies the current destination for '+route,()=>{
  const dom=new JSDOM('<html><body></body></html>');
  vm.runInNewContext(fn+';bottomNav()',{path:route,document:dom.window.document,window:dom.window,jemehTemplate:()=>false,ulduzTemplate:()=>false,hamidTemplate:()=>false,icon:()=>'<svg></svg>'});
  const active=dom.window.document.querySelectorAll('.bottom-nav a[aria-current=page]');
  assert.equal(active.length,1);assert.equal(active[0].getAttribute('href'),expected);assert.ok(active[0].classList.contains('active'));dom.window.close();
 });
}

const sessionFunctions=source.slice(source.indexOf('async function refreshWishlist()'),source.indexOf('async function renderCurrentRoute'));
test('signing in loads saved wishes and merges only guest selections before rendering the account',async()=>{
 const state={session:{user:{}},settings:{modules:{wishlist:true}},wishlist:['stale-other-account']},writes=[];
 const context={state,read:()=>['guest','invalid'],save:(key,value)=>writes.push([key,value]),resolveProducts:async()=>[{id:'guest'}],toast:message=>assert.fail(message),fetch:async()=>({ok:true,json:async()=>({user:{id:'customer'}})}),api:async(url,body)=>body?(assert.deepEqual(Array.from(body.productIds),['remote','guest']),Array.from(body.productIds)):['remote']};
 vm.runInNewContext(sessionFunctions,context);await context.refreshSession();
 assert.deepEqual(Array.from(state.wishlist),['remote','guest']);assert.equal(writes.length,1);assert.deepEqual(Array.from(writes[0][1]),[]);
});
test('signing out clears the previous account wishes from the rendered client state',async()=>{
 const state={session:{user:{id:'customer'}},settings:{modules:{wishlist:true}},wishlist:['private-selection']};
 const context={state,read:()=>[],fetch:async()=>({ok:true,json:async()=>({user:{}})}),api:async()=>assert.fail('signed out customers must not fetch private wishes')};
 vm.runInNewContext(sessionFunctions,context);await context.refreshSession();assert.equal(state.wishlist.length,0);
});
test('toggling a repeated product keeps every visible heart state in sync',()=>{
 const dom=new JSDOM('<div class="product-rail"><button data-wish="p1"></button></div><button data-wish="p1"></button>'),state={wishlist:[]};
 const context={state,window:dom.window,document:dom.window.document,performance:dom.window.performance,$$:selector=>[...dom.window.document.querySelectorAll(selector)],toast:()=>{},toggleWishlist:id=>(state.wishlist=[id],true)};
 const binding=source.slice(source.indexOf('const railDragRoots='),source.indexOf('function breadcrumb('));vm.runInNewContext(binding+';bindCards()',context);
 assert.ok(dom.window.document.querySelector('.product-rail').classList.contains('drag-scroll-ready'));
 const buttons=[...dom.window.document.querySelectorAll('button')];assert.ok(buttons.every(b=>b.getAttribute('aria-pressed')==='false'));buttons[0].click();assert.ok(buttons.every(b=>b.getAttribute('aria-pressed')==='true'&&b.classList.contains('saved')));dom.window.close();
});
