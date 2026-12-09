const test=require('node:test');
const assert=require('node:assert/strict');
const fs=require('node:fs');
const path=require('node:path');
let JSDOM;
try{({JSDOM}=require('jsdom'));}catch(_){try{({JSDOM}=require(path.resolve(__dirname,'../../../../../manager/web/node_modules/jsdom')));}catch(_){}}
const domTest=(name,fn)=>test(name,{skip:!JSDOM&&'jsdom is required for browser interaction tests'},fn);
const source=name=>fs.readFileSync(path.join(__dirname,'../assets/'+name),'utf8');
const sample=()=>({id:'p1',slug:'shirt',name:'پیراهن نمونه',brand:null,category:'پوشاک',image:'/assets/images/category-1.png',images:['/assets/images/category-1.png','/assets/images/category-2.png','/assets/images/category-3.png'],variants:[{id:'v1',name:'مشکی M',colorName:'مشکی',color:'#000000',size:'M',price:1000000,stock:3},{id:'v2',name:'قرمز L',colorName:'قرمز',color:'#ff0000',size:'L',price:1200000,stock:2}]});
async function until(check){const end=Date.now()+2000;while(Date.now()<end){if(check())return;await new Promise(resolve=>setTimeout(resolve,5));}assert.ok(check(),'expected UI state did not appear');}
async function fixture(t,{route='/shop',product=sample(),answer,navigation=false,facets={brands:['برند یک','برند دو']},user={id:'buyer',phone:'+989120000003'}}={}){
 const page=new JSDOM('<!doctype html><html lang="fa" dir="rtl"><body><div id="site-header"></div><main id="app"></main><footer id="site-footer"></footer><div id="modal-root"></div><div id="toast"></div></body></html>',{url:'http://test.localhost'+route,runScripts:'outside-only',pretendToBeVisual:true});
 t.after(async()=>{await new Promise(resolve=>setTimeout(resolve,10));page.window.close();});const {window}=page,requests=[];
 window.matchMedia=()=>({matches:false,addEventListener(){},removeEventListener(){}});window.HTMLElement.prototype.scrollIntoView=function(){};
 window.fetch=async(raw,options={})=>{
  const url=new URL(raw,window.location.origin);requests.push({url,options});let result=answer&&await answer(url,options);
  if(result===undefined){
   if(url.pathname==='/api/storefront')result={settings:{name:'فروشگاه',modules:{}},collections:[],taxonomy:{categories:[{name:'پوشاک',active:true}],brands:facets.brands.map(name=>({name,active:true}))}};
   else if(url.pathname==='/api/session')result={user,csrf:'csrf'};
   else if(url.pathname==='/api/catalog')result={products:[product],total:1,facets};
   else if(url.pathname==='/api/products/shirt')result=product;
   else if(url.pathname==='/api/products/shirt/reviews')result=[];
   else if(url.pathname==='/api/reviews')result={};
   else throw new Error('Unexpected request '+url.pathname);
  }
  return {ok:result?.ok!==false,status:result?.status||200,json:async()=>result?.body??result};
 };
 if(navigation)window.eval(source('navigation.js'));
 window.eval(source('controls.js'));window.eval(source('variants.js'));window.eval(source('storefront.js'));
 await until(()=>window.document.querySelector('#catalog-products .product-card,.product-layout,#product-retry'));
 return{page,window,document:window.document,requests};
}
function type(window,input,value){input.value=value;input.dispatchEvent(new window.Event('input',{bubbles:true}));}
function click(element){assert.ok(element,'expected control');element.click();}
function submit(window,form){form.dispatchEvent(new window.Event('submit',{bubbles:true,cancelable:true}));}
function pointer(window,target,type,x,y,id=1){const event=new window.Event(type,{bubbles:true,cancelable:true});for(const[key,value]of Object.entries({clientX:x,clientY:y,pointerId:id,button:0}))Object.defineProperty(event,key,{value});target.dispatchEvent(event);}
function touch(window,target,type,x,y=100,additional=[]){const item={identifier:3,clientX:x,clientY:y},event=new window.TouchEvent(type,{bubbles:true,cancelable:true,touches:type==='touchend'||type==='touchcancel'?[]:[item,...additional],changedTouches:[item]});target.dispatchEvent(event);return event;}

domTest('sold-out catalog cards replace price and discounts with a clear state while details and wishlist remain usable',async t=>{
 const product=sample();product.variants.forEach(v=>{v.stock=0;v.oldPrice=v.price*2;});
 const f=await fixture(t,{product,user:{},answer:url=>url.pathname==='/api/storefront'?{settings:{name:'فروشگاه',modules:{discounts:true,wishlist:true}},collections:[],taxonomy:{categories:[],brands:[]}}:undefined});
 const card=f.document.querySelector('#catalog-products .product-card');assert.ok(card.classList.contains('is-unavailable'));
 assert.equal(card.querySelector('.card-stock-badge').textContent,'ناموجود');assert.match(card.querySelector('.product-photo').getAttribute('aria-label'),/ناموجود/);assert.match(card.querySelector('.product-stock-label').textContent,/ناموجود/);
 assert.equal(card.querySelector('.price,.discount-badge,del,.card-sizes,.alternate'),null);assert.equal(card.querySelector('.product-info').getAttribute('href'),'/products/shirt');
 const heart=card.querySelector('[data-wish]');assert.equal(heart.disabled,false);click(heart);assert.equal(heart.getAttribute('aria-pressed'),'true');assert.deepEqual(JSON.parse(f.window.localStorage.getItem('storefront:wishlist')),['p1']);
});

domTest('a sold-out first variant does not hide an available combination or show its old price',async t=>{
 const product=sample();product.variants[0].stock=0;product.variants[1].price=200000;
 const f=await fixture(t,{product}),card=f.document.querySelector('#catalog-products .product-card');
 assert.equal(card.classList.contains('is-unavailable'),false);assert.equal(card.querySelector('.card-stock-badge'),null);assert.match(card.querySelector('.price').textContent,/۲۰٬۰۰۰/);assert.equal(card.querySelector('.card-sizes').textContent,'L');
});

domTest('empty variants and inactive wishlist products never advertise availability or a zero price',async t=>{
 const f=await fixture(t);
 for(const product of [{...sample(),variants:[]},{...sample(),active:false}]){
  const host=f.document.createElement('div');host.innerHTML=f.window.Storefront.card(product);
  assert.ok(host.querySelector('.is-unavailable'));assert.equal(host.querySelector('.price'),null);assert.match(host.textContent,/ناموجود/);
 }
});

domTest('catalog sorting uses the shared custom select and requests the selected server ordering',async t=>{
 const f=await fixture(t);await until(()=>f.document.querySelector('#sort')?.dataset.uiMounted==='1');
 const select=f.document.querySelector('#sort'),wrapper=select.nextElementSibling;assert.equal(select.getAttribute('aria-hidden'),'true');
 click(wrapper.querySelector('.ui-select-trigger'));click(wrapper.querySelector('[data-value=cheap]'));
 await until(()=>f.requests.filter(r=>r.url.pathname==='/api/catalog').length===2);
 assert.equal(f.requests.at(-1).url.searchParams.get('sort'),'price-asc');assert.match(wrapper.textContent,/ارزان‌ترین/);
});

domTest('price filter validates localized ranges inline then applies tomans as rials',async t=>{
 const f=await fixture(t);click(f.document.querySelector('[data-filter=price]'));
 const form=f.document.querySelector('#catalog-filter-form');assert.ok(form);assert.equal(form.closest('.modal').getAttribute('aria-modal'),'true');
 type(f.window,form.elements.min,'۱۰۰');type(f.window,form.elements.max,'۹۰');submit(f.window,form);
 assert.match(f.document.querySelector('#filter-error').textContent,/بزرگ‌تر/);assert.equal(f.requests.filter(r=>r.url.pathname==='/api/catalog').length,1);
 type(f.window,form.elements.max,'۱۵۰');submit(f.window,form);
 await until(()=>f.requests.filter(r=>r.url.pathname==='/api/catalog').length===2);
 assert.equal(f.requests.at(-1).url.searchParams.get('min'),'1000');assert.equal(f.requests.at(-1).url.searchParams.get('max'),'1500');assert.equal(f.document.querySelector('.modal'),null);
});

domTest('filter dialog searches options and preserves selected canonical values',async t=>{
 const f=await fixture(t,{facets:{brands:['برند یک','برند دو','برند سه','برند چهار','برند پنج','برند شش','برند هفت','سوپردرای','برند نهم']}});
 click(f.document.querySelector('[data-filter=brand]'));const search=f.document.querySelector('#filter-search');type(f.window,search,'سوپردراي');
 const visible=Array.from(f.document.querySelectorAll('[data-filter-option]')).filter(item=>!item.hidden);assert.equal(visible.length,1);assert.match(visible[0].textContent,/سوپردرای/);
 click(visible[0].querySelector('input'));submit(f.window,f.document.querySelector('#catalog-filter-form'));
 await until(()=>f.requests.filter(r=>r.url.pathname==='/api/catalog').length===2);assert.equal(f.requests.at(-1).url.searchParams.get('brand'),'سوپردرای');
});

domTest('no-size products select an available color instead of the first sold-out variant',async t=>{
 const product=sample();product.variants=[{id:'empty',colorName:'مشکی',size:'',stock:0,price:100000},{id:'blue',colorName:'آبی',size:'',stock:3,price:200000}];
 const f=await fixture(t,{route:'/products/shirt',product});assert.equal(f.document.querySelector('#color-name').textContent,'آبی');assert.equal(f.document.querySelector('#add-to-cart').disabled,false);
 click(f.document.querySelector('#add-to-cart'));const lines=JSON.parse(f.window.localStorage.getItem('storefront:cart'));assert.equal(lines[0].variantId,'blue');assert.match(f.document.querySelector('.modal').textContent,/اضافه شد/);
});

domTest('changing color clears a stale size URL and requires a matching available size',async t=>{
 const f=await fixture(t,{route:'/products/shirt?size=M&color='+encodeURIComponent('مشکی')});click(f.document.querySelector('[data-color="قرمز"]'));
 assert.equal(new URL(f.window.location.href).searchParams.has('size'),false);assert.equal(f.document.querySelector('[data-size=M]').disabled,true);
 click(f.document.querySelector('#add-to-cart'));assert.equal(f.window.localStorage.getItem('storefront:cart'),null);assert.match(f.document.querySelector('#toast').textContent,/سایز/);
 click(f.document.querySelector('[data-size=L]'));click(f.document.querySelector('#add-to-cart'));assert.equal(JSON.parse(f.window.localStorage.getItem('storefront:cart'))[0].variantId,'v2');
});

domTest('product gallery drags with animation, ignores vertical scroll and suppresses drag-to-zoom',async t=>{
 const f=await fixture(t,{route:'/products/shirt'}),viewport=f.document.querySelector('.gallery-main'),track=viewport.querySelector('.product-gallery-track');
 pointer(f.window,viewport,'pointerdown',100,100);pointer(f.window,viewport,'pointermove',180,102);assert.match(track.style.transform,/80px/);pointer(f.window,viewport,'pointerup',210,102);
 assert.equal(viewport.dataset.galleryIndex,'1');assert.match(track.style.transition,/360ms/);assert.match(track.style.transform,/100%/);click(viewport);assert.equal(f.document.querySelector('.modal'),null);
 pointer(f.window,viewport,'pointerdown',100,100);pointer(f.window,viewport,'pointermove',103,210);pointer(f.window,viewport,'pointerup',103,210);assert.equal(viewport.dataset.galleryIndex,'1');
 viewport.dispatchEvent(new f.window.KeyboardEvent('keydown',{key:'ArrowLeft',bubbles:true,cancelable:true}));assert.equal(viewport.dataset.galleryIndex,'0');assert.equal(viewport.querySelector('.gallery-previous').disabled,true);
 click(viewport);assert.equal(f.document.querySelector('.gallery-zoom img').getAttribute('src'),'/assets/images/category-1.png');
});

domTest('product gallery accepts native touches despite compatibility pointer cancellation and retains later zoom taps',async t=>{
 const f=await fixture(t,{route:'/products/shirt'}),viewport=f.document.querySelector('.gallery-main'),image=viewport.querySelector('img'),track=viewport.querySelector('.product-gallery-track');
 pointer(f.window,image,'pointerdown',100,100);touch(f.window,image,'touchstart',100);pointer(f.window,image,'pointercancel',100,100);
 const move=touch(f.window,image,'touchmove',190,102);assert.ok(move instanceof f.window.TouchEvent);assert.equal(move.defaultPrevented,true);assert.match(track.style.transform,/90px/);
 touch(f.window,image,'touchend',190,102);pointer(f.window,image,'pointerup',190,102);assert.equal(viewport.dataset.galleryIndex,'1');click(viewport);assert.equal(f.document.querySelector('.gallery-zoom'),null);
 touch(f.window,image,'touchstart',100);touch(f.window,image,'touchend',100);click(viewport);assert.equal(f.document.querySelector('.gallery-zoom img').getAttribute('src'),'/assets/images/category-2.png');
});

domTest('product gallery preserves vertical touch scroll and pinch zoom and cancels interrupted touches',async t=>{
 const f=await fixture(t,{route:'/products/shirt'}),viewport=f.document.querySelector('.gallery-main'),image=viewport.querySelector('img');
 touch(f.window,image,'touchstart',100);const vertical=touch(f.window,image,'touchmove',104,210);assert.equal(vertical.defaultPrevented,false);touch(f.window,image,'touchend',104,210);assert.equal(viewport.dataset.galleryIndex,'0');
 touch(f.window,image,'touchstart',100);touch(f.window,image,'touchmove',190);const pinch=touch(f.window,image,'touchstart',190,100,[{identifier:4,clientX:240,clientY:100}]);assert.equal(pinch.defaultPrevented,false);touch(f.window,image,'touchend',190);assert.equal(viewport.dataset.galleryIndex,'0');
 touch(f.window,image,'touchstart',100);touch(f.window,image,'touchmove',190);touch(f.window,image,'touchcancel',190);assert.equal(viewport.dataset.galleryIndex,'0');
});

domTest('review failures offer retry while the product and custom rating control stay usable',async t=>{
 let failed=true;const f=await fixture(t,{route:'/products/shirt',answer:url=>url.pathname.endsWith('/reviews')?(failed?{ok:false,status:503,body:{error:'موقتاً در دسترس نیست'}}:[]):undefined});
 await until(()=>f.document.querySelector('#reviews-retry'));failed=false;click(f.document.querySelector('#reviews-retry'));await until(()=>f.document.querySelector('#published-reviews').textContent.includes('هنوز دیدگاهی'));
 click(f.document.querySelector('#write-review'));const form=f.document.querySelector('#review-form');assert.equal(form.elements.rating.dataset.uiMounted,'1');
 click(form.querySelector('.ui-select-trigger'));click(form.querySelector('[data-value="4"]'));assert.equal(form.elements.rating.value,'4');
 submit(f.window,form);assert.match(form.textContent,/این مورد را کامل کنید/);assert.equal(f.requests.some(r=>r.url.pathname==='/api/reviews'),false);
});

domTest('any signed-in user submits a moderated review, double submits send once, and confirmation stays visible',async t=>{
 let finish;const f=await fixture(t,{route:'/products/shirt',answer:url=>url.pathname==='/api/reviews'?new Promise(resolve=>finish=resolve):undefined});
 click(f.document.querySelector('#write-review'));const form=f.document.querySelector('#review-form');
 assert.doesNotMatch(form.closest('.modal').textContent,/برای خرید تأییدشده/);
 type(f.window,form.elements.title,'نظر من');type(f.window,form.elements.body,'تجربهٔ من از محصول');
 submit(f.window,form);submit(f.window,form);assert.equal(form.getAttribute('aria-busy'),'true');
 assert.equal(f.requests.filter(r=>r.url.pathname==='/api/reviews').length,1);
 const req=f.requests.find(r=>r.url.pathname==='/api/reviews');assert.equal(req.options.headers['X-CSRF-Token'],'csrf');assert.deepEqual(JSON.parse(req.options.body),{productId:'p1',rating:5,title:'نظر من',body:'تجربهٔ من از محصول'});
 finish({});await until(()=>f.document.querySelector('#review-submitted'));assert.match(f.document.querySelector('#review-submitted').textContent,/منتظر بررسی/);assert.equal(f.document.querySelector('.modal'),null);
});

domTest('expired review sessions keep the draft and offer login without a scary access error',async t=>{
 const f=await fixture(t,{route:'/products/shirt',answer:url=>url.pathname==='/api/reviews'?{ok:false,status:401,body:{error:'دسترسی ندارید'}}:undefined});
 click(f.document.querySelector('#write-review'));const form=f.document.querySelector('#review-form');type(f.window,form.elements.title,'پیش‌نویس');type(f.window,form.elements.body,'متن حفظ‌شده');submit(f.window,form);
 await until(()=>!f.document.querySelector('#review-login').hidden);assert.equal(form.elements.body.value,'متن حفظ‌شده');assert.doesNotMatch(form.querySelector('.form-error').textContent,/دسترسی/);assert.equal(form.querySelector('[type=submit]').disabled,false);
 f.window.Storefront.closeModal();click(f.document.querySelector('#write-review'));assert.equal(f.document.querySelector('#review-form').elements.body.value,'متن حفظ‌شده');
});

domTest('published buyer badges are server-owned, author and review text are escaped',async t=>{
 const f=await fixture(t,{route:'/products/shirt',answer:url=>url.pathname.endsWith('/reviews')?[{rating:5,title:'عالی',body:'<script>evil</script>',author:'<img src=x onerror=evil>',verifiedPurchase:true},{rating:4,title:'نظر',body:'متن',author:'بازدیدکننده',verifiedPurchase:false}]:undefined});
 await until(()=>f.document.querySelectorAll('.product-review').length===2);assert.equal(f.document.querySelectorAll('.review-buyer').length,1);assert.match(f.document.querySelector('.review-buyer').textContent,/خریدار محصول/);assert.equal(f.document.querySelector('#published-reviews script,#published-reviews img'),null);
});

domTest('slow recommendations and reviews do not block product controls or completion of SPA navigation',async t=>{
 const pending=[];const f=await fixture(t,{route:'/products/shirt',navigation:true,answer:url=>url.pathname==='/api/catalog'||url.pathname.endsWith('/reviews')?new Promise(resolve=>pending.push(resolve)):undefined});
 await until(()=>pending.length===2);assert.ok(f.document.querySelector('#add-to-cart'));click(f.document.querySelector('#write-review'));assert.ok(f.document.querySelector('#review-form'));assert.equal(f.window.StoreNavigation.pending,false);
 pending.forEach(resolve=>resolve([]));
});

domTest('temporary product errors expose retry rather than claiming the product is missing',async t=>{
 let failed=true;const f=await fixture(t,{route:'/products/shirt',answer:url=>url.pathname==='/api/products/shirt'&&failed?{ok:false,status:503,body:{error:'ارتباط موقتاً قطع شد'}}:undefined});
 assert.match(f.document.querySelector('#app').textContent,/دریافت محصول انجام نشد/);assert.doesNotMatch(f.document.querySelector('#app').textContent,/محصول پیدا نشد/);failed=false;click(f.document.querySelector('#product-retry'));await until(()=>f.document.querySelector('.product-layout'));
});

domTest('numbered product designs display distinct selectable labels instead of identical placeholder swatches',async t=>{
 const product=sample();product.variants=[{id:'design-1',colorName:'1',color:'#eeeeee',size:'',stock:4,price:100000},{id:'design-2',colorName:'2',color:'#eeeeee',size:'',stock:3,price:120000}];
 const f=await fixture(t,{route:'/products/shirt',product});assert.equal(f.document.querySelector('#variant-color-label').textContent,'طرح');
 const second=f.document.querySelector('[data-color="2"]');assert.equal(second.textContent.trim(),'2');assert.equal(second.querySelector('[style]'),null);assert.equal(second.getAttribute('aria-label'),'طرح 2');click(second);
 assert.equal(f.document.querySelector('[data-color="2"]').getAttribute('aria-pressed'),'true');click(f.document.querySelector('#add-to-cart'));assert.equal(JSON.parse(f.window.localStorage.getItem('storefront:cart'))[0].variantId,'design-2');
});

domTest('dynamic product attributes require a complete valid combination and put its own ID and price in the cart',async t=>{
 const product=sample();product.attributes=[{id:'design',name:'طرح',options:[{id:'rose',value:'گل'},{id:'sea',value:'دریا'}]},{id:'material',name:'جنس',options:[{id:'wood',value:'چوب'},{id:'metal',value:'فلز'}]},{id:'model',name:'مدل',options:[{id:'modern',value:'مدرن'}]}];product.variants=[{id:'rose-wood',name:'طرح: گل / جنس: چوب / مدل: مدرن',price:400000,stock:3,attributes:{design:'rose',material:'wood',model:'modern'}},{id:'rose-metal',name:'طرح: گل / جنس: فلز / مدل: مدرن',price:700000,stock:1,attributes:{design:'rose',material:'metal',model:'modern'}},{id:'sea-metal',name:'طرح: دریا / جنس: فلز / مدل: مدرن',price:800000,stock:0,attributes:{design:'sea',material:'metal',model:'modern'}}];
 const f=await fixture(t,{route:'/products/shirt',product}),doc=f.document;await until(()=>doc.querySelectorAll('.product-attribute').length===3);assert.equal(doc.querySelector('#variant-sizes'),null);assert.equal(doc.querySelector('#add-to-cart').disabled,true);assert.equal(doc.querySelector('[data-option-id=sea]').disabled,true);
 click(doc.querySelector('[data-option-id=rose]'));assert.equal(doc.querySelector('#add-to-cart').disabled,true);click(doc.querySelector('[data-option-id=metal]'));assert.equal(doc.querySelector('#add-to-cart').disabled,false);assert.match(doc.querySelector('#detail-price').textContent,/۷۰٬۰۰۰/);click(doc.querySelector('#add-to-cart'));assert.equal(JSON.parse(f.window.localStorage.getItem('storefront:cart'))[0].variantId,'rose-metal');assert.match(doc.querySelector('.modal').textContent,/فلز/);assert.match(doc.querySelector('.modal').textContent,/۷۰٬۰۰۰/);
});
domTest('sparse combinations recover by clearing conflicting choices and a deep link selects the exact combination',async t=>{
 const product=sample();product.attributes=[{id:'design',name:'طرح',options:[{id:'a',value:'طرح اول'},{id:'b',value:'طرح دوم'}]},{id:'material',name:'جنس',options:[{id:'x',value:'چوب'},{id:'y',value:'فلز'}]}];product.variants=[{id:'ax',name:'اول چوب',price:400000,stock:3,attributes:{design:'a',material:'x'}},{id:'by',name:'دوم فلز',price:700000,stock:1,attributes:{design:'b',material:'y'}}];const f=await fixture(t,{route:'/products/shirt?variant=ax',product}),doc=f.document;await until(()=>doc.querySelector('[data-option-id=a]')?.getAttribute('aria-pressed')==='true');assert.equal(doc.querySelector('#add-to-cart').disabled,false);click(doc.querySelector('[data-option-id=b]'));assert.equal(doc.querySelector('#add-to-cart').disabled,true);assert.equal(doc.querySelector('[data-option-id=x]').getAttribute('aria-pressed'),'false');click(doc.querySelector('[data-option-id=y]'));assert.equal(doc.querySelector('#add-to-cart').disabled,false);assert.equal(new URL(f.window.location.href).searchParams.get('variant'),'by');
});

domTest('a size-only legacy product omits the color heading, default color and color prompt',async t=>{
 const product=sample();product.variants=[{id:'m',name:'M',size:'M',price:100000,stock:2},{id:'l',name:'L',size:'L',price:200000,stock:1}];const f=await fixture(t,{route:'/products/shirt',product}),doc=f.document;
 await until(()=>doc.querySelector('#variant-sizes'));assert.equal(doc.querySelector('#variant-colors'),null);assert.equal(doc.querySelector('#color-name'),null);assert.equal(doc.querySelector('#variant-color-label'),null);assert.doesNotMatch(doc.querySelector('.product-detail').textContent,/رنگ|پیش‌فرض|بدون انتخاب/);click(doc.querySelector('[data-size=M]'));assert.equal(doc.querySelector('#add-to-cart').disabled,false);assert.match(doc.querySelector('#detail-price').textContent,/۱۰٬۰۰۰/);
});
domTest('a color-only legacy product omits size controls and a product with no attributes has no invented selections',async t=>{
 const color=sample();color.variants=[{id:'blue',name:'آبی',colorName:'آبی',price:100000,stock:2}];const f=await fixture(t,{route:'/products/shirt',product:color});await until(()=>f.document.querySelector('#variant-colors'));assert.equal(f.document.querySelector('#variant-sizes'),null);assert.equal(f.document.querySelector('#size-guide'),null);assert.doesNotMatch(f.document.querySelector('.product-detail').textContent,/سایز/);
 const simple=sample();simple.variants=[{id:'simple',name:'پیش‌فرض',colorName:'پیش‌فرض',size:'پیش‌فرض',price:100000,stock:2}];const g=await fixture(t,{route:'/products/shirt',product:simple});await until(()=>g.document.querySelector('#add-to-cart'));assert.equal(g.document.querySelector('#variant-colors'),null);assert.equal(g.document.querySelector('#variant-sizes'),null);assert.doesNotMatch(g.document.querySelector('.product-detail').textContent,/رنگ|سایز|پیش‌فرض/);assert.equal(g.document.querySelector('#add-to-cart').disabled,false);
});
domTest('dynamic products display their defined attributes including a single-option attribute and omit absent color',async t=>{
 const product=sample();product.attributes=[{id:'dimension',name:'اندازه',options:[{id:'small',value:'کوچک'},{id:'large',value:'بزرگ'}]},{id:'material',name:'جنس',options:[{id:'wood',value:'چوب'}]}];product.variants=[{id:'small-wood',name:'کوچک / چوب',price:100000,stock:2,attributes:{dimension:'small',material:'wood'}},{id:'large-wood',name:'بزرگ / چوب',price:200000,stock:1,attributes:{dimension:'large',material:'wood'}}];const f=await fixture(t,{route:'/products/shirt',product}),doc=f.document;await until(()=>doc.querySelectorAll('.product-attribute').length===2);assert.equal(doc.querySelector('#variant-colors'),null);assert.doesNotMatch(doc.querySelector('.product-detail').textContent,/رنگ|پیش‌فرض/);assert.match(doc.querySelector('[data-attribute-id=material]').textContent,/چوب/);click(doc.querySelector('[data-option-id=large]'));assert.equal(doc.querySelector('#add-to-cart').disabled,false);assert.match(doc.querySelector('#detail-price').textContent,/۲۰٬۰۰۰/);
});


domTest('product tabs switch in place without routing, scrolling or resetting the selected product',async t=>{
 const f=await fixture(t,{route:'/products/shirt?size=M&color='+encodeURIComponent('مشکی'),navigation:true}),doc=f.document,w=f.window;
 await until(()=>doc.querySelector('#published-reviews').textContent.includes('هنوز دیدگاهی'));
 const layout=doc.querySelector('.product-layout'),gallery=doc.querySelector('.gallery-main');
 click(doc.querySelector('[data-gallery="1"]'));
 const beforeURL=w.location.href,beforeRequests=f.requests.length,beforeHistory=w.history.length,scrolls=[];
 w.scrollTo=(...args)=>scrolls.push(args);w.HTMLElement.prototype.scrollIntoView=function(){scrolls.push(this);};
 const tabs=[...doc.querySelectorAll('.product-tabs [role=tab]')];assert.equal(tabs.length,4);
 for(const tab of [tabs[1],tabs[2],tabs[3],tabs[0]]){
  click(tab);await Promise.resolve();
  assert.equal(tab.getAttribute('aria-selected'),'true');
  assert.equal(doc.querySelectorAll('[role=tabpanel]:not([hidden])').length,1);
  assert.equal(doc.querySelector('[role=tabpanel]:not([hidden])').id,tab.getAttribute('aria-controls'));
  assert.equal(doc.querySelector('.product-layout'),layout);assert.equal(gallery.dataset.galleryIndex,'1');
  assert.equal(doc.querySelector('[data-size=M]').getAttribute('aria-pressed'),'true');
  assert.equal(doc.querySelector('#add-to-cart').disabled,false);
 }
 assert.equal(w.location.href,beforeURL);assert.equal(w.history.length,beforeHistory);assert.equal(f.requests.length,beforeRequests);assert.equal(scrolls.length,0);assert.equal(doc.querySelector('#route-progress'),null);
});

domTest('product tabs support RTL keyboard navigation with one selected and focusable tab',async t=>{
 const f=await fixture(t,{route:'/products/shirt'}),doc=f.document;
 const tabs=[...doc.querySelectorAll('.product-tabs [role=tab]')];assert.equal(tabs.length,4);
 const press=key=>doc.activeElement.dispatchEvent(new f.window.KeyboardEvent('keydown',{key,bubbles:true,cancelable:true}));
 tabs[0].focus();press('ArrowLeft');assert.equal(doc.activeElement,tabs[1]);assert.equal(tabs[1].getAttribute('aria-selected'),'true');
 press('End');assert.equal(doc.activeElement,tabs[3]);press('ArrowLeft');assert.equal(doc.activeElement,tabs[0]);
 press('ArrowRight');assert.equal(doc.activeElement,tabs[3]);press('Home');assert.equal(doc.activeElement,tabs[0]);
 assert.equal(tabs.filter(tab=>tab.tabIndex===0).length,1);assert.equal(doc.querySelectorAll('[role=tabpanel]:not([hidden])').length,1);
});

domTest('direct product section links select the requested tab without changing the URL',async t=>{
 const f=await fixture(t,{route:'/products/shirt#reviews'}),doc=f.document;
 assert.equal(doc.querySelector('[role=tab][aria-selected=true]')?.getAttribute('aria-controls'),'reviews');
 assert.equal(doc.querySelector('#reviews').hidden,false);assert.equal(doc.querySelector('#specifications').hidden,true);assert.equal(f.window.location.hash,'#reviews');
});
