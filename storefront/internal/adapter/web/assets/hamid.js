/* Diamond Atelier: original presentation with shared authoritative commerce. */
(() => {
 'use strict';
 const active=()=>document.documentElement.getAttribute('data-storefront-template')==='hamid-diamond'&&!document.body.classList.contains('panel-mode');
 const paths={
  home:'<path d="M5 3h14l4 8-11 12L1 11 5 3Z" fill="currentColor" opacity=".12"/><path d="M5 3h14l4 8-11 12L1 11 5 3ZM1 11h22M5 3l3 8 4 12 4-12 3-8M8 11l4-8 4 8"/>',
  grid:'<path d="m12 10 9.5 6v2h-19v-2l9.5-6Z" fill="currentColor" opacity=".16"/><path d="M9.5 6a2.5 2.5 0 1 1 4 2L12 9v1l9.5 6v2h-19v-2L12 10"/>',
  layers:'<path d="m4 6 13-3 4 15-13 3L4 6Z" fill="currentColor" opacity=".15"/><path d="m4 6 13-3 4 15-13 3L4 6ZM2 5v16h12M8 9l7-2M9 12l7-2"/>',
  bag:'<path d="M5.5 8.5h13l1.1 11a1.4 1.4 0 0 1-1.4 1.5H5.8a1.4 1.4 0 0 1-1.4-1.5l1.1-11Z" stroke-linejoin="round"/><path d="M8.5 9V6a3.5 3.5 0 0 1 7 0v3" stroke-linecap="round"/>',
  'cart-empty':'<path d="M5.3 6.5H22l-2.1 7a1.5 1.5 0 0 1-1.4 1.1H7.3Z" fill="currentColor" opacity=".06" stroke="none"/><g stroke-linecap="round" stroke-linejoin="round"><path d="M1.5 3h2.8l3.2 13.2a1.5 1.5 0 0 0 1.5 1.2h10.5M5.3 6.5H22l-2.1 7a1.5 1.5 0 0 1-1.4 1.1H7.3M10 9l.6 3M16.8 9l-.6 3"/><circle cx="9.5" cy="21" r="1.3"/><circle cx="18.5" cy="21" r="1.3"/></g>',
  user:'<path d="M7 2h10l4 5v15H3V7l4-5Z" fill="currentColor" opacity=".12"/><path d="M7 2h10l4 5v15H3V7l4-5Z"/><circle cx="12" cy="9" r="2.6"/><path d="m7 18 1.5-3h7L17 18"/>',
  heart:'<path d="M3 5h5l4 4 4-4h5v7l-9 10-9-10V5Z" fill="currentColor" opacity=".1"/><path d="M3 5h5l4 4 4-4h5v7l-9 10-9-10V5Zm0 7h18M8 5l4 17 4-17"/>',
  search:'<path d="M7 3h7l4 4v7l-4 4H7l-4-4V7l4-4Z"/><path d="m16.5 16.5 5 5"/>',
  menu:'<path d="M3 5h18M3 12h13M3 19h18"/><path d="m19 10 3 2-3 2"/>',
  chevron:'<path d="m16 4-9 8 9 8M7 12h14"/>',
  close:'<path d="m5 5 14 14M19 5 5 19"/>',
  check:'<path d="m3 12 6 7L21 5"/><path d="M3 4v3M3 21h3"/>',
  box:'<path d="m12 2 9 5v10l-9 5-9-5V7l9-5Z" fill="currentColor" opacity=".1"/><path d="m12 2 9 5v10l-9 5-9-5V7l9-5ZM3 7l9 5 9-5M12 12v10M7 5l9 5"/>',
  pin:'<path d="M6 3h12l3 6-9 13L3 9l3-6Z"/><circle cx="12" cy="9" r="2.5"/>',
  shield:'<path d="m12 2 9 4v8l-9 8-9-8V6l9-4Z" fill="currentColor" opacity=".1"/><path d="m12 2 9 4v8l-9 8-9-8V6l9-4Zm-5 9 4 4 6-7"/>',
  truck:'<path d="M2 5h12v12H2V5Zm12 4h4l4 5v3h-8M17 9v5h5"/><path d="M6 17v4h3v-4M17 17v4h3v-4"/>',
  return:'<path d="M4 9h11l5 5v7H8l-4-4V9Zm0 0 5-5M4 9l5 5"/>',
  chat:'<path d="M3 3h14l4 4v11H8l-5 4V3Z" fill="currentColor" opacity=".1"/><path d="M3 3h14l4 4v11H8l-5 4V3ZM7 8h10M7 12h6"/>',
  info:'<path d="M7 2h10l5 5v10l-5 5H7l-5-5V7l5-5Z"/><path d="M12 10v7M12 6v1"/>'
 };
 function icon(name){return paths[name]?`<svg class="icon hd-icon" data-hd-glyph="${name}" viewBox="0 0 24 24" aria-hidden="true">${paths[name]}</svg>`:'';}
 function brand({settings,esc,image}){
  const custom=settings.logo&&settings.logo!=='/assets/hamid-logo.svg';
  return `<a class="brand hd-brand" href="/" aria-label="${esc(settings.name)}">${custom?`<img src="${image(settings.logo)}" alt="${esc(settings.name)}">`:`<span class="hd-wordmark"><b lang="en" dir="ltr">HAMID <span>DIAMOND</span></b><small>${esc(settings.name)}</small></span><span class="hd-brand-gem">${icon('home')}</span>`}</a>`;
 }
 function bottomNav(links,{count=0,route=location.pathname}={}){
  if(!active())return;
  const selected=href=>!!links.find(link=>link[0]===href)?.[3];
  const collection=route.startsWith('/collections/');
  const items=[['/shop','grid','بوتیک',selected('/categories')&&!collection],['/collections/all','layers','کلکسیون‌ها',collection],['/','home','دیاموند',selected('/')],['/order','bag','سبد من',selected('/order')],['/account','user','حساب',selected('/account')]];
  let nav=document.querySelector('.bottom-nav');
  if(!nav?.classList.contains('hd-atelier-dock')){
   nav?.remove();nav=document.createElement('nav');nav.className='bottom-nav hd-bottom-nav hd-atelier-dock';nav.setAttribute('aria-label','منوی موبایل');
   nav.innerHTML=items.map(([href,name,label])=>`<a href="${href}" class="${name==='home'?'hd-signature-link':''}" aria-label="${name==='home'?'خانه حمید دیاموند':label}"><span class="hd-nav-icon">${icon(name)}${name==='bag'?'<b class="hd-nav-count" hidden></b>':''}</span><span class="hd-nav-label">${label}</span></a>`).join('');document.body.append(nav);
  }
  [...nav.querySelectorAll('a')].forEach((link,i)=>{link.classList.toggle('active',items[i][3]);if(items[i][3])link.setAttribute('aria-current','page');else link.removeAttribute('aria-current');});
  const badge=nav.querySelector('.hd-nav-count');badge.hidden=!count;badge.textContent=count>99?'۹۹+':new Intl.NumberFormat('fa-IR').format(count);
 }
 let menuInertNodes=[],menuEvents;
 function menuState(open,{mobile=false}={}){
  menuInertNodes.forEach(node=>{node.inert=false});menuInertNodes=[];
  const host=document.querySelector('#mega-menu');if(!host?.classList.contains('hd-mobile-drawer'))return;
  host.inert=!open;
  if(!open||!mobile)return;
  let branch=host;
  while(branch&&branch!==document.body){
   for(const node of branch.parentElement.children){if(node!==branch&&!node.inert&&!node.classList.contains('hd-menu-backdrop')){node.inert=true;menuInertNodes.push(node);}}
   branch=branch.parentElement;
  }
 }
 function menu({state,esc,categoryURL,close}){
  menuState(false);menuEvents?.abort();menuEvents=new AbortController();
  const host=document.querySelector('#mega-menu');if(!host||!active())return;
  host.classList.add('hd-mobile-drawer');
  document.querySelector('.hd-menu-backdrop')?.remove();
  const backdrop=document.createElement('div');backdrop.className='hd-menu-backdrop';backdrop.setAttribute('aria-hidden','true');document.body.append(backdrop);
  const categories=(state.taxonomy?.categories||[]).filter(c=>c.active!==false).sort((a,b)=>(a.position||0)-(b.position||0));
  const count=c=>typeof c.productCount==='number'?`<small>${new Intl.NumberFormat('fa-IR').format(c.productCount)} محصول</small>`:'';
  const rows=(parent=null,seen=new Set())=>categories.filter(c=>(c.parentId||null)===parent&&!seen.has(c.id)).map(c=>{
   const visited=new Set([...seen,c.id]),children=categories.some(child=>child.parentId===c.id&&!visited.has(child.id));
   const label=esc(c.name.replace(/ زنانه$/,'')),link=categoryURL(c.name);
   return children?`<details class="hd-menu-group"><summary><span>${label}</span>${icon('chevron')}</summary><div><a class="hd-menu-category hd-menu-parent" href="${link}">همه ${label}</a>${rows(c.id,visited)}</div></details>`:`<a class="hd-menu-category" href="${link}" aria-label="${esc(c.name)}"><span>${label}${count(c)}</span>${icon('chevron')}</a>`;
  }).join('');
  const panel=document.createElement('div');panel.className='hd-mobile-menu';
  panel.innerHTML=`<header class="hd-menu-header"><div><small lang="en" dir="ltr">HAMID DIAMOND</small><h2>بوتیک زنانه</h2></div></header><div class="hd-menu-scroll"><a class="hd-menu-all" href="/shop">تمام انتخاب‌ها<span aria-hidden="true">+</span></a><h3 class="hd-menu-caption">دسته‌بندی لباس‌ها</h3><nav class="hd-menu-categories" aria-label="دسته‌بندی لباس‌ها">${rows()||'<a class="hd-menu-category" href="/shop">دیدن همه محصولات</a>'}</nav><div class="hd-menu-shortcuts"><a href="/shop?sort=new">تازه رسیده‌ها</a>${state.settings.modules.collections?'<a href="/collections/all">کلکسیون‌های بوتیک</a>':''}<a href="/brands">برندها</a></div></div><footer class="hd-menu-footer"><a href="/account">حساب کاربری ${icon('user')}</a><a href="/pages/contact">ارتباط با بوتیک</a></footer>`;
  const closeButton=host.querySelector('.mega-close');if(closeButton){closeButton.setAttribute('aria-label','بستن منوی بوتیک');panel.querySelector('.hd-menu-header').append(closeButton);}
  host.append(panel);
  panel.addEventListener('click',event=>{if(event.target.closest('a[href]'))close()},{signal:menuEvents.signal});
  window.addEventListener('resize',()=>{if(host.isConnected&&innerWidth>767&&host.classList.contains('open'))close()},{signal:menuEvents.signal});
 }
 const displayName=name=>name.replace(/\s+(مدل|کد)\s+.+$/u,'').replace(/ زنانه/g,'').trim();
 function card({p,settings,wishlist,esc,image,money,num,productInStock,displayVariant}){
  const available=productInStock(p),variants=p.variants||[],v=available?displayVariant(p,variants.find(v=>v.stock>0)):{},off=v.oldPrice>v.price?Math.round((1-v.price/v.oldPrice)*100):0;
  const name=displayName(p.name);
  return `<article class="product-card hd-editorial-card${available?'':' is-unavailable'}"><a class="product-photo" href="/products/${esc(p.slug)}" aria-label="${esc(p.name)}${available?'':'، ناموجود'}"><img src="${image(p.image)}" alt="${esc(p.name)}" loading="lazy">${available&&p.images?.[1]?`<img class="alternate" src="${image(p.images[1])}" alt="" loading="lazy">`:''}${available&&settings.modules.discounts&&off?`<span class="discount-badge">${num(off)}٪</span>`:''}${!available?'<span class="card-stock-badge">ناموجود</span>':''}</a>${settings.modules.wishlist?`<button class="wishlist-button ${wishlist.includes(p.id)?'saved':''}" data-wish="${esc(p.id)}" aria-label="افزودن به علاقه‌مندی">${icon('heart')}</button>`:''}<a class="product-info" href="/products/${esc(p.slug)}"><span class="hd-card-brand">${esc(p.brand||settings.name)}</span><h3 class="product-name" title="${esc(p.name)}">${esc(name)}</h3><div class="price-row">${available?`<span class="price">${money(v.price)}<small class="currency">تومان</small></span>${v.oldPrice>v.price?`<del>${money(v.oldPrice)}</del>`:''}`:'<span class="product-stock-label">فعلاً ناموجود</span>'}</div></a></article>`;
 }
 async function home({state,queryCatalog,esc,image,card,categoryURL,bindCards,homeCatalog}){
  const newest=homeCatalog?.newest||await queryCatalog({limit:12,sort:'newest',available:true});
  const categories=(state.taxonomy?.categories||[]).filter(c=>c.active!==false&&!c.parentId).sort((a,b)=>(a.position||0)-(b.position||0));
  const products=newest.products||[],banners=(state.settings.banners||[]).filter(b=>b.active&&b.image);
  const main=banners[0]||{image:products[0]?.image,href:'/shop?sort=new',alt:'انتخاب تازه بوتیک'},inset=banners[1]||{image:products[1]?.image,href:'/shop',alt:'استایل روزمره'};
  const heading=(name,url,label='دیدن همه')=>`<div class="hd-heading"><h2>${name}</h2><a href="${url}">${label}<span aria-hidden="true">+</span></a></div>`;
  const renderCard=(p,i)=>i<2?card(p).replace('loading="lazy"','loading="eager"'):card(p);
  const collections=state.collections.filter(c=>c.slug!=='amazing').slice(0,3);
  document.querySelector('#app').innerHTML=`<div class="container hamid-home hd-atelier-home">
   <section class="hd-cover" aria-label="منتخب بوتیک حمید دیاموند"><div class="hd-cover-copy"><span class="hd-overline">بوتیک تخصصی پوشاک زنانه</span><h1>لباس،<br><em>به روایت تو.</em></h1><p>برای روزمره‌ای که شبیه هیچ‌کس نیست.</p><a class="hd-discover" href="/shop?sort=new">کشف تازه‌ها <span aria-hidden="true">+</span></a><small lang="en" dir="ltr">CURATED BY HAMID DIAMOND</small></div><div class="hd-cover-visual">${main.image?`<a class="hd-cover-main" href="${esc(main.href||'/shop')}"><picture>${main.mobileImage?`<source media="(max-width:767px)" srcset="${image(main.mobileImage)}">`:''}<img src="${image(main.image)}" alt="${esc(main.alt||'منتخب بوتیک')}" fetchpriority="high"></picture></a>`:''}${inset.image?`<a class="hd-cover-inset" href="${esc(inset.href||'/shop')}"><img src="${image(inset.image)}" alt="${esc(inset.alt||'استایل روزمره')}" loading="eager"><span lang="en" dir="ltr">THE EVERYDAY EDIT</span></a>`:''}<span class="hd-cover-seal" aria-hidden="true">${icon('home')}</span></div></section>
   <nav class="hd-category-chips" aria-label="دسته‌بندی سریع"><a href="/shop" class="selected">تمام انتخاب‌ها</a>${categories.map(c=>`<a href="${categoryURL(c.name)}">${esc(c.name.replace(/ زنانه$/,''))}</a>`).join('')}</nav>
   <section class="hd-newest">${heading('منتخبِ بوتیک','/shop?sort=new')}<div class="product-grid hd-lead-grid">${products.slice(0,4).map(renderCard).join('')}</div>${!products.length?'<div class="empty"><h2>انتخاب‌های تازه در راه‌اند</h2><a href="/shop">مشاهده بوتیک</a></div>':''}</section>
   ${state.settings.modules.collections&&collections.length?`<section class="hd-collections">${heading('از یک لباس، تا یک روایت','/collections/all','کلکسیون‌ها')}<div class="hd-lookbook">${collections.map((c,i)=>`<a class="hd-lookbook-tile hd-lookbook-${i}" href="/collections/${esc(c.slug)}"><img src="${image(c.image)}" alt="" loading="lazy"><span class="hd-lookbook-copy"><small lang="en">THE DIAMOND WARDROBE</small><h3>${esc(c.name)}</h3><span>${esc(c.description||'انتخاب‌های دیاموند')}</span></span><b aria-hidden="true">+</b></a>`).join('')}</div></section>`:''}
   ${products.length>4?`<section class="hd-more-products">${heading('برای کمدِ شخصی شما','/shop')}<div class="product-grid hd-lead-grid">${products.slice(4,12).map(card).join('')}</div></section>`:''}
   <a class="hd-closing" href="/pages/about"><span class="hd-closing-mark">${icon('home')}</span><div><span lang="en" dir="ltr">HAMID DIAMOND</span><h2>سلیقه، امضای شماست.</h2><p>داستان بوتیک ما</p></div></a>
  </div>`;bindCards();
 }
 function footer({settings,esc,brandHTML}){
  return `<div class="container hd-atelier-footer"><div class="hd-footer-signature">${brandHTML}<div><p>${esc(settings.description||'انتخاب‌های تازه پوشاک زنانه، با امضای سلیقه شما.')}</p><a href="/pages/about">داستان حمید دیاموند <span aria-hidden="true">+</span></a></div></div><div class="hd-footer-links"><div><h3>بوتیک</h3><a href="/shop?sort=new">تازه رسیده‌ها</a>${settings.modules.collections?'<a href="/collections/all">کلکسیون‌های منتخب</a>':''}<a href="/shop">تمام انتخاب‌ها</a></div><div><h3>همراه شما</h3><a href="/pages/shopping-guide">راهنمای خرید و سایز</a><a href="/pages/returns">بازگشت کالا</a><a href="/account?tab=orders">پیگیری سفارش</a></div><div><h3>در ارتباط باشیم</h3><a href="/pages/contact">ارتباط با بوتیک</a><a href="/account">حساب من</a>${(settings.socialLinks||[]).map(l=>`<a href="${esc(l.url)}" target="_blank" rel="noopener noreferrer">${esc(l.label)}</a>`).join('')}</div></div>${settings.enamadHtml?`<div class="footer-trust-badge">${settings.enamadHtml}</div>`:''}<div class="hd-footer-bottom"><span>© ${esc(settings.name)}</span><a href="/pages/terms">شرایط خرید و حریم خصوصی</a><small lang="en" dir="ltr">DRESS YOUR OWN STORY.</small></div></div>`;
 }
 function taskHeader({route,settings,esc,count=0}){
  if(!active()||!(['/order','/cart'].includes(route)||route.startsWith('/account')))return '';
  const account=route.startsWith('/account');
  return `<div class="container hd-task-header"><a class="hd-task-back" href="/shop" aria-label="بازگشت به بوتیک">${icon('chevron')}<span>بوتیک</span></a><a class="hd-task-wordmark" href="/" aria-label="${esc(settings.name)}"><span lang="en" dir="ltr">HAMID DIAMOND</span><small>${esc(settings.name)}</small></a><a class="hd-task-action" href="${account?'/order':'/account'}" aria-label="${account?'سبد خرید':'حساب کاربری'}">${icon(account?'bag':'user')}${account&&count?'<i aria-label="سبد خرید دارای کالا است"></i>':''}</a></div>`;
 }
 function cart({state,lines=[],count=0,esc,image,card,num,productInStock}){
  if(!active())return;
  const host=document.querySelector('#app'),list=host.querySelector('.cart-list'),summary=host.querySelector('.summary');
  const picks=state.products.filter(p=>productInStock(p)&&!lines.some(line=>line.productId===p.id)).slice(0,4);
  const edit=picks.slice(0,2);
  host.innerHTML=`<div class="container hd-cart cart-page"><header class="hd-task-intro"><p class="hd-task-kicker" lang="en" dir="ltr">YOUR SELECTION</p><div><h1>سبدِ انتخاب‌های شما</h1>${count?`<span class="hd-item-count">${num(count)} کالا</span>`:''}</div><p>${count?'رنگ، سایز و تعداد انتخاب‌هایتان را مرور کنید.':'یک انتخاب تازه، برای روایتی تازه.'}</p></header>${list?`<ol class="hd-purchase-path" aria-label="مراحل خرید"><li aria-current="step"><span>۰۱</span>انتخاب‌های شما</li><li><span>۰۲</span>ارسال</li><li><span>۰۳</span>پرداخت</li></ol><div class="hd-cart-layout"><section class="hd-cart-items" aria-label="کالاهای سبد خرید"><div id="hd-cart-list"></div><p class="hd-stock-note">${icon('info')}موجودی کالاها پس از ثبت سفارش رزرو می‌شود.</p><a href="/shop" class="hd-text-link">ادامهٔ انتخاب در بوتیک ${icon('chevron')}</a></section><div id="hd-cart-summary"></div></div>`:`<section class="hd-cart-empty"><div class="hd-cart-empty-copy">${icon('cart-empty')}<h2 tabindex="-1" data-cart-empty-title>سبد خریدتان هنوز خالی است</h2><p>لباس‌هایی که انتخاب می‌کنید، اینجا کنار هم قرار می‌گیرند.</p><a class="btn-primary" href="/shop">شروع انتخاب ${icon('chevron')}</a></div><a class="hd-cart-edit" href="/shop?sort=new" aria-label="دیدن تازه‌های بوتیک"><div class="hd-cart-edit-photos">${edit.map(p=>`<img src="${image(p.image)}" alt="" loading="lazy">`).join('')||icon('home')}</div><div><small lang="en" dir="ltr">THE NEW EDIT</small><h3>از تازه‌ها شروع کنید</h3><span>کشف تازه‌های بوتیک ${icon('chevron')}</span></div></a></section>`}${picks.length?`<section class="hd-cart-picks"><div class="hd-account-section-title"><div><p class="hd-task-kicker" lang="en" dir="ltr">PICKED FOR YOU</p><h2>${count?'برای تکمیل انتخاب شما':'شاید انتخابِ بعدی شما'}</h2></div><a class="hd-text-link" href="/shop">دیدن همه ${icon('chevron')}</a></div><div class="hd-cart-pick-grid">${picks.map(card).join('')}</div></section>`:''}</div>`;
  if(list){for(const heading of list.querySelectorAll('.cart-line h2')){heading.title=heading.textContent;heading.textContent=displayName(heading.textContent);}host.querySelector('#hd-cart-list').append(list);}
  if(summary){summary.classList.add('hd-cart-summary');summary.insertAdjacentHTML('afterbegin','<p class="hd-task-kicker" lang="en" dir="ltr">ORDER SUMMARY</p>');host.querySelector('#hd-cart-summary').replaceWith(summary);}
 }
 function accountGuest({esc,settings={}}){
  const perks=[['box','سفارش‌های شما','پیگیری خرید و ارسال'],...(settings.modules?.wishlist?[['heart','انتخاب‌های محبوب','ذخیره برای خرید بعدی']]:[]),['pin','نشانی‌های شما','خرید راحت‌تر در هر بار']];
  return `<section class="container hd-account-guest"><header class="hd-task-intro"><p class="hd-task-kicker" lang="en" dir="ltr">MY DIAMOND</p><h1>فضای شخصیِ شما</h1><p>انتخاب‌ها، خریدها و نشانی‌هایتان، یک‌جا.</p></header><div class="hd-guest-layout"><div class="hd-member-card" aria-hidden="true"><span class="hd-member-monogram">${icon('home')}</span><p lang="en" dir="ltr">HAMID DIAMOND</p><div><span>سلیقه، امضای شماست.</span><small lang="en" dir="ltr">YOUR PERSONAL WARDROBE</small></div></div><div class="hd-guest-entry"><h2>به بوتیک خودتان خوش آمدید</h2><p>وارد شوید تا خریدهایتان را دنبال کنید و انتخاب‌های مورد علاقه‌تان را نگه دارید.</p><button id="account-login" type="button" class="btn-primary">ورود / ساخت حساب ${icon('chevron')}</button><a class="hd-text-link" href="/shop">برگشت به بوتیک ${icon('chevron')}</a></div></div><div class="hd-account-perks">${perks.map(([name,title,description])=>`<div>${icon(name)}<strong>${title}</strong><small>${description}</small></div>`).join('')}</div></section>`;
 }
 function accountShell({esc,user:u,tab,titles,hasSubpage,settings,loading}){
  const links=[['overview','home','نمای کلی'],['orders','bag','سفارش‌های من'],...(settings.modules?.wishlist?[['wishlist','heart','انتخاب‌های محبوب']]:[]),['addresses','pin','نشانی‌های من'],['profile','user','اطلاعات حساب'],['returns','return',settings.returnPolicy?.mode==='exceptions'?'گزارش مشکل کالا':'پیگیری مرجوعی']];
  return `<div class="container customer-account hd-account" data-account-view="${tab}"><header class="hd-account-heading"><div><p class="hd-task-kicker" lang="en" dir="ltr">MY DIAMOND</p>${hasSubpage?`<a class="hd-text-link hd-account-back" href="/account">${icon('chevron')}حساب شما</a>`:''}<h1>${hasSubpage?esc(titles[tab]):`سلام، ${esc(u.name||'همراه دیاموند')}`}</h1><p>${hasSubpage?'خریدها و اطلاعات شما، با جزئیات بیشتر.':'به فضای شخصی خودتان خوش آمدید.'}</p></div><div class="hd-account-identity"><span class="hd-identity-gem">${icon('home')}</span><div><small>حساب تأییدشده</small><bdi>${esc(u.phone)}</bdi></div><button id="customer-logout" class="customer-logout" type="button" aria-label="خروج از حساب">${icon('logout')}<span>خروج</span></button></div></header><div class="account-layout ${hasSubpage?'account-subpage':'account-overview'}"><aside class="account-nav hd-account-nav" aria-label="منوی حساب کاربری"><p class="hd-task-kicker" lang="en" dir="ltr">YOUR SPACE</p><nav class="customer-nav-links">${links.map(([key,name,label],i)=>`<a href="${key==='overview'?'/account':'/account?tab='+key}" class="${key===tab?'active':''}" ${key===tab?'aria-current="page"':''}><small>${new Intl.NumberFormat('fa-IR',{minimumIntegerDigits:2}).format(i+1)}</small><span>${label}</span>${icon('chevron')}</a>`).join('')}</nav>${['seller','admin'].includes(u.role)?'<a class="customer-business-link" href="/seller">پنل فروشنده</a>':''}<a class="hd-account-shop" href="/shop">برگشت به بوتیک ${icon('grid')}</a></aside><section class="account-content"><div id="customer-content" class="customer-content" aria-busy="true">${loading}</div></section></div></div>`;
 }
 function accountOverview({esc,metric,quick,recent,date,money,badge,summaryError,ordersError,user:u={},settings={}}){
  const shortcuts=quick.filter(([key])=>key!=='orders');if(!shortcuts.some(([key])=>key==='returns'))shortcuts.push(['returns','return',settings.returnPolicy?.mode==='exceptions'?'گزارش مشکل کالا':'پیگیری مرجوعی','پیگیری درخواست‌های ثبت‌شده']);
  return `<section class="hd-account-status"><div class="hd-account-section-title"><h2>خریدهای شما</h2><a class="hd-text-link" href="/account?tab=orders">همه سفارش‌ها ${icon('chevron')}</a></div><div class="hd-account-stat-grid">${[['Total','کل سفارش‌ها','all'],['Processing','در حال آماده‌سازی','processing'],['Delivered','تحویل‌شده','completed']].map(([key,label,status])=>`<a href="/account?tab=orders&status=${status}"><strong>${metric(key)}</strong><span>${label}</span></a>`).join('')}</div></section>${summaryError}<section class="hd-account-shortcuts" aria-label="دسترسی‌های حساب">${shortcuts.map(([tab,name,title,description])=>`<a href="${tab==='seller'?'/seller':'/account?tab='+tab}"><span class="hd-shortcut-icon">${icon(name)}</span><span><strong>${esc(title)}</strong><small>${esc(description)}</small></span>${icon('chevron')}</a>`).join('')}</section><section class="hd-account-recent"><div class="hd-account-section-title"><h2>آخرین سفارش‌ها</h2><span class="hd-task-kicker" lang="en" dir="ltr">RECENT ORDERS</span></div>${ordersError||(recent.length?recent.map(o=>`<a class="hd-recent-order" href="/account?tab=orders&order=${encodeURIComponent(o.id)}"><span class="hd-recent-order-mark">${icon('bag')}</span><span><strong>سفارش <bdi>${esc(o.id.slice(0,8).toUpperCase())}</bdi></strong><small>${date(o.createdAt)}</small></span><span class="hd-recent-order-end">${badge(o.status)}<strong>${money(o.quote?.total)}</strong></span>${icon('chevron')}</a>`).join(''):`<div class="hd-account-no-orders">${icon('bag')}<div><h3>هنوز سفارشی ثبت نکرده‌اید</h3><p>خبرهای خرید و ارسال‌تان را اینجا دنبال می‌کنید.</p><a class="hd-text-link" href="/shop">پیدا کردن یک انتخاب تازه ${icon('chevron')}</a></div></div>`)}</section>${!u.name?'<a class="hd-profile-nudge" href="/account?tab=profile">نام‌تان را به حساب اضافه کنید تا سفارش‌ها با اطلاعات کامل ثبت شوند. <span>تکمیل اطلاعات</span></a>':''}`;
 }
 paths.logout='<path d="M9 3H4v18h5M10 12h12m-4-4 4 4-4 4" stroke-linecap="round" stroke-linejoin="round"/>';
 window.StoreHamid=Object.freeze({home,bottomNav,icon,brand,card,footer,menu,menuState,taskHeader,cart,accountGuest,accountShell,accountOverview});
})();
