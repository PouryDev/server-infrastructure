/* jemeh shop — an independent, mobile-first storefront skin. */
(() => {
 'use strict';
 const active=()=>document.documentElement.getAttribute('data-storefront-template')==='jemeh-shop'&&!document.body.classList.contains('panel-mode');
 const motion=typeof matchMedia==='function'?matchMedia('(prefers-reduced-motion: reduce)'):{matches:true};
 let observer=null,seen=new WeakSet();
 const iconPaths={
  home:'<path d="m3.5 10 6.7-5.8a2.8 2.8 0 0 1 3.6 0l6.7 5.8v8a2.5 2.5 0 0 1-2.5 2.5h-3.5v-6h-5v6H6A2.5 2.5 0 0 1 3.5 18Z"/><path d="M9 10.5h6"/>',
  grid:'<rect x="3.5" y="3.5" width="7" height="7" rx="2.5"/><rect x="13.5" y="13.5" width="7" height="7" rx="2.5"/><path d="M17 3.5v7M13.5 7h7M3.5 17h7"/>',
  bag:'<path d="M5 8.5h14l1 10a2 2 0 0 1-2 2H6a2 2 0 0 1-2-2Z"/><path d="M8.5 9V7a3.5 3.5 0 0 1 7 0v2M9.5 14c1.5 1.5 3.5 1.5 5 0"/>',
  user:'<rect x="3.5" y="3.5" width="17" height="17" rx="6"/><path d="M7.5 19c.5-4.5 8.5-4.5 9 0"/><circle cx="12" cy="10" r="3"/>',
  heart:'<path d="M12 20S3.5 15 3.5 9a4.5 4.5 0 0 1 8.5-2 4.5 4.5 0 0 1 8.5 2c0 6-8.5 11-8.5 11Z"/>',
  search:'<circle cx="10.5" cy="10.5" r="6.5"/><path d="m15.5 15.5 5 5M8 7.5a3 3 0 0 1 3-1"/>',
  box:'<rect x="4" y="5.5" width="16" height="15" rx="3"/><path d="m4.5 7.5 7.5 4 7.5-4M12 11.5v9M9 4h6"/>',
  pin:'<path d="M18.5 10c0 4.5-6.5 11-6.5 11S5.5 14.5 5.5 10a6.5 6.5 0 1 1 13 0Z"/><circle cx="12" cy="10" r="2.3"/>',
  check:'<rect x="3.5" y="3.5" width="17" height="17" rx="6"/><path d="m8 12 2.5 2.5L16 9"/>',
  close:'<path d="m7 7 10 10M17 7 7 17"/>',
  chevron:'<path d="m14 7-5 5 5 5"/>',
  menu:'<path d="M4 6h16M4 12h11M4 18h16"/>',
  truck:'<path d="M3.5 5.5h10v12h-10ZM13.5 10h4l3 4v3.5h-7"/><circle cx="7" cy="18" r="2"/><circle cx="17.5" cy="18" r="2"/>',
  shield:'<path d="m12 3 8 3v6c0 4.5-8 9-8 9s-8-4.5-8-9V6Z"/><path d="m8.5 11.5 2.5 2.5 4.5-5"/>',
  return:'<path d="M7.5 7H17a3.5 3.5 0 0 1 3.5 3.5v5A3.5 3.5 0 0 1 17 19h-6M8 3.5 4.5 7 8 10.5M4 15h3M4 19h2"/>',
  chat:'<path d="M8 4h8a5 5 0 0 1 5 5v5a5 5 0 0 1-5 5H9l-5 2V9a5 5 0 0 1 4-5Z"/><path d="M8 10h8M8 14h5"/>',
  info:'<circle cx="12" cy="12" r="8.5"/><path d="M12 11v5M12 7.5v.5"/>',
  settings:'<path d="M5 7h14M5 17h14"/><circle cx="9" cy="7" r="3"/><circle cx="15" cy="17" r="3"/>',
  logout:'<path d="M10 4H7a3 3 0 0 0-3 3v10a3 3 0 0 0 3 3h3M11 12h10m-4-4 4 4-4 4"/>',
  sparkles:'<path d="m12 3 2.3 6.7L21 12l-6.7 2.3L12 21l-2.3-6.7L3 12l6.7-2.3ZM19 2v4M17 4h4"/>'
 };
 function icon(name){return iconPaths[name]?`<svg class="icon jemeh-icon" viewBox="0 0 24 24" aria-hidden="true">${iconPaths[name]}</svg>`:null;}
 function bottomNav(links){
  let nav=document.querySelector('.bottom-nav.jemeh-bottom-nav');
  if(!nav){
   document.querySelector('.bottom-nav')?.remove();
   nav=document.createElement('nav');nav.className='bottom-nav jemeh-bottom-nav';nav.setAttribute('aria-label','منوی موبایل');
   nav.innerHTML=`<span class="jemeh-nav-indicator" aria-hidden="true"></span>${links.map(([href,name,label])=>`<a href="${href}">${icon(name)}<span>${label}</span></a>`).join('')}`;
   const index=links.findIndex(link=>link[3]);nav.style.setProperty('--jemeh-nav-index',String(3-Math.max(0,index)));document.body.append(nav);
  }
  const index=links.findIndex(link=>link[3]);
  nav.classList.toggle('jemeh-nav-unselected',index<0);
  if(index>=0)nav.style.setProperty('--jemeh-nav-index',String(3-index));
  [...nav.querySelectorAll('a')].forEach((link,i)=>{link.classList.toggle('active',i===index);if(i===index)link.setAttribute('aria-current','page');else link.removeAttribute('aria-current');});
 }
 function accountGuest({esc}){
  return `<section class="container jemeh-account-guest"><div class="jemeh-guest-art" aria-hidden="true"><span>${icon('user')}</span><i>${icon('heart')}</i><b>✦</b></div><p class="jemeh-account-kicker" lang="en" dir="ltr">YOUR OWN LITTLE SPACE</p><h1>جای خودت، توی جمه.</h1><p>سفارش‌هات رو دنبال کن، انتخاب‌های محبوبت رو نگه دار<br>و دفعهٔ بعد راحت‌تر خرید کن.</p><button id="account-login" class="btn-primary">ورود به دنیای من ${icon('chevron')}</button><div class="jemeh-guest-perks"><span>${icon('box')}خریدهای من</span><span>${icon('heart')}علاقه‌مندی‌ها</span><span>${icon('pin')}نشانی‌های من</span></div><a class="customer-link" href="/shop">فعلاً یه دور توی فروشگاه بزن ${icon('chevron')}</a></section>`;
 }
 function accountShell({esc,user:u,tab,titles,hasSubpage,settings,loading}){
  const links=[['overview','home','نمای کلی'],['orders','box','خریدهای من'],['wishlist','heart','علاقه‌مندی‌ها'],['addresses','pin','نشانی‌های من'],['profile','settings','تنظیمات حساب'],['returns','return',settings.returnPolicy?.mode==='exceptions'?'گزارش مشکل کالا':'پیگیری مرجوعی']].filter(([key])=>key!=='wishlist'||settings.modules?.wishlist);
  return `<div class="container customer-account jemeh-account" data-account-view="${tab}"><header class="jemeh-account-identity"><div class="jemeh-account-avatar">${icon('user')}<span aria-hidden="true">✦</span></div><div><p class="jemeh-account-kicker" lang="en" dir="ltr">YOUR JEMEH SPACE</p><h1>سلام، ${esc(u.name||'دوست جمه')}<span aria-hidden="true"> ✦</span></h1><p class="jemeh-account-phone"><bdi>${esc(u.phone)}</bdi></p></div><a class="jemeh-account-settings" href="/account?tab=profile" aria-label="ویرایش اطلاعات حساب">${icon('settings')}</a></header><div class="account-layout ${hasSubpage?'account-subpage':'account-overview'}"><aside class="account-nav jemeh-account-sidebar" aria-label="منوی حساب کاربری"><p class="jemeh-side-title">فضای شخصی تو</p><nav class="customer-nav-links">${links.map(([key,name,label])=>`<a href="${key==='overview'?'/account':'/account?tab='+key}" class="${tab===key?'active':''}" ${tab===key?'aria-current="page"':''}>${icon(name)}<span>${label}</span>${icon('chevron')}</a>`).join('')}</nav>${['seller','admin'].includes(u.role)?`<a class="customer-business-link" href="/seller">${icon('box')}پنل فروشنده ${icon('chevron')}</a>`:''}<button id="customer-logout" class="customer-logout">${icon('logout')}خروج از حساب</button></aside><section class="account-content"><div class="customer-mobile-subpage"><a class="customer-mobile-back" href="/account" aria-label="بازگشت به حساب کاربری">${icon('chevron')}</a><strong role="heading" aria-level="1">${titles[tab]}</strong></div>${hasSubpage?`<div class="customer-page-heading"><h1>${titles[tab]}</h1></div>`:''}<div id="customer-content" class="customer-content" aria-busy="true">${loading}</div></section></div></div>`;
 }
 function accountOverview({esc,metric,quick,recent,date,money,badge,summaryError,ordersError}){
  return `<section class="jemeh-account-stats" aria-label="خلاصه سفارش‌ها"><div class="jemeh-account-section-title"><h2>از خریدات چه خبر؟</h2><a href="/account?tab=orders">همه سفارش‌ها ${icon('chevron')}</a></div><div class="jemeh-account-stat-grid">${[['Total','همه خریدها','all','bag'],['Processing','توی مسیر آماده‌سازی','processing','box'],['Delivered','رسیده به دستت','completed','check']].map(([key,label,status,name])=>`<a href="/account?tab=orders&status=${status}"><span>${icon(name)}</span><strong>${metric(key)}</strong><small>${label}</small></a>`).join('')}</div></section>${summaryError}<section class="jemeh-account-shortcuts" aria-label="دسترسی سریع">${quick.map(([tab,name,title,description])=>`<a href="${tab==='seller'?'/seller':'/account?tab='+tab}" data-account-shortcut="${tab}"><span class="jemeh-shortcut-icon">${icon(tab==='profile'?'settings':name)}</span><strong>${title}</strong><small>${description}</small><i>${icon('chevron')}</i></a>`).join('')}</section><section class="jemeh-account-recent"><div class="jemeh-account-section-title"><h2>آخرین خریدها</h2><span aria-hidden="true">✦</span></div>${ordersError|| (recent.length?recent.map(o=>`<a class="jemeh-recent-order" href="/account?tab=orders&order=${encodeURIComponent(o.id)}"><span class="jemeh-recent-order-icon">${icon('box')}</span><span><strong>سفارش <bdi>${esc(o.id.slice(0,8).toUpperCase())}</bdi></strong><small>${date(o.createdAt)}</small></span><span>${badge(o.status)}<strong>${money(o.quote?.total)}</strong></span>${icon('chevron')}</a>`).join(''):`<div class="jemeh-account-empty"><span>${icon('bag')}</span><h3>جای اولین خریدت خالیه!</h3><p>وقتی خرید کنی، خبرهای سفارشت همین‌جا منتظرته.</p><a href="/shop">یه انتخاب تازه پیدا کن ${icon('chevron')}</a></div>`)}</section>`;
 }
 function motionState(){
  const allowed=active()&&!motion.matches&&!document.hidden;
  document.documentElement.toggleAttribute('data-jemeh-motion',allowed);
  if(motion.matches){observer?.disconnect();observer=null;seen=new WeakSet();document.querySelectorAll('.jemeh-reveal-ready').forEach(el=>el.classList.add('jemeh-in-view'));}
 }
 function observe(elements){
  if(!active()||motion.matches||typeof IntersectionObserver==='undefined')return;
  observer||=new IntersectionObserver(entries=>entries.forEach(entry=>{if(entry.isIntersecting){entry.target.classList.add('jemeh-in-view');observer.unobserve(entry.target);}}),{threshold:.06,rootMargin:'0px 0px 36px 0px'});
  elements.forEach((element,i)=>{if(seen.has(element))return;seen.add(element);element.style.setProperty('--jemeh-delay',`${Math.min(i%4,3)*35}ms`);element.classList.add('jemeh-reveal-ready');observer.observe(element);});
 }
 function cards(){if(active())observe([...document.querySelectorAll('#app .product-card')]);}
 function mount(){
  if(!active())return;
  motionState();cards();observe([...document.querySelectorAll('.jemeh-category,.jemeh-story,.jemeh-edit-card')]);
  document.querySelectorAll('.search-form input,.mobile-search input').forEach(input=>{input.placeholder='دنبال چی می‌گردی؟';});
 }
 function dispose(){observer?.disconnect();observer=null;seen=new WeakSet();document.documentElement.removeAttribute('data-jemeh-motion');}
 async function home(C){
  const {state,queryCatalog,esc,image,icon,num,card,categoryURL,categoryArt,heroMarkup,mountHero,bindCards}=C,app=document.querySelector('#app');
  if(!app.querySelector('[data-ssr-content]'))app.innerHTML='<div class="container catalog-loading" role="status">انتخاب‌های جمه در راه‌اند…</div>';
  const [popular,newest]=C.homeCatalog?.popular&&C.homeCatalog?.newest?[C.homeCatalog.popular,C.homeCatalog.newest]:await Promise.all([queryCatalog({limit:10,sort:'popular',stock:'1'}),queryCatalog({limit:12,sort:'newest',stock:'1'})]);
  const picks=popular.products||[],latest=newest.products||[],roots=(state.taxonomy?.categories||[]).filter(c=>c.active!==false&&!c.parentId).sort((a,b)=>(a.position||0)-(b.position||0)),collections=(state.collections||[]).filter(c=>c.slug!=='amazing');
  const first=picks[0]||latest[0],newSelection=latest.filter(p=>!picks.slice(0,6).some(item=>item.id===p.id)),fresh=newSelection.length>=4?newSelection:latest;
  const heading=(eyebrow,title,url,label='همه رو ببین')=>`<div class="jemeh-section-heading"><div><small lang="en" dir="ltr">${eyebrow}</small><h2>${title}</h2></div><a href="${url}">${label} ${icon('chevron')}</a></div>`;
  const productSection=(eyebrow,title,products,url)=>products.length?`<section class="section jemeh-products">${heading(eyebrow,title,url)}<div class="product-rail">${products.map(card).join('')}</div></section>`:'';
  app.innerHTML=`<div class="container jemeh-home"><h1 class="jemeh-sr-only">فروشگاه جمه</h1><div class="jemeh-hero-wrap">${heroMarkup(true)}<span class="jemeh-hero-stamp" lang="en" dir="ltr" aria-hidden="true">JEMEH<br>SELECTED ✦</span></div><nav class="jemeh-quick-links" aria-label="کشف محصولات"><a href="/shop?sort=new"><span aria-hidden="true">✦</span> تازه رسیده‌ها</a><a href="/shop?sort=popular">${icon('heart')} پرطرفدارها</a><a href="/collections/all">${icon('grid')} کالکشن‌ها</a></nav>${roots.length?`<section class="section jemeh-category-section">${heading('PICK YOUR VIBE','حال‌وهوات رو انتخاب کن','/categories','همهٔ دسته‌ها')}<div class="jemeh-category-list" style="--jemeh-category-count:${Math.min(roots.length,3)}">${roots.map((category,i)=>`<a class="jemeh-category" href="${categoryURL(category.name)}"><span class="jemeh-category-art">${categoryArt(category.name)}<small aria-hidden="true">0${i+1}</small></span><strong>${esc(category.name)}</strong><span>بزن بریم ${icon('chevron')}</span></a>`).join('')}</div></section>`:''}${productSection('ON YOUR RADAR','این‌ها رو از دست نده',picks.slice(0,8),'/shop?sort=popular')}${first?`<a class="jemeh-story" href="/products/${esc(first.slug)}"><div><small lang="en" dir="ltr">SMALL DETAILS. BIG ENERGY.</small><h2>جزئیات کوچیک،<br>تفاوت‌های بزرگ.</h2><p>${esc(first.name)}</p><span>از نزدیک ببین ${icon('chevron')}</span></div><img src="${image(first.image)}" alt="${esc(first.name)}" loading="lazy"><b aria-hidden="true">✦</b></a>`:''}${productSection('FRESH FINDS','تازه‌ترین انتخاب‌ها',fresh.slice(0,8),'/shop?sort=new')}${collections.length?`<section class="section jemeh-edits">${heading('CURATED FOR YOU','هر استایل، یه دنیای تازه','/collections/all')}<div class="jemeh-edit-grid">${collections.slice(0,3).map((collection,i)=>`<a class="jemeh-edit-card" href="/collections/${esc(collection.slug)}">${collection.image?`<img src="${image(collection.image)}" alt="${esc(collection.name)}" loading="lazy">`:''}<span><small lang="en" dir="ltr">THE ${String(i+1).padStart(2,'0')} EDIT</small><strong>${esc(collection.name)}</strong><i>${icon('chevron')}</i></span></a>`).join('')}</div></section>`:''}<section class="jemeh-closing"><span aria-hidden="true">✦</span><p>سلیقه‌ات رو زندگی کن.</p><small lang="en" dir="ltr">JEMEH SHOP — MADE FOR YOUR VIBE</small><a href="/shop">کشف همهٔ محصولات ${icon('chevron')}</a></section></div>`;
  mountHero();bindCards();mount();
 }
 motion.addEventListener?.('change',motionState);
 document.addEventListener('visibilitychange',motionState);
 window.StoreJemeh=Object.freeze({name:'jemeh shop',home,mount,cards,dispose,icon,bottomNav,accountGuest,accountShell,accountOverview});
})();
