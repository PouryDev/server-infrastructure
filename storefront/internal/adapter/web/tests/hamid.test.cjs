const test=require('node:test'),assert=require('node:assert/strict'),fs=require('node:fs'),path=require('node:path');
const {JSDOM}=require(path.resolve(__dirname,'../../../../../manager/web/node_modules/jsdom'));
const source=fs.readFileSync(path.join(__dirname,'../assets/hamid.js'),'utf8');
function fixture(t){
 const dom=new JSDOM('<html data-storefront-template="hamid-diamond"><body><main id="app"></main></body></html>',{url:'http://hamid.localhost',runScripts:'outside-only',pretendToBeVisual:true});t.after(()=>dom.window.close());dom.window.eval(source);return {d:dom.window.document,ui:dom.window.StoreHamid};
}
const links=active=>[['/','home','خانه',active===0],['/categories','grid','دسته‌بندی‌ها',active===1],['/order','bag','سبد خرید',active===2],['/account','user','پروفایل',active===3]];
test('Atelier navigation keeps focus and cart count while selecting each distinct destination',t=>{
 const {d,ui}=fixture(t);ui.bottomNav(links(0));const nav=d.querySelector('.hd-atelier-dock'),basket=nav.querySelector('a[href="/order"]');basket.focus();ui.bottomNav(links(2),{count:2,route:'/order'});
 assert.equal(d.querySelector('.hd-atelier-dock'),nav);assert.equal(d.activeElement,basket);assert.equal(nav.querySelectorAll('a').length,5);assert.equal(nav.querySelectorAll('[aria-current=page]').length,1);assert.equal(nav.querySelector('[aria-current=page]').getAttribute('href'),'/order');assert.equal(nav.querySelector('.hd-nav-count').textContent,'۲');assert.equal(nav.querySelector('.hd-nav-count').hidden,false);
 ui.bottomNav(links(1),{route:'/collections/everyday'});assert.equal(nav.querySelector('[aria-current=page]').getAttribute('href'),'/collections/all');
 ui.bottomNav(links(1),{route:'/shop'});assert.equal(nav.querySelector('[aria-current=page]').getAttribute('href'),'/shop');
 ui.bottomNav(links(3),{route:'/account'});assert.equal(nav.querySelector('.hd-nav-count').hidden,true);assert.equal(nav.querySelector('[aria-current=page]').getAttribute('href'),'/account');
});
test('Atelier home uses four curated cards, an editorial cover and remaining inventory without disabled collections',async t=>{
 const {d,ui}=fixture(t);let bound=0;
 await ui.home({state:{settings:{modules:{collections:false}},taxonomy:{categories:[{name:'شومیز زنانه',active:true},{name:'مخفی',active:false}]},collections:[{name:'روزمره',slug:'daily',image:'/assets/test.jpg'}]},homeCatalog:{newest:{products:Array.from({length:12},(_,i)=>({slug:'p-'+i,name:'لباس '+i,image:'/assets/p.jpg'}))}},queryCatalog:()=>{throw new Error('must reuse SSR catalog')},esc:String,image:String,card:p=>`<article class="product-card"><a href="/products/${p.slug}">${p.name}</a></article>`,categoryURL:n=>'/shop?category='+n,bindCards:()=>bound++});
 assert.equal(d.querySelectorAll('.hd-newest .product-card').length,4);assert.equal(d.querySelectorAll('.hd-more-products .product-card').length,8);assert.ok(d.querySelector('.hd-cover-main img'));assert.ok(d.querySelector('.hd-cover-inset img'));assert.equal(d.querySelector('.hero-slider'),null);assert.equal(d.querySelector('.hd-collections'),null);assert.equal(d.querySelectorAll('.hd-category-chips a').length,2);assert.equal(bound,1);
});
test('Atelier cards show the available authoritative variant and preserve saved-product controls',t=>{
 const {d,ui}=fixture(t);const p={id:'shirt',slug:'shirt',name:'شومیز زنانه نمونه مدل 123',brand:'نمونه',image:'/assets/p.jpg',variants:[{id:'sold',stock:0,price:1},{id:'available',stock:2,price:80,oldPrice:100}]};let chosen;
 d.querySelector('#app').innerHTML=ui.card({p,settings:{name:'بوتیک',modules:{discounts:true,wishlist:true}},wishlist:['shirt'],esc:String,image:String,money:String,num:String,productInStock:()=>true,displayVariant:(_,v)=>(chosen=v.id,v)});
 assert.equal(chosen,'available');assert.equal(d.querySelector('.price').textContent,'80تومان');assert.equal(d.querySelector('.discount-badge').textContent,'20٪');assert.equal(d.querySelector('.product-name').textContent,'شومیز نمونه');assert.equal(d.querySelector('.product-photo').getAttribute('aria-label'),p.name);assert.ok(d.querySelector('.wishlist-button.saved[data-wish="shirt"]'));
});
test('Atelier presentation does not replace management navigation',t=>{
 const {d,ui}=fixture(t);d.body.classList.add('panel-mode');ui.bottomNav(links(0));assert.equal(d.querySelector('.bottom-nav'),null);
});

test('personal page header uses real boutique and account destinations only on shopping tasks',t=>{
 const {d,ui}=fixture(t),args={settings:{name:'حمید دیاموند'},esc:String};
 d.querySelector('#app').innerHTML=ui.taskHeader({...args,route:'/order'});assert.ok(d.querySelector('a[href="/account"][aria-label="حساب کاربری"]'));assert.ok(d.querySelector('a[href="/shop"]'));
 assert.equal(ui.taskHeader({...args,route:'/shop'}),'');d.body.classList.add('panel-mode');assert.equal(ui.taskHeader({...args,route:'/account'}),'');
});

test('Hamid account presentation keeps login, native subpages and read-only verified phone working through the shared controller',async t=>{
 const {d,ui}=fixture(t),w=d.defaultView;let logins=0;const calls=[];
 const escape=value=>String(value??'').replace(/[&<>"']/g,c=>({'&':'&amp;','<':'&lt;','>':'&gt;','"':'&quot;',"'":'&#39;'}[c]));
 const S=w.Storefront={settings:{name:'حمید دیاموند',theme:{template:'hamid-diamond'},modules:{wishlist:true}},session:{user:{}},escape,icon:ui.icon,money:n=>String(n/10),getWishlist:()=>[],login:()=>logins++,api:async url=>{calls.push(url);return url==='/api/account/summary'?{Total:4,Pending:2,Processing:1,Delivered:3}:url.startsWith('/api/account/orders')?{orders:[]}:[];}};
 w.eval(fs.readFileSync(path.join(__dirname,'../assets/customer.js'),'utf8'));await w.StoreCustomer.renderAccount();assert.ok(d.querySelector('.hd-account-guest'));d.querySelector('#account-login').click();assert.equal(logins,1);assert.deepEqual(calls,[],'guest account does not read private endpoints');
 S.session.user={id:'demo',name:'مریم <نمونه>',phone:'+989120000303'};await w.StoreCustomer.renderAccount();assert.equal(d.querySelectorAll('h1').length,1);assert.match(d.querySelector('h1').textContent,/مریم <نمونه>/);assert.equal(d.querySelector('نمونه'),null);assert.equal(d.querySelector('.hd-account-stat-grid a').getAttribute('href'),'/account?tab=orders&status=all');assert.equal(d.querySelector('.hd-account-stat-grid strong').textContent,'۴');assert.ok(d.querySelector('#customer-logout'));assert.ok(d.querySelector('.hd-account-shortcuts a[href="/account?tab=returns"]'));
 w.history.pushState({},'','/account?tab=profile');await w.StoreCustomer.renderAccount();assert.equal(d.querySelector('[aria-current=page]').getAttribute('href'),'/account?tab=profile');assert.equal(d.querySelector('[name=phone]').readOnly,true);assert.equal(d.querySelector('[name=phone]').value,S.session.user.phone);assert.ok(d.querySelector('#customer-profile-form button[type=submit]'));
});

test('mobile boutique drawer exposes direct categories and nested groups without hidden taxonomy',t=>{
 const {d,ui}=fixture(t);
 d.body.insertAdjacentHTML('afterbegin','<div id="site-header"><button id="trigger">منو</button><div id="mega-menu"><button class="mega-close">بستن</button><div class="mega-categories"></div><div class="mega-columns"></div></div></div>');
 ui.menu({state:{settings:{modules:{collections:true}},taxonomy:{categories:[{id:'shirt',name:'شومیز زنانه',active:true},{id:'coat',name:'کت زنانه',active:true},{id:'blazer',parentId:'coat',name:'بلیزر زنانه',active:true},{id:'hidden',name:'مخفی',active:false}]}},esc:String,categoryURL:n=>'/shop?category='+encodeURIComponent(n),close:()=>{}});
 assert.equal(d.querySelectorAll('.hd-mobile-menu').length,1);assert.equal(d.querySelector('.hd-menu-category[aria-label="شومیز زنانه"]').getAttribute('href'),'/shop?category='+encodeURIComponent('شومیز زنانه'));
 assert.equal(d.querySelector('.hd-menu-group summary').textContent.trim(),'کت');assert.ok(d.querySelector('.hd-menu-group .hd-menu-category[aria-label="بلیزر زنانه"]'));assert.equal(d.querySelector('.hd-mobile-menu').textContent.includes('مخفی'),false);
 assert.ok(d.querySelector('.hd-menu-header .mega-close'));assert.ok(d.querySelector('.hd-menu-scroll'));assert.ok(d.querySelector('.hd-menu-footer a[href="/account"]'));
});

test('mobile drawer isolates the page and restores previous inert state when closed',t=>{
 const {d,ui}=fixture(t);
 d.body.insertAdjacentHTML('afterbegin','<div id="site-header"><button id="trigger">منو</button><div id="mega-menu"><button class="mega-close">بستن</button></div></div>');
 const preserved=d.createElement('aside');preserved.inert=true;d.body.append(preserved);
 ui.menu({state:{settings:{modules:{}},taxonomy:{categories:[]}},esc:String,categoryURL:String,close:()=>ui.menuState(false)});
 ui.menuState(true,{mobile:true});assert.equal(d.querySelector('#app').inert,true);assert.equal(d.querySelector('#trigger').inert,true);assert.equal(d.querySelector('#mega-menu').inert,false);assert.notEqual(d.querySelector('.hd-menu-backdrop').inert,true);
 d.querySelector('.hd-menu-all').click();assert.equal(d.querySelector('#app').inert,false);assert.equal(d.querySelector('#trigger').inert,false);assert.equal(d.querySelector('#mega-menu').inert,true);assert.equal(preserved.inert,true);
});
