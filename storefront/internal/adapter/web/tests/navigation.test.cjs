const test=require('node:test'),assert=require('node:assert/strict'),fs=require('node:fs'),path=require('node:path');
let JSDOM;try{({JSDOM}=require('jsdom'));}catch{try{({JSDOM}=require(path.resolve(__dirname,'../../../../../manager/web/node_modules/jsdom')));}catch{}}
const source=fs.readFileSync(path.join(__dirname,'../assets/navigation.js'),'utf8');
const storefront=fs.readFileSync(path.join(__dirname,'../assets/storefront.js'),'utf8');
const domTest=(name,fn)=>test(name,{skip:!JSDOM&&'jsdom required for browser behavior'},fn);
const until=async check=>{for(let n=0;n<150;n++){if(check())return;await new Promise(resolve=>setTimeout(resolve,5));}assert.ok(check(),'expected navigation state');};
function fixture(t,url='http://store.localhost/'){
 const dom=new JSDOM('<!doctype html><html dir="rtl"><body><header id="site-header"></header><main id="app" tabindex="-1"><h1>صفحه فعلی</h1></main><footer id="site-footer"></footer><div id="modal-root"></div><div id="toast"></div></body></html>',{url,runScripts:'outside-only',pretendToBeVisual:true});t.after(()=>dom.window.close());
 const w=dom.window;w.scrollTo=()=>{};w.HTMLElement.prototype.scrollIntoView=function(){};w.matchMedia=()=>({matches:true,addEventListener(){},removeEventListener(){}});w.eval(source);return w;
}
const html=(title,bootstrap={})=>`<!doctype html><html><head><title>${title}</title></head><body><main id="app"><h1>${title}</h1></main><script id="storefront-bootstrap" type="application/json">${JSON.stringify(bootstrap)}</script></body></html>`;
const response=(title,bootstrap={},url)=>({status:200,url,text:async()=>html(title,bootstrap)});
const click=(w,node)=>node.dispatchEvent(new w.MouseEvent('click',{bubbles:true,cancelable:true,button:0}));
function progressClock(w){
 const timers=new Map();let id=0;
 w.setTimeout=(run,delay)=>{timers.set(++id,{run,delay});return id;};w.clearTimeout=id=>timers.delete(id);
 return {get size(){return timers.size;},step(){const next=timers.entries().next().value;assert.ok(next,'scheduled progress update');timers.delete(next[0]);next[1].run();}};
}

domTest('SSR navigation retains the current page while loading, then swaps content without replacing the document',async t=>{
 const w=fixture(t),doc=w.document;let resolve,received;
 w.fetch=()=>new Promise(done=>{resolve=done;});w.StoreNavigation.configure({render:async context=>{received=context.bootstrap;}});
 const pending=w.StoreNavigation.navigate('/brands');await until(()=>resolve);
 assert.equal(doc.querySelector('h1').textContent,'صفحه فعلی');assert.ok(doc.getElementById('route-progress'));
 resolve(response('برندها',{revision:7}));assert.equal(await pending,true);
 assert.equal(w.document,doc);assert.equal(w.location.pathname,'/brands');assert.equal(w.location.hash,'');assert.equal(doc.querySelector('h1').textContent,'برندها');assert.equal(received.revision,7);assert.equal(doc.getElementById('route-progress'),null);
});

domTest('a late superseded response cannot overwrite the latest route or clear its loading state',async t=>{
 const w=fixture(t),pending={};w.fetch=(url,options)=>new Promise((resolve,reject)=>{pending[new URL(url).pathname]={resolve,reject,signal:options.signal};});w.StoreNavigation.configure({render:async()=>{}});
 const first=w.StoreNavigation.navigate('/brands');await until(()=>pending['/brands']);const second=w.StoreNavigation.navigate('/categories');await until(()=>pending['/categories']);
 assert.equal(pending['/brands'].signal.aborted,true);pending['/categories'].resolve(response('دسته‌ها'));await second;pending['/brands'].resolve(response('پاسخ قدیمی'));await first;
 assert.equal(w.location.pathname,'/categories');assert.equal(w.document.querySelector('h1').textContent,'دسته‌ها');assert.equal(w.StoreNavigation.pending,false);
});

for(const template of ['ulduz-gallery','hamid-diamond']){
 domTest(`${template} shows a text-free progress bar that completes only after rendering`,async t=>{
  const w=fixture(t),doc=w.document,clock=progressClock(w);doc.documentElement.setAttribute('data-storefront-template',template);w.matchMedia=()=>({matches:false});
  let resolve,finishRender;w.fetch=()=>new Promise(done=>{resolve=done;});w.StoreNavigation.configure({render:()=>new Promise(done=>{finishRender=done;})});
  const pending=w.StoreNavigation.navigate('/brands');await until(()=>resolve);
  const bar=doc.getElementById('route-progress'),track=bar.querySelector('.route-progress-track'),value=()=>Number(track.style.transform.match(/[\d.]+/)[0]);
  assert.equal(bar.getAttribute('role'),'progressbar');assert.ok(bar.getAttribute('aria-label'));assert.equal(bar.hasAttribute('aria-valuenow'),false,'indeterminate progress must not claim a measured percentage');
  assert.equal(bar.textContent,'');assert.equal(bar.querySelector('.route-progress-label'),null);assert.equal(doc.getElementById('app').getAttribute('aria-busy'),'true');assert.equal(doc.querySelector('h1').textContent,'صفحه فعلی');
  let previous=value();while(clock.size){clock.step();assert.ok(value()>=previous&&value()<1,'pending progress advances without completing');previous=value();}assert.ok(previous>.5);
  resolve(response('برندها'));await until(()=>finishRender);assert.equal(bar.classList.contains('is-complete'),false,'rendering is part of navigation');
  finishRender();assert.equal(await pending,true);assert.equal(track.style.transform,'scaleX(1)');assert.equal(bar.classList.contains('is-complete'),true);assert.equal(doc.getElementById('app').getAttribute('aria-busy'),'false');
  assert.equal(doc.getElementById('route-progress'),bar,'completion remains mounted for its fade');clock.step();assert.equal(doc.getElementById('route-progress'),null);assert.equal(clock.size,0);
 });
 domTest(`${template} keeps the latest navigation bar when requests overlap or a new page starts during fade`,async t=>{
  const w=fixture(t),doc=w.document,clock=progressClock(w),requests={};doc.documentElement.setAttribute('data-storefront-template',template);w.matchMedia=()=>({matches:false});
  w.fetch=url=>new Promise(resolve=>{requests[new URL(url).pathname]=resolve;});w.StoreNavigation.configure({render:async()=>{}});
  const first=w.StoreNavigation.navigate('/brands');await until(()=>requests['/brands']);const original=doc.getElementById('route-progress');
  const second=w.StoreNavigation.navigate('/categories');await until(()=>requests['/categories']);requests['/brands'](response('قدیمی'));await first;
  assert.equal(doc.getElementById('route-progress'),original);assert.equal(original.classList.contains('is-complete'),false);assert.equal(w.StoreNavigation.pending,true);
  requests['/categories'](response('دسته‌ها'));await second;assert.equal(original.classList.contains('is-complete'),true);
  const third=w.StoreNavigation.navigate('/shop');await until(()=>requests['/shop']);const current=doc.getElementById('route-progress');assert.notEqual(current,original);assert.equal(doc.querySelectorAll('#route-progress').length,1);
  clock.step();assert.equal(doc.getElementById('route-progress'),current,'previous fade cannot remove the new bar');assert.equal(current.classList.contains('is-complete'),false);
  requests['/shop'](response('فروشگاه'));await third;clock.step();assert.equal(doc.getElementById('route-progress'),null);assert.equal(clock.size,0);
 });
}

domTest('a failed boutique navigation clears progress and keeps the current page with a retry',async t=>{
 const w=fixture(t),doc=w.document,clock=progressClock(w);doc.documentElement.setAttribute('data-storefront-template','hamid-diamond');w.matchMedia=()=>({matches:false});w.fetch=async()=>{throw new Error('offline');};w.StoreNavigation.configure({});
 assert.equal(await w.StoreNavigation.navigate('/brands'),false);assert.equal(w.StoreNavigation.pending,false);assert.equal(doc.querySelector('h1').textContent,'صفحه فعلی');assert.ok(doc.querySelector('.navigation-error button'));assert.equal(doc.getElementById('app').getAttribute('aria-busy'),'false');
 clock.step();assert.equal(doc.getElementById('route-progress'),null);assert.equal(clock.size,0);
});

domTest('reduced motion uses a stationary boutique indicator without continuous updates',async t=>{
 const w=fixture(t),doc=w.document,clock=progressClock(w);doc.documentElement.setAttribute('data-storefront-template','ulduz-gallery');let resolve;w.fetch=()=>new Promise(done=>{resolve=done;});w.StoreNavigation.configure({});
 const pending=w.StoreNavigation.navigate('/brands');await until(()=>resolve);assert.ok(doc.getElementById('route-progress'));assert.equal(clock.size,0);resolve(response('برندها'));await pending;clock.step();assert.equal(doc.getElementById('route-progress'),null);assert.equal(clock.size,0);
});

domTest('failed navigation preserves content and offers an actual retry that recovers',async t=>{
 const w=fixture(t);let fail=true;w.fetch=async()=>{if(fail)throw new Error('offline');return response('برندها');};w.StoreNavigation.configure({render:async()=>{}});
 assert.equal(await w.StoreNavigation.navigate('/brands'),false);assert.equal(w.location.pathname,'/');assert.equal(w.document.querySelector('h1').textContent,'صفحه فعلی');
 const retry=[...w.document.querySelectorAll('.navigation-error button')].find(el=>el.textContent==='تلاش دوباره');assert.ok(retry);fail=false;click(w,retry);await until(()=>w.location.pathname==='/brands');assert.equal(w.document.querySelector('.navigation-error'),null);
});

domTest('canceling browser Back restores the URL and leaves the unsaved form page in place',async t=>{
 const w=fixture(t);let allowed=true;w.fetch=async url=>response(new URL(url).pathname);w.StoreNavigation.configure({render:async()=>{},canLeave:()=>allowed});
 await w.StoreNavigation.navigate('/seller/products');await w.StoreNavigation.navigate('/seller/branding');
 const popped=[];w.addEventListener('popstate',()=>popped.push(w.location.pathname));allowed=false;w.history.back();
 await until(()=>popped.length===2&&!w.StoreNavigation.pending&&w.location.pathname==='/seller/branding');
 assert.deepEqual(popped,['/seller/products','/seller/branding']);
 assert.equal(w.location.pathname,'/seller/branding');assert.equal(w.document.querySelector('h1').textContent,'/seller/branding');
 allowed=true;w.history.back();await until(()=>w.location.pathname==='/seller/products'&&w.document.querySelector('h1').textContent==='/seller/products');
});

domTest('search submits through real URLs and action/download links stay outside page navigation',async t=>{
 const w=fixture(t);let requested=[];w.fetch=async url=>{requested.push(url);return response('نتایج');};w.StoreNavigation.configure({render:async()=>{}});
 w.document.querySelector('#app').innerHTML='<form class="search-form"><input name="q" value="لباس"><button>جستجو</button></form><a href="/seller" data-panel-action="logout">خروج</a><a href="/api/seller/analytics.csv" download>دریافت</a>';
 const form=w.document.querySelector('form');form.dispatchEvent(new w.Event('submit',{bubbles:true,cancelable:true}));await until(()=>requested.length);
 assert.equal(new URL(requested[0]).pathname,'/search');assert.equal(new URL(requested[0]).searchParams.get('q'),'لباس');
});

domTest('actual storefront hydrates SSR catalog data, marks the selected category and navigates without a new session read',async t=>{
 const w=fixture(t,'http://store.localhost/shop'),doc=w.document,calls=[];
 const config={settings:{name:'فروشگاه',modules:{}},collections:[],taxonomy:{categories:[{id:'men',name:'مردانه',active:true,image:'/assets/men.png'},{id:'women',name:'زنانه',active:true,image:'/assets/women.png'}],brands:[]}};
 const page={products:[],total:0,nextCursor:'',facets:{categories:['مردانه','زنانه'],brands:[],tags:[],sizes:[],colors:[]}};
 w.fetch=async(raw,opts={})=>{const url=new URL(raw,w.location.origin);calls.push({path:url.pathname,options:opts});if(opts.headers?.Accept==='text/html')return response('محصولات',{config,catalog:page},url.href);let body;if(url.pathname==='/api/storefront')body=config;else if(url.pathname==='/api/session')body={user:{},csrf:'test'};else if(url.pathname==='/api/catalog')body=page;else throw new Error(url.pathname);return {ok:true,status:200,json:async()=>body};};
 w.eval(storefront);await until(()=>doc.querySelector('.catalog-categories a'));
 click(w,doc.querySelector('.catalog-categories a'));await until(()=>doc.querySelector('.catalog-categories a[aria-current="page"]'));
 assert.equal(w.document,doc);assert.equal(new URL(w.location.href).searchParams.get('category'),'مردانه');assert.equal(doc.querySelector('.catalog-categories a.active p').textContent,'مردانه');
 assert.equal(calls.filter(call=>call.path==='/api/session').length,1);assert.equal(calls.filter(call=>call.path==='/api/catalog').length,1,'SSR catalog must avoid a second catalog query during hydration');
 assert.equal(doc.querySelector('#app .catalog-empty h2').textContent,'محصولی با این انتخاب‌ها پیدا نشد');
});

domTest('sign-in after client navigation loads saved wishes using the new navigation signal',async t=>{
 const w=fixture(t,'http://store.localhost/shop');let signedIn=false,wishlistRead=false;
 const config={settings:{name:'فروشگاه',modules:{wishlist:true}},collections:[],taxonomy:{categories:[],brands:[]}};
 const page={products:[],total:0,nextCursor:'',facets:{categories:[],brands:[],tags:[],sizes:[],colors:[]}};
 w.fetch=async(raw,opts={})=>{const url=new URL(raw,w.location.origin);if(opts.signal?.aborted)throw new w.DOMException('aborted','AbortError');if(opts.headers?.Accept==='text/html')return response('فروشگاه',{config,catalog:page},url.href);let body;if(url.pathname==='/api/storefront')body=config;else if(url.pathname==='/api/session')body={user:signedIn?{id:'customer'}:{},csrf:'test'};else if(url.pathname==='/api/catalog')body=page;else if(url.pathname==='/api/account/wishlist'){wishlistRead=true;assert.ok(opts.signal);assert.equal(opts.signal.aborted,false);body=['saved-product'];}else throw new Error(url.pathname);return {ok:true,status:200,json:async()=>body};};
 w.eval(storefront);await until(()=>w.document.querySelector('#catalog-products[aria-busy="false"]'));await w.StoreNavigation.navigate('/login');signedIn=true;
 assert.equal(await w.StoreNavigation.navigate('/account',{refreshSession:true}),true);assert.equal(wishlistRead,true);assert.deepEqual(Array.from(w.Storefront.getWishlist()),['saved-product']);
});
