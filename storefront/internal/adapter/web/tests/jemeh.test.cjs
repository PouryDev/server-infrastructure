const test=require('node:test'),assert=require('node:assert/strict'),fs=require('node:fs'),path=require('node:path');
let JSDOM;try{({JSDOM}=require('jsdom'));}catch{try{({JSDOM}=require(path.resolve(__dirname,'../../../../../manager/web/node_modules/jsdom')));}catch{}}
const source=name=>fs.readFileSync(path.join(__dirname,'../assets/'+name),'utf8');
const domTest=(name,fn)=>test(name,{skip:!JSDOM&&'jsdom required'},fn);
async function until(check){for(let i=0;i<180;i++){if(check())return;await new Promise(r=>setTimeout(r,5));}assert.ok(check(),'expected rendered route');}
async function fixture(t,{template='jemeh-shop',route='/',reduced=false,user={}}={}){
 const dom=new JSDOM('<!doctype html><html lang="fa" dir="rtl"><body><header id="site-header"></header><main id="app"></main><footer id="site-footer"></footer><div id="modal-root"></div><div id="toast"></div></body></html>',{url:'http://test.localhost'+route,runScripts:'outside-only',pretendToBeVisual:true});
 t.after(()=>dom.window.close());const w=dom.window;w.innerWidth=390;w.HTMLElement.prototype.scrollIntoView=function(){};
 const motion=new w.EventTarget();motion.matches=reduced;w.matchMedia=()=>motion;const observers=[];
 w.IntersectionObserver=class{constructor(callback){this.callback=callback;this.elements=[];observers.push(this);}observe(el){this.elements.push(el);}unobserve(){}disconnect(){this.disconnected=true;}};
 const products=Array.from({length:8},(_,i)=>({id:'p'+i,slug:'product-'+i,name:'گردنبند '+i,image:'/assets/p'+i+'.jpg',category:'اکسسوری',active:true,variants:[{id:'v'+i,stock:4,price:1500000}]}));
 const settings={name:'جمه',logo:'/assets/jemeh.png',theme:{template,mode:'dark',primary:'#bf224a',accent:'#fb7185',darkLogo:true},modules:{wishlist:true,discounts:true,collections:true},contentPages:{about:{body:'درباره جمه'}},banners:[0,1].map(i=>({id:'b'+i,active:true,image:'/assets/hero'+i+'.jpg',href:'/products/product-'+i,alt:'انتخاب '+i}))};
 w.fetch=async raw=>{const url=new URL(raw,w.location.origin);let body;
  if(url.pathname==='/api/storefront')body={settings,collections:[{id:'c',slug:'accessories',name:'اکسسوری',image:'/assets/cat.jpg',preview:products}],taxonomy:{categories:['اکسسوری','کفش','شلوار'].map((name,i)=>({id:'c'+i,name,slug:'cat-'+i,image:'/assets/cat'+i+'.jpg',active:true})),brands:[]}};
  else if(url.pathname==='/api/session')body={user,csrf:'test'};
  else if(url.pathname==='/api/account/summary')body={Total:6,Pending:1,Processing:2,Delivered:3};
  else if(url.pathname==='/api/account/addresses'||url.pathname==='/api/customer/returns'||url.pathname==='/api/account/wishlist')body=[];
  else if(url.pathname==='/api/account/orders')body={orders:[],hasMore:false};
  else if(url.pathname==='/api/catalog')body={products,total:products.length,facets:{categories:['اکسسوری','کفش','شلوار']}};
  else if(url.pathname==='/api/products/product-0')body=products[0];
  else if(url.pathname==='/api/products/product-0/reviews')body=[];
  else throw new Error('Unexpected request '+url.pathname);
  return {ok:true,status:200,json:async()=>body};
 };
 w.StorePanel={leave:async()=>{},render:async()=>{w.document.body.classList.add('panel-mode');w.document.querySelector('#app').innerHTML='<div id="panel-content">پنل</div>';}};
 w.eval(source('controls.js'));w.eval(source('jemeh.js'));w.eval(source('customer.js'));w.eval(source('storefront.js'));
 await until(()=>w.document.querySelector(template==='jemeh-shop'&&route==='/'?'.jemeh-home':route.startsWith('/seller')||route.startsWith('/admin')?'#panel-content':route.startsWith('/account')?user.id?'#customer-content[aria-busy=false]':'.jemeh-account-guest':route.startsWith('/products/')?'.product-layout':route.startsWith('/category/')?'#catalog-products .product-card':'.hero-layout'));
 return {w,document:w.document,observers,motion};
}

domTest('jemeh shop has an independent public home with real source links and the shared swipe carousel',async t=>{
 const {w,document:d}=await fixture(t);assert.equal(w.StoreJemeh.name,'jemeh shop');assert.equal(d.documentElement.getAttribute('data-storefront-template'),'jemeh-shop');assert.equal(d.querySelector('.jemeh-intro'),null);assert.doesNotMatch(d.querySelector('#app').textContent,/خودت باش/);assert.equal(d.querySelector('.winner'),null);assert.equal(d.querySelectorAll('.jemeh-category').length,3);assert.equal(d.querySelectorAll('.jemeh-slide-caption').length,2);assert.equal(d.querySelectorAll('[data-carousel] [data-hero-slide]').length,2);assert.equal(d.querySelector('.jemeh-category').getAttribute('href'),'/shop?category='+encodeURIComponent('اکسسوری'));assert.ok(d.querySelector('.jemeh-story[href="/products/product-0"]'));
 const hearts=d.querySelectorAll('[data-wish=p0]');hearts[0].click();assert.ok([...hearts].every(button=>button.getAttribute('aria-pressed')==='true'));
});

domTest('classic store rendering stays classic even with Jemeh assets loaded',async t=>{
 const {document:d,observers}=await fixture(t,{template:''});assert.equal(d.documentElement.getAttribute('data-storefront-template'),'');assert.equal(d.querySelector('.jemeh-home'),null);assert.ok(d.querySelector('.hero-layout'));assert.ok(d.querySelector('.winner'));assert.equal(observers.length,0);assert.equal(d.documentElement.hasAttribute('data-jemeh-motion'),false);
});

domTest('public Jemeh styling is absent from seller and administrator routes',async t=>{
 for(const route of ['/seller','/admin']){const {document:d,observers,w}=await fixture(t,{route});assert.equal(d.documentElement.getAttribute('data-storefront-template'),'');assert.equal(d.documentElement.getAttribute('data-theme'),'light');assert.equal(observers.length,0);w.StoreJemeh.mount();assert.equal(d.documentElement.hasAttribute('data-jemeh-motion'),false);}
});

domTest('reduced motion leaves all Jemeh content visible and avoids reveal observers',async t=>{
 const {w,document:d,observers}=await fixture(t,{reduced:true});assert.equal(observers.length,0);assert.equal(d.documentElement.hasAttribute('data-jemeh-motion'),false);assert.equal(d.querySelector('.product-card').classList.contains('jemeh-reveal-ready'),false);assert.match(source('jemeh.css'),/@media\(prefers-reduced-motion:reduce\)/);w.StoreJemeh.dispose();assert.equal(d.querySelector('.jemeh-home')!==null,true);
});

domTest('Jemeh motion pauses when hidden and route cleanup disconnects observers',async t=>{
 const {w,document:d,observers}=await fixture(t);assert.ok(observers.length);assert.equal(d.documentElement.hasAttribute('data-jemeh-motion'),true);Object.defineProperty(d,'hidden',{value:true,configurable:true});d.dispatchEvent(new w.Event('visibilitychange'));assert.equal(d.documentElement.hasAttribute('data-jemeh-motion'),false);w.StoreJemeh.dispose();assert.ok(observers.every(observer=>observer.disconnected));
});


domTest('category URLs resolve their slug to the public Persian category label',async t=>{
 const {document:d}=await fixture(t,{route:'/category/cat-1'});
 assert.equal(d.querySelector('.catalog-title').textContent,'کفش');
 assert.match(d.querySelector('#active-filters').textContent,/کفش/);
 assert.doesNotMatch(d.querySelector('#active-filters').textContent,/cat-1/);
});


domTest('Jemeh navigation keeps one shared indicator and preserves the focused link while changing routes',async t=>{
 const {w,document:d}=await fixture(t),nav=d.querySelector('.jemeh-bottom-nav'),indicator=nav.querySelector('.jemeh-nav-indicator'),links=[['/','home','خانه',false],['/categories','grid','دسته‌بندی‌ها',true],['/order','bag','سبد خرید',false],['/account','user','پروفایل',false]];
 nav.querySelectorAll('a')[1].focus();w.StoreJemeh.bottomNav(links);
 assert.equal(d.querySelector('.bottom-nav'),nav);assert.equal(nav.querySelector('.jemeh-nav-indicator'),indicator);assert.equal(d.activeElement,nav.querySelectorAll('a')[1]);
 assert.equal(nav.style.getPropertyValue('--jemeh-nav-index'),'2');assert.equal(nav.querySelectorAll('[aria-current=page]').length,1);assert.equal(nav.querySelector('[aria-current=page]').getAttribute('href'),'/categories');
 links[1][3]=false;links[3][3]=true;w.StoreJemeh.bottomNav(links);assert.equal(nav.style.getPropertyValue('--jemeh-nav-index'),'0');
 links[3][3]=false;w.StoreJemeh.bottomNav(links);assert.ok(nav.classList.contains('jemeh-nav-unselected'));assert.equal(nav.querySelector('[aria-current=page]'),null);
});

domTest('Jemeh uses its own icon set and leaves classic icons unchanged',async t=>{
 const j=await fixture(t);for(const name of ['home','grid','bag','user','heart','search','box','pin','check','return','chat','info'])assert.match(j.w.Storefront.icon(name),/jemeh-icon/);
 const classic=await fixture(t,{template:''});assert.doesNotMatch(classic.w.Storefront.icon('home'),/jemeh-icon/);assert.equal(classic.document.querySelector('.jemeh-nav-indicator'),null);
});

domTest('Jemeh guest profile has an independent login presentation without invented order counts',async t=>{
 const {document:d}=await fixture(t,{route:'/account'});assert.ok(d.querySelector('.jemeh-account-guest'));assert.equal(d.querySelector('.login-card'),null);assert.ok(d.querySelector('#account-login'));assert.equal(d.querySelector('.jemeh-account-stat-grid'),null);
});

domTest('signed-in Jemeh profile uses real summary values and keeps account actions accessible',async t=>{
 const {document:d}=await fixture(t,{route:'/account',user:{id:'u',name:'دوست جمه',phone:'+989120000001',role:'customer'}});
 assert.ok(d.querySelector('.jemeh-account-identity'));assert.equal(d.querySelector('.customer-welcome'),null);assert.equal(d.querySelector('.account-person'),null);
 assert.deepEqual([...d.querySelectorAll('.jemeh-account-stat-grid strong')].map(x=>x.textContent),['۶','۲','۳']);assert.equal(d.querySelector('a[href*=awaiting_payment]'),null);
 for(const tab of ['orders','addresses','wishlist','profile'])assert.ok(d.querySelector(`[data-account-shortcut="${tab}"]`));
 assert.equal(d.querySelectorAll('#customer-logout').length,1);assert.ok(d.querySelector('a[href="/account?tab=returns"]'));assert.ok(d.querySelector('.jemeh-account-empty a[href="/shop"]'));
});

domTest('Jemeh profile settings retain the actual editable forms and validation controls',async t=>{
 const {document:d}=await fixture(t,{route:'/account?tab=profile',user:{id:'u',name:'دوست جمه',phone:'+989120000001',role:'customer'}});
 assert.equal(d.querySelector('.jemeh-account').dataset.accountView,'profile');assert.ok(d.querySelector('.customer-mobile-back[href="/account"]'));assert.ok(d.querySelector('#customer-profile-form'));assert.ok(d.querySelector('#customer-password-form'));assert.equal(d.querySelector('#customer-profile-form input[name=phone]').readOnly,true);
});
