const test = require('node:test');
const assert = require('node:assert/strict');
const fs = require('node:fs');
const vm = require('node:vm');
const path = require('node:path');

const product = id => ({id,slug:id,name:`محصول ${id}`,category:'لباس مردانه',brand:'برند',image:'/assets/images/category-1.png',variants:[{id:`${id}-v`,name:'M',size:'M',colorName:'مشکی',price:100000,stock:2}]});
const flush = () => new Promise(resolve => setImmediate(resolve));

function fixture(route, responder, stored = {}) {
  const elements = new Map(), events = new Map(), calls = [], storage = new Map(Object.entries(stored));
  class Element {
    constructor(selector) {this.selector=selector;this.innerHTML='';this.textContent='';this.dataset={};this.listeners=new Map();this.style={setProperty(){}};this.classList={add(){},remove(){},toggle(){},contains(){return false}};this.value='';this.checked=false;this.isConnected=true;}
    querySelector(selector) {return element(selector);}
    querySelectorAll() {return [];}
    addEventListener(type,handler) {this.listeners.set(type,handler);}
    setAttribute(key,value) {this[key]=value;}
    insertAdjacentHTML(where,html) {this.innerHTML+=html;}
    remove() {this.isConnected=false;}
    scrollIntoView() {}
    focus() {}
    getAttribute(key) {return this[key];}
    removeAttribute(key) {delete this[key];}
  }
  function element(selector) {if(!elements.has(selector))elements.set(selector,new Element(selector));return elements.get(selector);}
  const start=new URL(route,'https://store.example');
  const location={origin:start.origin,pathname:start.pathname,search:start.search,href:start.href};
  const document={readyState:'loading',title:'',hidden:false,querySelector:element,querySelectorAll:()=>[],body:new Element('body'),documentElement:new Element('html'),addEventListener:(type,handler)=>events.set(type,handler)};
  const context={window:{},document,location,history:{replaceState(_,__,url){const next=new URL(url);location.href=next.href;location.search=next.search;}},localStorage:{getItem:key=>storage.get(key)||null,setItem:(key,value)=>storage.set(key,value)},URL,URLSearchParams,Intl,FormData,crypto:require('node:crypto').webcrypto,innerWidth:1280,matchMedia:()=>({matches:true}),setTimeout:()=>1,clearTimeout(){},setInterval:()=>1,clearInterval(){},fetch:async (url,options={})=>{calls.push({url,options});const out=await responder(new URL(url,start.origin),options);return {ok:out?.ok!==false,status:out?.status||200,json:async()=>out?.body??out};}};
  vm.runInNewContext(fs.readFileSync(path.join(__dirname,'../assets/storefront.js'),'utf8'),context);
  return {elements,calls,location,window:context.window,start:()=>events.get('DOMContentLoaded')(),element};
}
function base(url) {
  if(url.pathname==='/api/storefront')return {settings:{name:'فروشگاه',modules:{collections:true}},collections:[{collection:{id:'c1',slug:'smart',name:'کالکشن هوشمند',mode:'automatic'},count:3,preview:[product('preview-only')]}]};
  if(url.pathname==='/api/session')return {user:{},csrf:'test'};
  throw new Error(`Unexpected request ${url.pathname}`);
}

test('collection pages render server membership and send filters/cursor without loading the full catalog',async()=>{
  let count=0;
  const f=fixture('/collections/smart?brand=Brand&stock=1&min=100&sort=cheap',(url,options)=>{
    if(url.pathname!=='/api/collections/smart')return base(url);
    assert.equal(options.body,undefined);
    assert.equal(url.searchParams.get('limit'),'24');
    assert.equal(url.searchParams.get('brand'),'Brand');
    assert.equal(url.searchParams.get('available'),count<2?'1':null);
    assert.equal(url.searchParams.get('min'),'1000','visible tomans are converted to rials');
    assert.equal(url.searchParams.get('sort'),'price-asc');
    count++;
    if(count===1)return {collection:{name:'کالکشن هوشمند'},products:[product('server-one')],total:3,nextCursor:'opaque-page-two',facets:{brands:['Brand']}};
    assert.equal(url.searchParams.get('cursor'),count===2?'opaque-page-two':null);
    return {collection:{name:'کالکشن هوشمند'},products:[product('server-two')],total:3,nextCursor:''};
  });
  await f.start();
  assert.match(f.element('#catalog-products').innerHTML,/server-one/);
  assert.doesNotMatch(f.element('#catalog-products').innerHTML,/preview-only/,'summary previews cannot become collection membership');
  assert.equal(f.calls.some(call=>new URL(call.url,'https://store.example').pathname==='/api/products'),false);
  f.element('[data-cursor-next]').listeners.get('click')();
  await flush();
  assert.match(f.element('#catalog-products').innerHTML,/server-two/);
  assert.equal(new URL(f.location.href).searchParams.get('cursor'),'opaque-page-two');
  f.element('#stock').onchange({target:{checked:false}});
  await flush();
  const last=new URL(f.calls.at(-1).url,'https://store.example');
  assert.equal(last.searchParams.has('cursor'),false,'changing filters resets the cursor');
  assert.equal(last.searchParams.has('available'),false);
});

test('ordinary information pages request only store metadata and session',async()=>{
  const f=fixture('/pages/about',base);await f.start();
  assert.deepEqual(f.calls.map(call=>call.url),['/api/storefront','/api/session']);
  assert.match(f.element('#app').innerHTML,/درباره فروشگاه/);
});

test('managed brands show names without logos and support searching without loading products',async()=>{
  const f=fixture('/brands',url=>url.pathname==='/api/storefront'?{
    settings:{name:'فروشگاه',modules:{}},collections:[],
    taxonomy:{categories:[{id:'cat',name:'دسته واقعی',active:true}],brands:[{id:'one',name:'برند الف',active:true,productCount:2},{id:'two',name:'برند دیگر',active:true,productCount:1}]}
  }:base(url));
  await f.start();
  assert.match(f.element('#brands-grid').innerHTML,/برند الف/);
  assert.match(f.element('#brands-grid').innerHTML,/برند دیگر/);
  assert.equal(f.calls.length,2,'navigation data must reuse the storefront taxonomy cache');
  f.element('#brands-search').value='الف';
  f.element('#brands-search').listeners.get('input')();
  assert.match(f.element('#brands-grid').innerHTML,/برند الف/);
  assert.doesNotMatch(f.element('#brands-grid').innerHTML,/برند دیگر/);
  f.element('#brands-search').value='وجود ندارد';
  f.element('#brands-search').listeners.get('input')();
  assert.match(f.element('#brands-grid').innerHTML,/brands-clear/);
  f.element('#brands-clear').listeners.get('click')();
  assert.match(f.element('#brands-grid').innerHTML,/برند دیگر/);
});

test('an empty managed taxonomy has useful browse links and no invented categories or brands',async()=>{
  const f=fixture('/brands',url=>url.pathname==='/api/storefront'?{settings:{name:'فروشگاه',modules:{}},collections:[],taxonomy:{categories:[],brands:[]}}:base(url));
  await f.start();
  assert.match(f.element('#brands-grid').innerHTML,/محصولات بدون برند/);
  assert.match(f.element('#brands-grid').innerHTML,/href="\/shop"/);
  assert.match(f.element('#mega-columns').innerHTML,/هنوز دسته‌بندی فعالی ثبت نشده/);
  assert.doesNotMatch(f.element('#site-header').innerHTML,/data-mega="0"/);
});

test('a product with no brand or category has no empty identity links',async()=>{
  const item={...product('unbranded'),category:'',brand:'',brandId:null,specs:{},attachments:[]};
  const f=fixture('/products/unbranded',url=>{
    if(url.pathname==='/api/products/unbranded')return item;
    if(url.pathname==='/api/products/unbranded/reviews')return [];
    if(url.pathname==='/api/catalog')return {products:[],total:0};
    return base(url);
  });
  await f.start();
  assert.match(f.element('#app').innerHTML,/محصول unbranded/);
  assert.doesNotMatch(f.element('#app').innerHTML,/class="brand-name"/);
  assert.doesNotMatch(f.element('#app').innerHTML,/دسته‌بندی: <a/);
  assert.match(f.element('#app').innerHTML,/مشخصات بیشتری برای این محصول ثبت نشده/);
});

test('home uses a fixed number of bounded catalog reads, independent of collection count',async()=>{
  const f=fixture('/',url=>url.pathname==='/api/catalog'?{products:[product('home')],total:1,facets:{brands:['برند']}}:base(url));
  await f.start();
  const catalogs=f.calls.filter(call=>call.url.startsWith('/api/catalog?'));
  assert.equal(catalogs.length,3);
  assert.ok(catalogs.every(call=>new URL(call.url,'https://store.example').searchParams.get('limit')==='10'));
  assert.equal(f.calls.some(call=>call.url.startsWith('/api/collections/')),false);
  assert.equal(f.calls.some(call=>call.url==='/api/products'),false);
});

test('cart resolves only cart product IDs, retaining quantities and full variants',async()=>{
  const lines=[{productId:'cart-one',variantId:'cart-one-v',quantity:2,attachments:[]}];
  const f=fixture('/order',url=>{
    if(url.pathname==='/api/products'){assert.equal(url.searchParams.get('ids'),'cart-one');return [product('cart-one')];}
    return base(url);
  },{'storefront:cart':JSON.stringify(lines)});
  await f.start();
  assert.match(f.element('#app').innerHTML,/محصول cart-one/);
  assert.equal(f.calls.filter(call=>call.url.startsWith('/api/products?')).length,1);
  assert.equal(f.calls.some(call=>call.url==='/api/products'),false);
});

test('catalog request errors show a real retry instead of stale preview products',async()=>{
  const f=fixture('/shop',url=>url.pathname==='/api/catalog'?{ok:false,status:503,body:{error:'سرویس موقتاً در دسترس نیست'}}:base(url));
  await f.start();
  assert.match(f.element('#catalog-products').innerHTML,/سرویس موقتاً در دسترس نیست/);
  assert.match(f.element('#catalog-products').innerHTML,/catalog-retry/);
  assert.doesNotMatch(f.element('#catalog-products').innerHTML,/preview-only/);
  assert.equal(f.element('#catalog-products')['aria-busy'],'false');
});
