const test=require('node:test');
const assert=require('node:assert/strict');
const fs=require('node:fs');
const path=require('node:path');
let JSDOM;
try{({JSDOM}=require('jsdom'));}catch(_){try{({JSDOM}=require(path.resolve(__dirname,'../../../../../manager/web/node_modules/jsdom')));}catch(_){}}
const domTest=(name,fn)=>test(name,{skip:!JSDOM&&'jsdom required'},fn);
const asset=name=>fs.readFileSync(path.join(__dirname,'../assets',name),'utf8');
const json=(body,status=200)=>({ok:status>=200&&status<300,status,json:async()=>body});
async function until(predicate){for(let i=0;i<100;i++){if(predicate())return;await new Promise(resolve=>setTimeout(resolve,10));}assert.ok(predicate(),'expected checkout state');}
function page(t,{failed=false,stock=2}={}){
 const dom=new JSDOM('<!doctype html><html lang="fa" dir="rtl"><body><header id="site-header"></header><main id="app"></main><footer id="site-footer"></footer><div id="modal-root"></div><div id="toast"></div></body></html>',{url:'http://shoptest.localhost/checkout#gapchi_cart=signed-cart',runScripts:'outside-only',pretendToBeVisual:true});t.after(()=>dom.window.close());const {window}=dom,requests=[];
 window.HTMLElement.prototype.scrollIntoView=function(){};
 window.localStorage.setItem('storefront:cart',JSON.stringify([{productId:'previous',variantId:'previous',quantity:1}]));
 window.fetch=async(raw,options={})=>{const url=new URL(raw,window.location.origin),body=options.body?JSON.parse(options.body):undefined;requests.push({path:url.pathname,body});
  if(url.pathname==='/api/storefront')return json({settings:{name:'Store',modules:{},theme:{}},taxonomy:{categories:[],brands:[]},collections:[]});
  if(url.pathname==='/api/session')return json({user:{},csrf:''});
  if(url.pathname==='/api/support/cart')return failed?json({error:'لینک منقضی شده است.'},403):json({lines:[{productId:'p',variantId:'v',quantity:2,attachments:[]}]});
  if(url.pathname==='/api/products')return json([{id:'p',slug:'cup',name:'فنجان',active:true,variants:[{id:'v',name:'سفید',price:120000,stock}]}]);
  throw new Error('Unexpected request '+url.pathname);
 };
 window.eval(asset('controls.js'));window.eval(asset('storefront.js'));return {window,requests,document:window.document};
}

domTest('anonymous checkout redeems chat cart before login and preserves it in normal cart storage',async t=>{
 const {window,document,requests}=page(t);await until(()=>document.querySelector('#checkout-login'));
 const preview=document.querySelector('.checkout-access .checkout-access-preview'),prompt=document.querySelector('.checkout-access .checkout-access-prompt');
 assert.ok(preview,'guest sees the checkout layout behind the sign-in prompt');assert.equal(preview.getAttribute('aria-hidden'),'true');assert.equal(preview.hasAttribute('inert'),true);assert.ok(prompt.contains(document.querySelector('#checkout-login')));assert.equal(prompt.hasAttribute('inert'),false);
 assert.deepEqual(JSON.parse(window.localStorage.getItem('storefront:cart')),[{productId:'p',variantId:'v',quantity:2,attachments:[]}]);
 assert.equal(window.location.hash,'');assert.equal(requests.filter(r=>r.path==='/api/support/cart').length,1);assert.deepEqual(requests.find(r=>r.path==='/api/support/cart').body,{token:'signed-cart'});
 document.querySelector('#checkout-login').click();assert.ok(document.querySelector('#login-form'));assert.equal(JSON.parse(window.localStorage.getItem('storefront:cart'))[0].productId,'p');
 document.querySelector('.modal-close').click();assert.equal(document.querySelector('#login-form'),null);assert.deepEqual(JSON.parse(window.localStorage.getItem('storefront:cart')),[{productId:'p',variantId:'v',quantity:2,attachments:[]}]);assert.equal(document.querySelector('.checkout-access-preview').hasAttribute('inert'),true);
 assert.equal(requests.some(r=>['/api/account/addresses','/api/quote','/api/checkout'].includes(r.path)),false,'guest preview and opening sign-in must not fetch private checkout data or create an order');
});

domTest('invalid chat handoff leaves the existing browser cart intact and shows a recoverable error',async t=>{
 const {window,document,requests}=page(t,{failed:true});await until(()=>document.querySelector('#app [role=alert]')||document.querySelector('#app .empty'));
 assert.match(document.querySelector('#app').textContent,/منقضی/);assert.equal(JSON.parse(window.localStorage.getItem('storefront:cart'))[0].productId,'previous');assert.equal(window.location.hash,'#gapchi_cart=signed-cart');
 assert.equal(document.querySelector('.checkout-access'),null);assert.equal(document.querySelector('#checkout-login'),null);assert.equal(requests.some(r=>['/api/account/addresses','/api/quote','/api/checkout'].includes(r.path)),false);
});

domTest('a redeemed guest handoff with stale stock keeps the cart and offers repair instead of a checkout preview',async t=>{
 const {window,document,requests}=page(t,{stock:1});await until(()=>document.querySelector('.checkout-cart-repair'));
 assert.equal(document.querySelector('.checkout-access'),null);assert.equal(document.querySelector('#checkout-login'),null);assert.equal(document.querySelector('.checkout-cart-repair a').getAttribute('href'),'/order');assert.deepEqual(JSON.parse(window.localStorage.getItem('storefront:cart')),[{productId:'p',variantId:'v',quantity:2,attachments:[]}]);assert.equal(requests.some(r=>['/api/account/addresses','/api/quote','/api/checkout'].includes(r.path)),false);
});
