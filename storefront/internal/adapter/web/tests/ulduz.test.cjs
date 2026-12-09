const test=require('node:test'),assert=require('node:assert/strict'),fs=require('node:fs'),path=require('node:path');
const {JSDOM}=require(path.resolve(__dirname,'../../../../../manager/web/node_modules/jsdom'));
const source=fs.readFileSync(path.join(__dirname,'../assets/ulduz.js'),'utf8');
function fixture(t,{reduced=false}={}){
 const dom=new JSDOM('<html data-storefront-template="ulduz-gallery"><body><main id="app"></main></body></html>',{url:'http://ulduz.localhost',runScripts:'outside-only',pretendToBeVisual:true});
 t.after(()=>dom.window.close());const w=dom.window,motion=new w.EventTarget(),observers=[];motion.matches=reduced;w.matchMedia=()=>motion;
 w.IntersectionObserver=class{constructor(callback){this.callback=callback;this.elements=[];observers.push(this)}observe(el){this.elements.push(el)}unobserve(){}disconnect(){this.disconnected=true}};
 w.eval(source);return {w,d:w.document,ui:w.StoreUlduz,motion,observers};
}
const links=active=>[['/','home','خانه',active===0],['/categories','grid','دسته‌بندی‌ها',active===1],['/order','bag','سبد خرید',active===2],['/account','user','پروفایل',active===3]];
async function home(ui,d,{collections=true,items=true}={}){
 const products=items?Array.from({length:12},(_,i)=>({id:'p'+i,name:'لباس '+i,slug:'p-'+i,image:'/assets/p.jpg'})):[];
 const calls={hero:0,cards:0};
 await ui.home({state:{settings:{modules:{collections}},taxonomy:{categories:[{name:'تیشرت',active:true},{name:'مخفی',active:false}]},collections:[{name:'کالکشن',slug:'daily',image:'/assets/c.jpg',description:'روزمره'}]},homeCatalog:{newest:{products},popular:{products}},esc:String,image:String,icon:()=>'<svg class="icon"></svg>',card:p=>`<article class="product-card"><a class="product-photo" href="/products/${p.slug}"><img src="${p.image}" loading="lazy"></a><span>${p.name}</span></article>`,categoryURL:name=>'/shop?category='+encodeURIComponent(name),categoryArt:()=>'<img src="/assets/cat.jpg">',heroMarkup:()=>'<div class="hero-slider"></div>',mountHero:()=>calls.hero++,bindCards:()=>calls.cards++});return calls;
}
test('Ulduz starts with eight shoppable products before campaign and collection artwork',async t=>{
 const {ui,d}=fixture(t),calls=await home(ui,d),lead=d.querySelector('.ulduz-lead'),promo=d.querySelector('.ulduz-promo');
 assert.equal(lead.querySelectorAll('.product-card').length,8);
 assert.ok(lead.compareDocumentPosition(promo)&4);
 assert.ok(lead.compareDocumentPosition(d.querySelector('.ulduz-edits'))&4);
 assert.equal(d.querySelectorAll('.ulduz-category-chips a').length,2);
 assert.equal(calls.hero,1);assert.equal(calls.cards,1);
});
test('Ulduz omits collection actions when disabled and keeps the empty catalog usable',async t=>{
 const {ui,d}=fixture(t);await home(ui,d,{collections:false,items:false});
 assert.equal(d.querySelector('.ulduz-edits'),null);assert.equal(d.querySelector('a[href="/collections/all"]'),null);
 assert.ok(d.querySelector('.ulduz-lead .empty a[href="/shop"]'));
});
test('Ulduz navigation preserves focus and one moving indicator across route and cart updates',t=>{
 const {ui,d}=fixture(t);ui.bottomNav(links(0));const nav=d.querySelector('.ulduz-bottom-nav'),indicator=nav.querySelector('.ulduz-nav-track i');
 nav.querySelectorAll('a')[2].focus();ui.bottomNav(links(2),{count:3});
 assert.equal(d.querySelector('.ulduz-bottom-nav'),nav);assert.equal(nav.querySelector('.ulduz-nav-track i'),indicator);
 assert.equal(d.activeElement,nav.querySelectorAll('a')[2]);assert.equal(nav.style.getPropertyValue('--ulduz-nav-index'),'2');
 assert.equal(nav.querySelectorAll('[aria-current="page"]').length,1);assert.equal(nav.querySelector('[aria-current="page"]').getAttribute('href'),'/order');
 assert.equal(nav.querySelector('.ulduz-nav-count').textContent,'۳');assert.equal(nav.querySelector('.ulduz-nav-count').hidden,false);
 ui.bottomNav(links(3));assert.equal(nav.querySelector('.ulduz-nav-count').hidden,true);
});
test('Ulduz reveal only enhances sections after the immediately visible lead grid and disposes observers',async t=>{
 const {ui,d,observers}=fixture(t);await home(ui,d);ui.mount();
 assert.equal(d.documentElement.hasAttribute('data-ulduz-motion'),true);assert.equal(observers.length,1);
 assert.equal(d.querySelector('.ulduz-lead .product-card').classList.contains('ulduz-reveal-ready'),false);
 assert.ok(observers[0].elements.includes(d.querySelector('.ulduz-promo')));ui.dispose();
 assert.equal(observers[0].disconnected,true);assert.equal(d.documentElement.hasAttribute('data-ulduz-motion'),false);
});
test('Ulduz respects reduced motion and does not mount public decorations in management pages',async t=>{
 const {ui,d,observers}=fixture(t,{reduced:true});await home(ui,d);ui.mount();assert.equal(observers.length,0);assert.equal(d.documentElement.hasAttribute('data-ulduz-motion'),false);
 d.body.classList.add('panel-mode');ui.bottomNav(links(0));assert.equal(d.querySelector('.ulduz-bottom-nav'),null);
});
