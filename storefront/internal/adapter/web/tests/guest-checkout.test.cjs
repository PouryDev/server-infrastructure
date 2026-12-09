const test=require('node:test');
const assert=require('node:assert/strict');
const fs=require('node:fs');
const path=require('node:path');
let JSDOM;
try{({JSDOM}=require('jsdom'));}catch(_){try{({JSDOM}=require(path.resolve(__dirname,'../../../../../manager/web/node_modules/jsdom')));}catch(_){}}
const domTest=(name,fn)=>test(name,{skip:!JSDOM&&'jsdom required'},fn);
const asset=name=>fs.readFileSync(path.join(__dirname,'../assets',name),'utf8');
const json=(body,status=200)=>({ok:status>=200&&status<300,status,json:async()=>body});
async function until(predicate){for(let i=0;i<200;i++){if(predicate())return;await new Promise(resolve=>setTimeout(resolve,5));}assert.ok(predicate(),'expected guest checkout state');}
const cartLines=()=>[{productId:'p',variantId:'v',quantity:2,attachments:[]}];
const protectedPaths=new Set(['/api/account/addresses','/api/quote','/api/checkout']);
const readCart=window=>JSON.parse(window.localStorage.getItem('storefront:cart'));

function page(t,{entry='direct',cart=cartLines(),stock=3}={}){
 const url=entry==='cart'?'http://shoptest.localhost/order':entry==='handoff'?'http://shoptest.localhost/checkout#gapchi_cart=signed-cart':'http://shoptest.localhost/checkout';
 const dom=new JSDOM('<!doctype html><html lang="fa" dir="rtl"><body><header id="site-header"></header><main id="app" tabindex="-1"></main><footer id="site-footer"></footer><div id="modal-root"></div><div id="toast"></div><iframe id="storefront-gapchi-widget" title="پشتیبانی"></iframe></body></html>',{url,runScripts:'outside-only',pretendToBeVisual:true});
 t.after(()=>dom.window.close());const {window}=dom,requests=[],navigations=[];let authenticated=false;
 window.scrollTo=()=>{};window.HTMLElement.prototype.scrollIntoView=function(){};window.matchMedia=()=>({matches:false,addEventListener(){},removeEventListener(){}});
 window.document.querySelector('#storefront-gapchi-widget').inert=false;
 window.localStorage.setItem('storefront:cart',JSON.stringify(cart));
 const config={settings:{name:'فروشگاه نمونه',theme:{},modules:{}},taxonomy:{categories:[],brands:[]},collections:[]};
 const product={id:'p',slug:'cup',name:'فنجان نمونه',image:'/assets/images/category-1.png',active:true,variants:[{id:'v',name:'سفید',price:120000,stock}]};
 window.document.addEventListener('storefront:navigated',event=>navigations.push(event.detail.url));
 window.fetch=async(raw,options={})=>{
  const url=new URL(raw,window.location.origin),body=options.body?JSON.parse(options.body):undefined;requests.push({path:url.pathname,body,authenticated,accept:options.headers?.Accept});
  if(options.headers?.Accept==='text/html')return {status:200,url:url.href,text:async()=>`<!doctype html><html><head><title>تکمیل خرید</title></head><body><main id="app" tabindex="-1"></main><script id="storefront-bootstrap" type="application/json">${JSON.stringify({config})}</script></body></html>`};
  if(url.pathname==='/api/storefront')return json(config);
  if(url.pathname==='/api/session')return json({user:authenticated?{id:'customer',name:'مشتری نمونه',phone:'+989120000103'}:{},csrf:authenticated?'csrf-test':''});
  if(url.pathname==='/api/products')return json([product]);
  if(url.pathname==='/api/support/cart')return json({lines:cartLines()});
  if(url.pathname==='/api/auth/options')return json({password:true,otp:false,registration:true,mock:false});
  if(url.pathname==='/api/auth/login'){authenticated=true;return json({user:{id:'customer',name:'مشتری نمونه',phone:'+989120000103'},csrf:'csrf-test'});}
  if(protectedPaths.has(url.pathname)&&!authenticated)throw Error('Guest requested private checkout endpoint: '+url.pathname);
  if(url.pathname==='/api/account/addresses')return json([{id:'home',label:'خانه',default:true,address:{name:'مشتری نمونه',phone:'+989120000103',province:'تهران',city:'تهران',street:'خیابان نمونه، پلاک ۱۲',postal:'1234567890'}}]);
  if(url.pathname==='/api/quote')return json({subtotal:240000,discount:0,shipping:0,total:240000,delivery:{methodId:'post'},deliveryOptions:[{methodId:'post',name:'پست',from:'2026-11-25',to:'2026-11-27',fee:0}],gateways:[{id:'zibal',name:'زیبال',enabled:true}]});
  if(url.pathname==='/api/checkout')throw Error('Preview or sign-in must not submit an order');
  throw Error('Unexpected request '+url.pathname);
 };
 for(const file of ['controls.js','iran-locations.js','payments.js','navigation.js','auth.js','storefront.js'])window.eval(asset(file));
 return {window,document:window.document,requests,navigations};
}

function assertGuestPreview(document){
 const access=document.querySelector('.checkout-access'),preview=access?.querySelector('.checkout-access-preview'),prompt=access?.querySelector('.checkout-access-prompt'),button=document.querySelector('#checkout-login');
 assert.ok(access,'valid guest cart has a checkout preview');assert.ok(preview);assert.ok(prompt);assert.equal(preview.getAttribute('aria-hidden'),'true');assert.equal(preview.hasAttribute('inert'),true);assert.ok(prompt.contains(button));assert.equal(button.disabled,false);assert.equal(button.closest('[inert]'),null);assert.equal(prompt.closest('[aria-hidden="true"]'),null);
 assert.match(button.textContent,/ورود|ثبت.?نام/);assert.equal(document.querySelector('#checkout-form'),null,'guest preview does not expose the real address/payment form');
}

domTest('direct guest checkout shows an inaccessible background preview and makes no private checkout calls',async t=>{
 const {window,document,requests}=page(t);await until(()=>document.querySelector('#checkout-login'));
 assertGuestPreview(document);assert.deepEqual(readCart(window),cartLines());assert.equal(requests.some(request=>protectedPaths.has(request.path)),false);assert.equal(document.querySelector('#modal-root [role=dialog]'),null,'sign-in opens on the explicit foreground CTA');
});

for(const entry of ['cart','handoff'])domTest(`${entry==='cart'?'normal cart':'widget handoff'} preserves the exact cart through cancel and returns to checkout after login`,async t=>{
 const {window,document,requests,navigations}=page(t,{entry});
 if(entry==='cart'){await until(()=>document.querySelector('.summary a[href="/checkout"]'));document.querySelector('.summary a[href="/checkout"]').click();}
 await until(()=>document.querySelector('#checkout-login'));assertGuestPreview(document);const expected=readCart(window);assert.deepEqual(expected,cartLines());
 const widget=document.querySelector('#storefront-gapchi-widget');assert.equal(widget.hasAttribute('src'),false);assert.equal(widget.inert,false);
 assert.equal(requests.some(request=>protectedPaths.has(request.path)),false);
 document.querySelector('#checkout-login').click();await until(()=>document.querySelector('#login-form [name=password]'));
 assert.ok(document.querySelector('#modal-root [role=dialog]'));assert.equal(document.body.classList.contains('no-scroll'),true);assert.equal(widget.inert,true,'chat launcher is inaccessible while the sign-in dialog is open');assert.deepEqual(readCart(window),expected);assert.equal(requests.some(request=>protectedPaths.has(request.path)),false);
 document.querySelector('.modal-close').click();assert.equal(document.querySelector('#login-form'),null);assert.equal(document.body.classList.contains('no-scroll'),false);assert.equal(widget.inert,false,'closing sign-in restores the chat launcher');assertGuestPreview(document);assert.deepEqual(readCart(window),expected);
 document.querySelector('#checkout-login').click();await until(()=>document.querySelector('#login-form [name=password]'));
 assert.equal(widget.inert,true);
 const form=document.querySelector('#login-form');form.elements.phone.value='09120000103';form.elements.password.value='local-test-password';form.dispatchEvent(new window.Event('submit',{bubbles:true,cancelable:true}));
 await until(()=>document.querySelector('#checkout-form')&&document.querySelector('.checkout-address-card')&&navigations.length>=(entry==='cart'?2:1));
 assert.equal(window.location.pathname,'/checkout');assert.equal(window.location.hash,'');assert.equal(document.querySelector('.checkout-access'),null);assert.equal(document.querySelector('#modal-root [role=dialog]'),null);assert.equal(widget.inert,false,'successful sign-in also restores the chat launcher');assert.deepEqual(readCart(window),expected);
 assert.ok(requests.some(request=>request.path==='/api/auth/login'));assert.ok(requests.some(request=>request.path==='/api/account/addresses'));assert.equal(requests.some(request=>protectedPaths.has(request.path)&&!request.authenticated),false);assert.equal(requests.some(request=>request.path==='/api/checkout'),false);
 if(entry==='handoff')assert.equal(requests.filter(request=>request.path==='/api/support/cart').length,1,'login does not redeem the handoff twice');
});

domTest('an empty guest cart shows the ordinary empty cart instead of the sign-in preview',async t=>{
 const {window,document,requests}=page(t,{cart:[]});await until(()=>document.querySelector('#app .empty'));
 assert.match(document.querySelector('#app').textContent,/سبد خرید.*خالی/);assert.equal(document.querySelector('.checkout-access'),null);assert.equal(document.querySelector('#checkout-login'),null);assert.deepEqual(readCart(window),[]);assert.equal(requests.some(request=>protectedPaths.has(request.path)),false);
});

for(const cart of [[{productId:'p',variantId:'missing',quantity:1}],[{productId:'p',variantId:'v',quantity:4}],[{productId:'gone',variantId:'v',quantity:1}],[{productId:'p',variantId:'v',quantity:2},{productId:'p',variantId:'v',quantity:2}]])domTest('a stale guest cart retains its exact lines and requires repair before sign-in: '+JSON.stringify(cart),async t=>{
 const {window,document,requests}=page(t,{cart});await until(()=>document.querySelector('.checkout-cart-repair'));
 assert.equal(document.querySelector('.checkout-access'),null);assert.equal(document.querySelector('#checkout-login'),null);assert.equal(document.querySelector('.checkout-cart-repair a').getAttribute('href'),'/order');assert.deepEqual(readCart(window),cart);assert.equal(requests.some(request=>protectedPaths.has(request.path)),false);
});
