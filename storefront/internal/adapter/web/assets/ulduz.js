/* Ulduz presentation; commerce remains owned by the shared storefront. */
(() => {
 'use strict';
 const active=()=>document.documentElement.getAttribute('data-storefront-template')==='ulduz-gallery'&&!document.body.classList.contains('panel-mode');
 const motion=matchMedia('(prefers-reduced-motion: reduce)');
 let observer,seen=new WeakSet();
 const paths={
  home:'<path d="m12 3 2.6 5.3 5.9.9-4.3 4.2 1 5.8-5.2-2.8-5.2 2.8 1-5.8L3.5 9.2l5.9-.9Z"/>',
  grid:'<rect x="3" y="3" width="7" height="7" rx="2"/><rect x="14" y="3" width="7" height="7" rx="2" transform="rotate(8 17.5 6.5)"/><rect x="3" y="14" width="7" height="7" rx="2"/><rect x="14" y="14" width="7" height="7" rx="2"/>',
  bag:'<path d="M5 8h14l1 12H4L5 8Z"/><path d="M8 8V6a4 4 0 0 1 8 0v2m-7 5 2 2 4-4"/>',
  user:'<circle cx="12" cy="7.3" r="3.1"/><path d="M6.5 20v-1.5a5.5 5.5 0 0 1 11 0V20"/>'
 };
 const navIcon=name=>`<svg class="icon${name==='user'?' ulduz-profile-icon':''}" viewBox="0 0 24 24" aria-hidden="true">${paths[name]||paths.home}</svg>`;
 function bottomNav(links,{count=0}={}) {
  if(!active())return;
  let nav=document.querySelector('.bottom-nav');
  if(!nav?.classList.contains('ulduz-bottom-nav')) {
   nav?.remove();nav=document.createElement('nav');nav.className='bottom-nav ulduz-bottom-nav';nav.setAttribute('aria-label','منوی موبایل');
   nav.innerHTML=`<span class="ulduz-nav-track" aria-hidden="true"><i></i></span>${links.map(([href,name,label])=>`<a href="${href}" aria-label="${label}"><span class="ulduz-nav-icon">${navIcon(name)}${name==='bag'?'<b class="ulduz-nav-count" hidden></b>':''}</span><span>${({home:'خانه',grid:'بگرد',bag:'سبد من',user:'حساب من'})[name]||label}</span></a>`).join('')}`;
   document.body.append(nav);
  }
  const index=links.findIndex(link=>link[3]);
  nav.classList.toggle('ulduz-nav-unselected',index<0);
  if(index>=0)nav.style.setProperty('--ulduz-nav-index',String(index));
  [...nav.querySelectorAll('a')].forEach((link,i)=>{
   link.classList.toggle('active',!!links[i]?.[3]);
   if(links[i]?.[3])link.setAttribute('aria-current','page');else link.removeAttribute('aria-current');
  });
  const badge=nav.querySelector('.ulduz-nav-count');
  badge.hidden=!count;badge.textContent=count>99?'۹۹+':new Intl.NumberFormat('fa-IR').format(count);
 }
 function motionState() {
  const allowed=active()&&!document.hidden&&!motion.matches;
  document.documentElement.toggleAttribute('data-ulduz-motion',allowed);
  if(!allowed)document.querySelectorAll('.ulduz-reveal-ready').forEach(el=>el.classList.add('ulduz-in-view'));
  return allowed;
 }
 function mount() {
  if(!active())return;
  const allowed=motionState();
  if(!allowed||!('IntersectionObserver' in window))return;
  observer||=new IntersectionObserver(entries=>entries.forEach(entry=>{if(entry.isIntersecting){entry.target.classList.add('ulduz-in-view');observer.unobserve(entry.target);}}),{threshold:.05,rootMargin:'0px 0px 50px 0px'});
  document.querySelectorAll('.ulduz-promo,.ulduz-edit-card,.ulduz-category,.ulduz-secondary .product-card').forEach((el,i)=>{
   if(seen.has(el))return;seen.add(el);el.style.setProperty('--ulduz-delay',`${i%3*35}ms`);el.classList.add('ulduz-reveal-ready');observer.observe(el);
  });
 }
 function dispose(){observer?.disconnect();observer=null;seen=new WeakSet();document.documentElement.removeAttribute('data-ulduz-motion');}
 document.addEventListener('visibilitychange',motionState);motion.addEventListener?.('change',()=>{if(motion.matches)dispose();mount();});
 async function home({state,queryCatalog,esc,image,icon,card,categoryURL,categoryArt,heroMarkup,mountHero,bindCards,homeCatalog}) {
  const [popular,newest]=homeCatalog?[homeCatalog.popular,homeCatalog.newest]:await Promise.all([queryCatalog({limit:10,sort:'popular',available:true}),queryCatalog({limit:12,sort:'newest',available:true})]);
  const roots=(state.taxonomy?.categories||[]).filter(c=>c.active!==false&&!c.parentId).sort((a,b)=>(a.position||0)-(b.position||0));
  const heading=(tag,title,url)=>`<div class="ulduz-heading"><h2>${title}<span class="ulduz-mini-tag">${tag}</span></h2><a href="${url}">همه رو ببین ${icon('chevron')}</a></div>`;
  const productCard=(p,i,lead=false)=>{
   let html=card(p);
   if(lead&&i<4)html=html.replace('loading="lazy"',`loading="eager"${i<2?' fetchpriority="high"':''}`);
   return html;
  };
  const fresh=newest.products||[];
  document.querySelector('#app').innerHTML=`<div class="container ulduz-home">
   <header class="ulduz-intro"><div><span class="ulduz-kicker" lang="en" dir="ltr">ULDUZ • WEAR YOUR MOOD</span><h1>یه استایل تازه، <em>شبیه خودت.</em></h1></div><span class="ulduz-sticker" aria-hidden="true">✦<small lang="en" dir="ltr">YOUR NEXT<br>FAVORITE</small></span></header>
   <nav class="ulduz-category-chips" aria-label="دسته‌بندی سریع"><a class="selected" href="/shop">همه ${icon('grid')}</a>${roots.map(c=>`<a href="${categoryURL(c.name)}">${esc(c.name)}</a>`).join('')}${state.settings.modules.discounts?'<a class="ulduz-sale-chip" href="/flashsales">خوش‌قیمت‌ها ✦</a>':''}</nav>
   <section class="ulduz-lead" aria-label="تازه‌ترین محصولات">${heading('NEW DROP','تازه‌های اولدوز','/shop?sort=new')}<div class="product-grid ulduz-lead-grid">${fresh.slice(0,8).map((p,i)=>productCard(p,i,true)).join('')}</div>${fresh.length?'<a class="ulduz-more" href="/shop?sort=new">بقیه تازه‌ها رو ببین '+icon('chevron')+'</a>':'<div class="empty"><h2>انتخاب‌های تازه در راه‌اند</h2><a href="/shop">دیدن فروشگاه</a></div>'}</section>
   <section class="ulduz-promo"><div class="ulduz-promo-copy"><span class="ulduz-kicker" lang="en" dir="ltr">A LITTLE STAR. A LOT OF YOU.</span><h2>ستش کن،<br><em>با حالِ خودت.</em></h2><p>کرم، زرشکی و یه عالمه انتخاب دوست‌داشتنی.</p><a class="btn-primary" href="${state.settings.modules.collections?'/collections/all':'/shop'}">${state.settings.modules.collections?'بریم سراغ کالکشن‌ها':'کشف همه محصولات'} ${icon('chevron')}</a><span class="ulduz-promo-star" aria-hidden="true">✦</span></div><div class="ulduz-promo-art">${heroMarkup()}</div></section>
   ${state.settings.modules.collections&&state.collections.length?`<section class="section ulduz-edits">${heading('PICK YOUR VIBE','امروز تو کدوم حالی؟','/collections/all')}<div class="ulduz-edit-grid">${state.collections.slice(0,3).map(c=>`<a class="ulduz-edit-card" href="/collections/${esc(c.slug)}"><div><img src="${image(c.image)}" alt="${esc(c.name)}" loading="lazy"></div><span><strong>${esc(c.name)}</strong><small>${esc(c.description||'انتخاب‌های اولدوز')}</small></span>${icon('chevron')}</a>`).join('')}</div></section>`:''}
   ${(popular.products||[]).length?`<section class="section ulduz-secondary">${heading('ON YOUR RADAR','شاید انتخاب بعدی تو باشن','/shop?sort=popular')}<div class="product-rail">${popular.products.slice(0,8).map((p,i)=>productCard(p,i)).join('')}</div></section>`:''}
   ${roots.length?`<section class="section ulduz-categories">${heading('YOUR EVERYDAY','کمدت چی کم داره؟','/categories')}<div class="ulduz-category-grid">${roots.map(c=>`<a class="ulduz-category" href="${categoryURL(c.name)}"><div>${categoryArt(c.name)}</div><span>${esc(c.name)} ${icon('chevron')}</span></a>`).join('')}</div></section>`:''}
  </div>`;
  mountHero();bindCards();
 }
 window.StoreUlduz=Object.freeze({home,bottomNav,mount,dispose});
})();
