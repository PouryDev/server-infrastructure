const test=require('node:test'),assert=require('node:assert/strict'),fs=require('node:fs'),path=require('node:path');
let JSDOM;try{({JSDOM}=require('jsdom'));}catch{try{({JSDOM}=require(path.resolve(__dirname,'../../../../../manager/web/node_modules/jsdom')));}catch{}}
const asset=name=>fs.readFileSync(path.join(__dirname,'../assets',name),'utf8');
const domTest=(name,fn)=>test(name,{skip:!JSDOM&&'jsdom required for browser behavior'},fn);
const until=async check=>{for(let n=0;n<150;n++){if(check())return;await new Promise(resolve=>setTimeout(resolve,5));}assert.ok(check(),'expected hydration state');};
const config={settings:{name:'فروشگاه',modules:{},banners:[]},collections:[],taxonomy:{categories:[],brands:[]}};
const content='<section data-ssr-content><h1>محصولات فروشگاه</h1><a href="/products/sample">محصول قابل مشاهده</a></section>';
const bootstrap=`<script id="storefront-bootstrap" type="application/json">${JSON.stringify({config})}</script>`;

function fixture(t,route,initialContent,boot={config}){
 const initialBootstrap=`<script id="storefront-bootstrap" type="application/json">${JSON.stringify(boot)}</script>`;
 const dom=new JSDOM(`<!doctype html><html dir="rtl"><body><header id="site-header"></header><main id="app" tabindex="-1">${initialContent}</main><footer id="site-footer"></footer><div id="modal-root"></div><div id="toast"></div>${initialBootstrap}</body></html>`,{url:'http://store.localhost'+route,runScripts:'outside-only',pretendToBeVisual:true});
 t.after(()=>dom.window.close());const w=dom.window,pending=[];
 w.scrollTo=()=>{};w.HTMLElement.prototype.scrollIntoView=function(){};w.matchMedia=()=>({matches:true,addEventListener(){},removeEventListener(){}});
 w.fetch=async(raw,options={})=>{
  const url=new URL(raw,w.location.origin);
  if(options.headers?.Accept==='text/html')return {status:200,url:url.href,text:async()=>`<!doctype html><html><body><main id="app">${content}</main>${bootstrap}</body></html>`};
  if(url.pathname==='/api/session')return {ok:true,json:async()=>({user:{},csrf:'test'})};
  if(url.pathname==='/api/catalog')return new Promise(resolve=>pending.push(()=>resolve({ok:true,json:async()=>({products:[],total:0,facets:{}})})));
  throw new Error('Unexpected request '+url.pathname);
 };
 w.eval(asset('navigation.js'));w.eval(asset('jemeh.js'));w.eval(asset('storefront.js'));
 return {w,pending};
}

domTest('both home templates reuse the SSR rails without another catalog round trip',async t=>{
 for(const template of ['', 'jemeh-shop']){
  const emptyPage={products:[],total:0},home={popular:emptyPage,newest:emptyPage,...(!template?{house:emptyPage}:{})};
  const {w,pending}=fixture(t,'/',content,{config:{...config,settings:{...config.settings,theme:{template}}},home});
  await until(()=>w.document.querySelector(template?'.jemeh-home':'.hero-layout'));
  assert.equal(pending.length,0,'the hydrated home must not fetch catalog rails again');
 }
});

domTest('initial home hydration preserves visible server content while catalog requests are pending',async t=>{
 const {w,pending}=fixture(t,'/',content),serverContent=w.document.querySelector('[data-ssr-content]');
 await until(()=>pending.length===3);
 assert.equal(w.document.querySelector('[data-ssr-content]'),serverContent,'hydration must preserve the existing server-rendered DOM');
 assert.equal(w.document.querySelector('#app .catalog-loading'),null);
 assert.match(w.document.querySelector('#app').textContent,/محصول قابل مشاهده/);
 pending.forEach(resolve=>resolve());await until(()=>w.document.querySelector('#app .hero-layout'));
 assert.equal(w.document.querySelector('[data-ssr-content]'),null,'swap the complete interactive home after its data arrives');
});

domTest('SPA navigation keeps the received home SSR visible until its interactive rendering is ready',async t=>{
 const {w,pending}=fixture(t,'/pages/about','<h1>درباره فروشگاه</h1>');
 await until(()=>w.document.querySelector('#app .content-page'));
 const navigation=w.StoreNavigation.navigate('/');await until(()=>pending.length===3);
 assert.ok(w.document.querySelector('#app [data-ssr-content]'));
 assert.equal(w.document.querySelector('#app .catalog-loading'),null);
 assert.match(w.document.querySelector('#app').textContent,/محصول قابل مشاهده/);
 assert.equal(w.StoreNavigation.pending,true);
 pending.forEach(resolve=>resolve());assert.equal(await navigation,true);
 assert.ok(w.document.querySelector('#app .hero-layout'));
 assert.equal(w.StoreNavigation.pending,false);
});
