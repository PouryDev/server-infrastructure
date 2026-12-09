const test = require('node:test');
const assert = require('node:assert/strict');
const fs = require('node:fs');
const path = require('node:path');
let JSDOM;
try { ({JSDOM} = require('jsdom')); }
catch (_) { try { ({JSDOM} = require(path.resolve(__dirname, '../../../../../manager/web/node_modules/jsdom'))); } catch (_) {} }
const controls = fs.readFileSync(path.join(__dirname, '../assets/controls.js'), 'utf8');
const panel = fs.readFileSync(path.join(__dirname, '../assets/panel.js'), 'utf8');
const domTest = (name, fn) => test(name, {skip: !JSDOM && 'jsdom is required for DOM interaction tests'}, fn);
async function until(condition) {
  const end = Date.now() + 2500;
  while (Date.now() < end) { if (condition()) return; await new Promise(resolve => setTimeout(resolve, 5)); }
  assert.ok(condition(), 'expected UI state did not appear');
}
function dom(url='http://shoptest.localhost/seller') {
  const page = new JSDOM('<!doctype html><html lang="fa" dir="rtl"><body><div id="app"></div></body></html>', {url,runScripts:'outside-only',pretendToBeVisual:true});
  page.window.HTMLElement.prototype.scrollIntoView=function(){};
  page.window.structuredClone=global.structuredClone;
  page.window.eval(controls);
  page.window.eval(fs.readFileSync(path.join(__dirname, '../assets/payments.js'), 'utf8'));
  page.window.eval(fs.readFileSync(path.join(__dirname, '../assets/variants.js'), 'utf8'));
  return page;
}
function type(window,input,value) {input.value=value;input.dispatchEvent(new window.Event('input',{bubbles:true}));}
function click(window,element) {assert.ok(element,'control must exist');element.dispatchEvent(new window.MouseEvent('click',{bubbles:true,cancelable:true}));}
function key(window,element,key) {element.dispatchEvent(new window.KeyboardEvent('keydown',{key,bubbles:true,cancelable:true}));}

domTest('tag entry accepts Enter, deduplicates Persian keyboard variants, removes chips and flushes pending text', async t=>{
  const page=dom();t.after(()=>page.window.close());const {window}=page,C=window.StoreControls;
  window.document.getElementById('app').innerHTML='<form>'+C.tags({name:'tags',label:'تگ‌ها',suggestions:['زمستان']})+'</form>';
  const form=window.document.querySelector('form');C.mount(form);const input=form.elements.tags,entry=form.querySelector('.ui-tag-entry input');
  let changes=0;input.addEventListener('change',()=>changes++);
  type(window,entry,'  پاييز  ');key(window,entry,'Enter');type(window,entry,'پاییز');key(window,entry,'Enter');
  assert.deepEqual(Array.from(C.tagValues(input)),['پاییز']);assert.equal(form.querySelectorAll('.ui-tag').length,1);
  type(window,entry,'تازه');assert.equal(C.validate(form),true);assert.deepEqual(Array.from(C.tagValues(input)),['پاییز','تازه']);
  click(window,form.querySelector('[data-remove-tag="0"]'));assert.deepEqual(Array.from(C.tagValues(input)),['تازه']);assert.ok(changes>=3);
});

domTest('searchable select updates the underlying form value and clears its invalid state', async t=>{
  const page=dom();t.after(()=>page.window.close());const {window}=page,C=window.StoreControls;
  window.document.getElementById('app').innerHTML='<form>'+C.select({name:'category',label:'دسته‌بندی',required:true,options:Array.from({length:10},(_,i)=>({value:'c'+i,label:i===6?'لباس مردانه':'دسته '+i}))})+'</form>';
  const form=window.document.querySelector('form');C.mount(form);const native=form.elements.category,trigger=form.querySelector('.ui-select-trigger');
  assert.equal(C.validate(form),false);assert.equal(window.document.activeElement,trigger);assert.equal(trigger.getAttribute('aria-invalid'),'true');
  click(window,trigger);const search=form.querySelector('.ui-select-popover input');type(window,search,'مردانه');assert.equal(form.querySelectorAll('[role=option]').length,1);
  key(window,search,'Enter');assert.equal(native.value,'c6');assert.equal(trigger.getAttribute('aria-expanded'),'false');assert.equal(trigger.hasAttribute('aria-invalid'),false);assert.equal(C.validate(form),true);
});

domTest('multiple select has chips and preserves native selected values without comma entry', async t=>{
  const page=dom();t.after(()=>page.window.close());const {window}=page,C=window.StoreControls;
  window.document.getElementById('app').innerHTML='<form>'+C.select({name:'categories',label:'دسته‌ها',multiple:true,options:[{value:'a',label:'زنانه'},{value:'b',label:'مردانه'}]})+'</form>';
  const form=window.document.querySelector('form');C.mount(form);click(window,form.querySelector('.ui-select-trigger'));
  click(window,form.querySelector('[data-value=a]'));click(window,form.querySelector('[data-value=b]'));
  assert.deepEqual(Array.from(form.elements.categories.selectedOptions).map(o=>o.value),['a','b']);assert.equal(form.querySelectorAll('.ui-select-chips .ui-tag').length,2);
  click(window,form.querySelector('[data-remove-option=a]'));assert.deepEqual(Array.from(form.elements.categories.selectedOptions).map(o=>o.value),['b']);
});

domTest('numeric controls accept Persian digits and reject fractional inventory before submission', async t=>{
  const page=dom();t.after(()=>page.window.close());const {window}=page,C=window.StoreControls;
  window.document.getElementById('app').innerHTML='<form>'+C.field({name:'stock',label:'موجودی',type:'number',required:true})+'</form>';
  const form=window.document.querySelector('form'),input=form.elements.stock;input.min='0';input.max='20';C.mount(form);
  type(window,input,'۱۲');assert.equal(input.value,'12');assert.equal(C.validate(form),true);
  type(window,input,'۱٫۵');assert.equal(C.validate(form),false);assert.match(input.validationMessage,/صحیح/);
  type(window,input,'۲۱');assert.equal(C.validate(form),false);type(window,input,'۳');assert.equal(C.validate(form),true);
});

function sample() {
  const products=Array.from({length:31},(_,i)=>({id:'p'+(i+1),slug:'product-'+(i+1),name:'محصول '+(i+1),category:'مردانه',categoryId:'c1',brand:'برند نمونه',brandId:'b1',tags:[],active:true,image:'/assets/test.jpg',images:[],specs:{},attachments:[],variants:[{id:'v'+(i+1),name:'پیش‌فرض',stock:5,price:100000,oldPrice:0}]}));
  const categories=[{id:'c1',name:'مردانه',slug:'men',parentId:null,active:true,position:0,revision:1,productCount:31}],brands=[{id:'b1',name:'برند نمونه',slug:'brand',active:true,position:0,revision:1,productCount:31}];
  const current={orders:3,paid:2,revenue:200000,discounts:0,visitors:10,views:20,adds:5,checkouts:3,aov:100000,conversion:66.7};
  return {products,categories,brands,report:{days:30,analyticsEnabled:true,current,previous:{...current,revenue:100000,paid:1},period:{from:'2026-11-01T00:00:00Z',to:'2026-11-23T10:00:00Z'},daily:[{date:'2026-11-20',revenue:0,paid:0},{date:'2026-11-21',revenue:200000,paid:2}],operations:{processing:2,shipped:1,returnsPending:0,activeProducts:31,outOfStock:0},topProducts:[],categories:[],gateways:[]}};
}
async function workspace(t,{hash='dashboard',route,role='seller',admin=false,emptyCategories=false,zeroSales=false,override,central=false}={}) {
  const page=dom('http://shoptest.localhost'+(route||'/'+(admin?'admin':'seller')+'#'+hash));t.after(()=>page.window.close());const {window}=page,data=sample(),requests=[];
  data.branding={name:'فروشگاه نمونه',logo:'/assets/logo.svg',theme:{primary:'#00bf6f',accent:'#ff752b'},shipping:850000,freeShipping:0,banners:[{id:'b1',alt:'بنر نخست',image:'/assets/banner1.jpg',mobileImage:'/assets/mobile1.jpg',href:'/shop',active:true},{id:'b2',alt:'بنر دوم',image:'/assets/banner2.jpg',href:'/shop',active:true}],deliveryMethods:[{id:'post',name:'پست استاندارد',kind:'shipping',fee:850000,freeAbove:0,enabled:true,provinces:[],cities:[],excludeProvinces:['بوشهر'],excludeCities:['ری'],regions:[{id:'tehran',name:'تهران',fee:500000,freeAbove:0,enabled:true,provinces:['تهران'],cities:[],excludeProvinces:[],excludeCities:[]}]}]};data.campaigns=[];data.adminSettings={name:'فروشگاه نمونه',modules:{analytics:true},gateways:[],enamadHtml:''};
  if(emptyCategories){data.categories=[];data.brands=[];}if(zeroSales){data.report.daily=data.report.daily.map(p=>({...p,revenue:0,paid:0}));data.report.current={...data.report.current,revenue:0,paid:0};}
  window.fetch=async(raw,options={})=>{
    const url=new URL(raw,'http://shoptest.localhost'),body=options.body?JSON.parse(options.body):undefined;requests.push({path:url.pathname,query:url.searchParams,body,options});
    let value;
    if(override){const answer=await override({url,body,options,data,requests});if(answer!==undefined)return answer;}
    if(url.pathname==='/api/session')value={user:{id:'seller',name:'فروشنده',phone:'+989120000101',role},csrf:'csrf-test',demo:true};
    else if(url.pathname==='/api/storefront')value={settings:{name:'فروشگاه نمونه',modules:{analytics:true,discounts:true,collections:true,attachments:false}}};
    else if(url.pathname==='/api/seller/dashboard')value=data.report;
    else if(url.pathname==='/api/seller/orders/page')value={orders:[],total:0,page:1,limit:Number(url.searchParams.get('limit')||25),hasMore:false};
    else if(url.pathname==='/api/seller/products/page'){
      const q=url.searchParams.get('q')||'',page=Number(url.searchParams.get('page')||1),items=data.products.filter(p=>p.name.includes(q));
      value={products:items.slice((page-1)*25,page*25),total:items.length,page,limit:25,hasMore:page*25<items.length};
    }
    else if(url.pathname==='/api/seller/products'&&body){data.lastProduct=body;value={ok:true};}
    else if(url.pathname==='/api/seller/products')value=data.products;
    else if(url.pathname==='/api/seller/categories'&&body){data.categories.push({...body,id:'new-category',revision:1,productCount:0});value=data.categories.at(-1);}
    else if(url.pathname==='/api/seller/categories')value=data.categories;
    else if(url.pathname==='/api/seller/brands')value=data.brands;
    else if(url.pathname==='/api/seller/branding'&&body){data.lastBranding=body;data.branding=body;value=body;}
    else if(url.pathname==='/api/seller/branding')value=data.branding;
    else if(url.pathname==='/api/seller/campaigns'&&body){data.lastCampaign=body;value=body;}
    else if(url.pathname==='/api/seller/campaigns')value=data.campaigns;
    else if(url.pathname==='/api/seller/catalog/facets')value={categories:data.categories.map(item=>item.name),tags:['زمستان','تازه']};
    else if(url.pathname==='/api/collections')value=[];
    else if(url.pathname==='/api/admin/settings'&&body){data.lastAdmin=body;data.adminSettings=body;value=body;}
    else if(url.pathname==='/api/admin/gateways/options')value=[{id:'zibal',name:'زیبال',available:true,credentialFields:['merchant']}];
    else if(url.pathname==='/api/admin/settings')value=data.adminSettings;
    else if(url.pathname==='/api/admin/integrations')value=[];
    else if(url.pathname==='/api/admin/order-notifications/status')value={pending:0,failed:0,sent:0};
    else throw new Error('Unexpected API '+url.pathname);
    return {ok:true,status:200,json:async()=>value};
  };
  if(central)window.Storefront={navigate:async href=>{if(!await window.StorePanel.canLeave())return false;window.history.pushState(null,'',href);await window.StorePanel.render();return true;}};
  window.eval(panel);if(central)await window.StorePanel.render();
  await until(()=>window.document.querySelector('.panel-heading h1')&&!window.document.querySelector('.panel-content[aria-busy=true]')||window.document.body.textContent.includes('به این بخش دسترسی ندارید'));
  return {page,window,data,requests};
}

domTest('new product is savable without category or brand and tag Enter never submits prematurely', async t=>{
  const {window,data,requests}=await workspace(t,{hash:'products',emptyCategories:true});
  click(window,window.document.querySelector('[data-panel-action=new-product]'));await until(()=>window.document.querySelector('#panel-dialog-form'));
  const form=window.document.querySelector('#panel-dialog-form');type(window,form.elements.name,'محصول بدون برند');const entry=form.querySelector('.ui-tag-entry input');type(window,entry,'تازه');key(window,entry,'Enter');
  assert.equal(requests.filter(r=>r.path==='/api/seller/products'&&r.body).length,0);
  form.dispatchEvent(new window.Event('submit',{bubbles:true,cancelable:true}));await until(()=>data.lastProduct&&window.document.querySelector('.panel-toast'));
  assert.equal(data.lastProduct.brandId,null);assert.equal(data.lastProduct.brand,'');assert.equal(data.lastProduct.categoryId,'');assert.deepEqual(data.lastProduct.tags,['تازه']);assert.match(data.lastProduct.slug,/^product-/);assert.equal(data.lastProduct.active,false);
  assert.equal(requests.find(r=>r.path==='/api/seller/products'&&r.body).options.headers['X-CSRF-Token'],'csrf-test');
});

domTest('existing product can clear brand and saves stock as a delta against loaded inventory', async t=>{
  const {window,data}=await workspace(t,{hash:'products'});click(window,window.document.querySelector('[data-panel-action=product][data-id=p1]'));await until(()=>window.document.querySelector('#panel-dialog-form'));
  const form=window.document.querySelector('#panel-dialog-form'),brand=form.elements.brandId;click(window,brand.nextElementSibling.querySelector('.ui-select-trigger'));click(window,brand.nextElementSibling.querySelector('[data-value=""]'));
  type(window,form.querySelector('[name=stock]'),'۱۰');form.dispatchEvent(new window.Event('submit',{bubbles:true,cancelable:true}));await until(()=>data.lastProduct&&window.document.querySelector('.panel-toast'));
  assert.equal(data.lastProduct.brandId,null);assert.equal(data.lastProduct.brand,'');assert.equal(data.lastProduct.variants[0].stock,10);assert.equal(data.lastProduct.variants[0].stockChange,5);
});

domTest('category create needs a normal name, generates a safe URL, and menu opens on mobile', async t=>{
  const {window,data}=await workspace(t,{hash:'categories',emptyCategories:true});window.innerWidth=390;window.dispatchEvent(new window.Event('resize'));await until(()=>window.document.querySelector('.panel-sidebar').hasAttribute('inert'));click(window,window.document.querySelector('[data-panel-action=toggle-menu]'));assert.equal(window.document.querySelector('.panel-mobile-menu').getAttribute('aria-expanded'),'true');
  click(window,window.document.querySelector('[data-panel-action=close-menu]'));assert.equal(window.document.querySelector('.panel-layout').classList.contains('menu-open'),false);
  click(window,window.document.querySelector('[data-panel-action=new-category]'));await until(()=>window.document.querySelector('#panel-dialog-form'));
  const form=window.document.querySelector('#panel-dialog-form');type(window,form.elements.name,'دسته‌بندی جدید');form.dispatchEvent(new window.Event('submit',{bubbles:true,cancelable:true}));await until(()=>data.categories.length===1&&window.document.querySelector('.panel-toast'));
  assert.equal(data.categories[0].name,'دسته‌بندی جدید');assert.match(data.categories[0].slug,/^category-[a-z0-9-]+$/);
});

domTest('seller list uses server pagination and debounced search rather than filtering a 500-product snapshot', async t=>{
  const {window,requests}=await workspace(t,{hash:'products'});assert.equal(window.document.querySelectorAll('#panel-products-list tbody tr').length,25);
  click(window,window.document.querySelector('[data-panel-action=list-next]'));await until(()=>window.document.querySelector('#panel-products-list')?.textContent.includes('محصول ۲۶')||window.document.querySelectorAll('#panel-products-list tbody tr').length===6);
  assert.ok(requests.some(r=>r.path==='/api/seller/products/page'&&r.query.get('page')==='2'));
  const input=window.document.getElementById('panel-product-query');type(window,input,'محصول 3');type(window,input,'محصول 31');await until(()=>requests.some(r=>r.query.get('q')==='محصول 31')&&window.document.querySelectorAll('#panel-products-list tbody tr').length===1);
  assert.equal(requests.filter(r=>r.path==='/api/seller/products'&&!r.body).length,0);assert.equal(window.document.activeElement===input||input.isConnected,true);
});

domTest('complement picker shows names, resolves saved selections beyond the current page, and searches the full seller catalog',async t=>{
  const {window,data,requests}=await workspace(t,{hash:'products'});data.products[0].complementProductIds=['p31'];
  click(window,window.document.querySelector('[data-panel-action=product][data-id=p1]'));await until(()=>window.document.querySelector('#panel-dialog-form'));
  const form=window.document.querySelector('#panel-dialog-form'),select=form.elements.complementProductIds,wrapper=select.nextElementSibling;
  await until(()=>wrapper.querySelector('.ui-select-chips').textContent.includes('محصول 31'));
  assert.equal(select.multiple,true);assert.equal([...select.options].some(option=>option.value==='p1'),false);assert.equal(wrapper.querySelector('.ui-select-chips').textContent.includes('p31'),false);
  assert.equal(window.document.querySelector('.panel-modal-backdrop').dataset.dirty,'0','resolving product names must not edit the form');
  assert.ok(requests.some(request=>request.path==='/api/seller/products'&&request.query.get('ids')==='p31'));
  click(window,wrapper.querySelector('.ui-select-trigger'));const search=wrapper.querySelector('input[type=search]');type(window,search,'محصول 30');
  await until(()=>requests.some(request=>request.path==='/api/seller/products/page'&&request.query.get('q')==='محصول 30')&&wrapper.querySelector('[data-value=p30]'));
  assert.match(wrapper.querySelector('[data-value=p30]').textContent,/محصول 30/);click(window,wrapper.querySelector('[data-value=p30]'));
  assert.deepEqual([...select.selectedOptions].map(option=>option.value),['p31','p30']);
  form.dispatchEvent(new window.Event('submit',{bubbles:true,cancelable:true}));await until(()=>data.lastProduct&&window.document.querySelector('.panel-toast'));
  assert.deepEqual(data.lastProduct.complementProductIds,['p31','p30']);
});

domTest('complement picker limits selections to twelve and allows replacing a chosen product',async t=>{
  const {window,data}=await workspace(t,{hash:'products'});data.products[0].complementProductIds=Array.from({length:12},(_,i)=>'p'+(i+2));
  click(window,window.document.querySelector('[data-panel-action=product][data-id=p1]'));await until(()=>window.document.querySelector('#panel-dialog-form'));
  const select=window.document.querySelector('#panel-dialog-form').elements.complementProductIds,wrapper=select.nextElementSibling;
  await until(()=>select.closest('.panel-field').querySelector('[role=status]')&&!select.closest('.panel-field').querySelector('[role=status]').textContent.includes('در حال جستجو'));
  click(window,wrapper.querySelector('.ui-select-trigger'));click(window,wrapper.querySelector('[data-value=p14]'));
  assert.equal(select.selectedOptions.length,12);assert.equal([...select.selectedOptions].some(option=>option.value==='p14'),false);assert.match(select.closest('.panel-field').textContent,/حداکثر ۱۲/);
  click(window,wrapper.querySelector('[data-remove-option=p2]'));click(window,wrapper.querySelector('[data-value=p14]'));
  assert.equal(select.selectedOptions.length,12);assert.equal([...select.selectedOptions].some(option=>option.value==='p14'),true);assert.equal([...select.selectedOptions].some(option=>option.value==='p2'),false);
});

domTest('all-zero sales shows a useful empty state and period changes request new server aggregates', async t=>{
  const {window,requests}=await workspace(t,{zeroSales:true});assert.match(window.document.querySelector('.panel-content').textContent,/در این بازه فروش پرداخت‌شده‌ای ندارید/);assert.equal(window.document.querySelector('[data-report-chart] svg[aria-label="فروش روزانه به تومان"]'),null);
  click(window,window.document.querySelector('[data-panel-action=set-period][data-days="7"]'));await until(()=>requests.some(r=>r.path==='/api/seller/dashboard'&&r.query.get('days')==='7')&&!window.document.querySelector('.panel-content[aria-busy=true]'));
  assert.ok(requests.some(r=>r.path==='/api/seller/orders/page'&&r.query.get('limit')==='6'));
});

domTest('opening a select to search does not create an unsaved-change warning, editing a field does', async t=>{
  const {window}=await workspace(t,{hash:'products'});click(window,window.document.querySelector('[data-panel-action=product][data-id=p1]'));await until(()=>window.document.querySelector('#panel-dialog-form'));
  let form=window.document.querySelector('#panel-dialog-form'),select=form.elements.brandId;click(window,select.nextElementSibling.querySelector('.ui-select-trigger'));type(window,select.nextElementSibling.querySelector('input[type=search]'),'نمونه');key(window,select.nextElementSibling.querySelector('input[type=search]'),'Escape');click(window,window.document.querySelector('.panel-modal-close'));
  assert.equal(window.document.querySelector('.panel-dirty-confirm'),null);assert.equal(window.document.querySelector('#panel-dialog-form'),null);
  click(window,window.document.querySelector('[data-panel-action=product][data-id=p1]'));await until(()=>window.document.querySelector('#panel-dialog-form'));form=window.document.querySelector('#panel-dialog-form');type(window,form.elements.name,'نام جدید');click(window,window.document.querySelector('.panel-modal-close'));assert.ok(window.document.querySelector('.panel-dirty-confirm'));
});

domTest('private admin configuration is never requested by a seller denied the admin panel', async t=>{
  const {window,requests}=await workspace(t,{admin:true,role:'seller'});assert.match(window.document.body.textContent,/به این بخش دسترسی ندارید/);assert.equal(requests.some(r=>r.path.startsWith('/api/admin/')),false);
});

domTest('select near a modal footer flips above its anchor instead of clipping the options', async t=>{
  const page=dom();t.after(()=>page.window.close());const {window}=page,C=window.StoreControls;
  window.document.getElementById('app').innerHTML='<div class="panel-modal-body"><form>'+C.select({name:'match',label:'شرط تطبیق',options:[{value:'all',label:'همه شرط‌ها'},{value:'any',label:'یکی از شرط‌ها'}],value:'all'})+'</form></div>';
  const boundary=window.document.querySelector('.panel-modal-body');boundary.getBoundingClientRect=()=>({top:100,bottom:600});C.mount(boundary);const wrapper=boundary.querySelector('.ui-select');wrapper.getBoundingClientRect=()=>({top:500,bottom:546});
  click(window,wrapper.querySelector('.ui-select-trigger'));assert.equal(wrapper.querySelector('.ui-select-popover').style.top,'auto');assert.match(wrapper.querySelector('.ui-select-popover').style.bottom,/100%/);assert.ok(parseFloat(wrapper.querySelector('.ui-select-popover').style.maxHeight)<=392);
});

domTest('failed list request exposes retry, then shows a loading state until the recovery response arrives', async t=>{
  let attempts=0,finish;
  const {window,data}=await workspace(t,{hash:'products',override:({url})=>{
    if(url.pathname!=='/api/seller/products/page')return;
    if(++attempts===1)return {ok:false,status:503,json:async()=>({error:'دریافت محصولات ممکن نشد'})};
    return new Promise(resolve=>finish=resolve);
  }});
  assert.match(window.document.querySelector('.panel-content').textContent,/دریافت محصولات ممکن نشد/);click(window,window.document.querySelector('[data-panel-action=reload]'));await until(()=>finish);assert.equal(window.document.querySelector('.panel-content').getAttribute('aria-busy'),'true');
  finish({ok:true,status:200,json:async()=>({products:data.products.slice(0,25),total:31,page:1,limit:25,hasMore:true})});await until(()=>window.document.querySelectorAll('#panel-products-list tbody tr').length===25);assert.equal(window.document.querySelector('.panel-content').hasAttribute('aria-busy'),false);
});

domTest('closed mobile drawer is inert, open drawer traps Tab, Escape returns focus and desktop restores navigation', async t=>{
  const {window}=await workspace(t);const doc=window.document,sidebar=doc.querySelector('.panel-sidebar'),main=doc.querySelector('.panel-main'),toggle=doc.querySelector('.panel-mobile-menu');
  window.innerWidth=390;window.dispatchEvent(new window.Event('resize'));await until(()=>sidebar.hasAttribute('inert'));
  assert.equal(sidebar.getAttribute('aria-hidden'),'true');assert.equal(main.hasAttribute('inert'),false);
  click(window,toggle);assert.equal(sidebar.hasAttribute('inert'),false);assert.equal(sidebar.hasAttribute('aria-hidden'),false);assert.equal(main.hasAttribute('inert'),true);assert.equal(sidebar.getAttribute('aria-modal'),'true');
  const links=Array.from(sidebar.querySelectorAll('a'));for(const link of links)link.getClientRects=()=>[{}];assert.equal(doc.activeElement,links[0]);
  links.at(-1).focus();key(window,links.at(-1),'Tab');assert.equal(doc.activeElement,links[0]);
  links[0].dispatchEvent(new window.KeyboardEvent('keydown',{key:'Tab',shiftKey:true,bubbles:true,cancelable:true}));assert.equal(doc.activeElement,links.at(-1));
  key(window,links.at(-1),'Escape');assert.equal(sidebar.hasAttribute('inert'),true);assert.equal(main.hasAttribute('inert'),false);assert.equal(doc.activeElement,toggle);
  window.innerWidth=1280;window.dispatchEvent(new window.Event('resize'));await until(()=>!sidebar.hasAttribute('inert'));assert.equal(sidebar.hasAttribute('aria-hidden'),false);assert.equal(toggle.getAttribute('aria-expanded'),'false');assert.equal(sidebar.hasAttribute('aria-modal'),false);
});

domTest('draft products offer editing without a public view link that would return not found', async t=>{
  const {window}=await workspace(t,{hash:'products',override:({data})=>{data.products[0].active=false;}});
  const draft=window.document.querySelector('[data-panel-action=product][data-id=p1]').closest('tr'),published=window.document.querySelector('[data-panel-action=product][data-id=p2]').closest('tr');
  assert.match(draft.textContent,/پیش‌نویس/);assert.ok(draft.querySelector('[data-panel-action=product]'));assert.equal(draft.querySelector('a[href^="/products/"]'),null);assert.ok(published.querySelector('a[href="/products/product-2"]'));
});

domTest('panel navigation uses real paths and active links without replacing the document', async t=>{
  const {window,requests}=await workspace(t,{route:'/seller/products?page=2'}),doc=window.document;
  assert.equal(window.location.hash,'');assert.equal(doc.querySelector('.panel-nav a[aria-current=page]').getAttribute('href'),'/seller/products');
  assert.equal(doc.querySelectorAll('#panel-products-list tbody tr').length,6);
  click(window,doc.querySelector('[data-panel-route=categories]'));
  await until(()=>window.location.pathname==='/seller/categories'&&!doc.querySelector('.panel-content[aria-busy=true]'));
  assert.equal(window.document,doc);assert.equal(doc.querySelector('.panel-nav a[aria-current=page]').getAttribute('href'),'/seller/categories');
  assert.equal(doc.querySelectorAll('.panel-nav a[href^="#"]').length,0);
  assert.ok(requests.some(request=>request.path==='/api/seller/categories'));
});

domTest('central route lifecycle boots once and dirty navigation can be canceled or discarded',async t=>{
  const {window,requests}=await workspace(t,{route:'/seller/products',central:true});const doc=window.document;
  assert.equal(requests.filter(request=>request.path==='/api/session').length,1);
  click(window,doc.querySelector('[data-panel-action=new-product]'));await until(()=>doc.querySelector('#panel-dialog-form'));
  type(window,doc.querySelector('[name=name]'),'محصول ویرایش‌شده');
  const canceled=window.StorePanel.canLeave(),same=window.StorePanel.canLeave();assert.equal(canceled,same);click(window,doc.querySelector('[data-stay-route]'));assert.equal(await canceled,false);assert.ok(doc.querySelector('.panel-modal'));
  const accepted=window.StorePanel.canLeave();click(window,doc.querySelector('[data-leave-route]'));assert.equal(await accepted,true);assert.equal(doc.querySelector('.panel-modal'),null);
  await window.Storefront.navigate('/seller/categories');assert.equal(window.location.pathname,'/seller/categories');assert.equal(doc.querySelector('.panel-nav a[aria-current=page]').dataset.panelRoute,'categories');
  const before=requests.filter(request=>['/api/session','/api/storefront'].includes(request.path)).length;await window.StorePanel.render({session:{user:{id:'seller',role:'seller'},csrf:'csrf-test',demo:true},settings:{name:'فروشگاه نمونه',modules:{}}});assert.equal(requests.filter(request=>['/api/session','/api/storefront'].includes(request.path)).length,before);
  window.StorePanel.leave();assert.equal(doc.body.classList.contains('panel-mode'),false);
});

domTest('taxonomy list shows image thumbnails and keeps a labeled fallback when no image exists',async t=>{
  const {window}=await workspace(t,{route:'/seller/categories',override:({data})=>{data.categories[0].image='/assets/category.jpg';}});
  const art=window.document.querySelector('.panel-taxonomy-art');assert.ok(art);assert.equal(art.querySelector('img').getAttribute('src'),'/assets/category.jpg');
  art.querySelector('img').dispatchEvent(new window.Event('error'));assert.equal(art.querySelector('img').hidden,true);assert.match(art.textContent,/م/);
});

domTest('branding starts as compact rows and saving one banner preserves untouched identity and mobile art',async t=>{
  const {window,data}=await workspace(t,{route:'/seller/branding'}),doc=window.document;
  assert.equal(doc.querySelectorAll('.panel-branding-section[open],.panel-banner[open]').length,0);assert.equal(doc.querySelectorAll('.panel-banner-summary .panel-banner-thumb img').length,2);
  const banner=doc.querySelector('[data-promo-banner]');click(window,banner.querySelector('summary'));assert.equal(banner.open,true);
  type(window,banner.querySelector('[name=bannerAlt]'),'بنر ویرایش‌شده');
  doc.querySelector('#panel-branding-form').dispatchEvent(new window.Event('submit',{bubbles:true,cancelable:true}));await until(()=>data.lastBranding&&doc.querySelector('.panel-toast'));
  assert.equal(data.lastBranding.banners[0].alt,'بنر ویرایش‌شده');assert.equal(data.lastBranding.banners[0].mobileImage,'/assets/mobile1.jpg');assert.equal(data.lastBranding.banners[1].alt,'بنر دوم');assert.equal(data.lastBranding.logo,'/assets/logo.svg');assert.equal(data.lastBranding.theme.primary,'#00bf6f');
});

domTest('page form unsaved changes are guarded without treating selector searches as edits',async t=>{
  const {window}=await workspace(t,{route:'/seller/branding',central:true}),doc=window.document;
  const banner=doc.querySelector('[data-promo-banner]');banner.open=true;const select=banner.querySelector('select'),trigger=select.nextElementSibling.querySelector('.ui-select-trigger');click(window,trigger);
  const search=select.nextElementSibling.querySelector('input[type=search]');type(window,search,'خانه');key(window,search,'Escape');assert.equal(window.StorePanel.canLeave(),true);
  type(window,banner.querySelector('[name=bannerAlt]'),'تغییر ذخیره‌نشده');const decision=window.StorePanel.canLeave();assert.ok(decision instanceof window.Promise);key(window,doc.activeElement,'Escape');assert.equal(await decision,false);assert.equal(banner.querySelector('[name=bannerAlt]').value,'تغییر ذخیره‌نشده');
});

domTest('campaign submits category and tag targets while preserving explicit UTC dates',async t=>{
  const {window,data}=await workspace(t,{route:'/seller/campaigns'}),doc=window.document;click(window,doc.querySelector('[data-panel-action=new-campaign]'));await until(()=>doc.querySelector('#panel-dialog-form'));
  const form=doc.querySelector('#panel-dialog-form');type(window,form.elements.name,'تخفیف زمستان');type(window,form.elements.code,'WINTER');
  assert.equal(form.elements.startsAt.type,'text');assert.equal(form.elements.startsAt.dataset.dateKind,'datetime');assert.match(form.elements.startsAt.value,/Z$/);
  const category=form.elements.campaignCategories;click(window,category.nextElementSibling.querySelector('.ui-select-trigger'));click(window,category.nextElementSibling.querySelector('[data-value="مردانه"]'));
  const entry=form.elements.campaignTags.nextElementSibling.querySelector('.ui-tag-entry input');type(window,entry,'زمستان');key(window,entry,'Enter');
  type(window,form.elements.startsAt,'2030-02-20T08:30:00.000Z');type(window,form.elements.endsAt,'2030-02-21T08:30:00.000Z');
  form.dispatchEvent(new window.Event('submit',{bubbles:true,cancelable:true}));await until(()=>data.lastCampaign&&doc.querySelector('.panel-toast'));
  assert.deepEqual(data.lastCampaign.categories,['مردانه']);assert.deepEqual(data.lastCampaign.tags,['زمستان']);assert.equal(data.lastCampaign.startsAt,'2030-02-20T08:30:00.000Z');assert.equal(data.lastCampaign.endsAt,'2030-02-21T08:30:00.000Z');
});

domTest('delivery edits include exclusions and ordered region fee overrides in IRR',async t=>{
  const {window,data}=await workspace(t,{route:'/seller/delivery'}),doc=window.document,method=doc.querySelector('[data-delivery-method]');assert.equal(method.open,false);method.open=true;
  const excluded=method.querySelector('[name=excludeProvinces]');assert.deepEqual(Array.from(excluded.selectedOptions).map(option=>option.value),['بوشهر']);
  click(window,method.querySelector('[data-panel-action=add-region]'));await until(()=>method.querySelectorAll('[data-delivery-region]').length===2);
  const fresh=method.querySelectorAll('[data-delivery-region]')[1];assert.equal(fresh.open,true);type(window,fresh.querySelector('[name=regionName]'),'گیلان');type(window,fresh.querySelector('[name=regionFee]'),'۱۵۰۰۰۰');type(window,fresh.querySelector('[name=regionFreeAbove]'),'۲۰۰۰۰۰۰');
  const provinces=fresh.querySelector('[name=regionProvinces]');click(window,provinces.nextElementSibling.querySelector('.ui-select-trigger'));click(window,provinces.nextElementSibling.querySelector('[data-value="گیلان"]'));
  const entry=fresh.querySelector('[name=regionExcludeCities]').nextElementSibling.querySelector('.ui-tag-entry input');type(window,entry,'رشت');key(window,entry,'Enter');click(window,fresh.querySelector('[data-panel-action=region-up]'));
  assert.equal(method.querySelector('[data-delivery-region]'),fresh);doc.querySelector('#panel-delivery-form').dispatchEvent(new window.Event('submit',{bubbles:true,cancelable:true}));await until(()=>data.lastBranding&&doc.querySelector('.panel-toast'));
  const result=data.lastBranding.deliveryMethods[0];assert.deepEqual(result.excludeProvinces,['بوشهر']);assert.deepEqual(result.excludeCities,['ری']);assert.equal(result.regions[0].name,'گیلان');assert.equal(result.regions[0].fee,1500000);assert.equal(result.regions[0].freeAbove,20000000);assert.deepEqual(result.regions[0].provinces,['گیلان']);assert.deepEqual(result.regions[0].excludeCities,['رشت']);assert.equal(result.regions[1].id,'tehran');
});

domTest('Enamad is an admin-only editor and invalid HTML errors preserve the draft',async t=>{
  let rejects=true;const {window,data,requests}=await workspace(t,{route:'/admin/trust',admin:true,role:'admin',override:({url,body})=>{if(url.pathname==='/api/admin/settings'&&body&&rejects)return {ok:false,status:400,json:async()=>({error:'کد نماد معتبر نیست'})};}}),doc=window.document;
  const form=doc.querySelector('#panel-trust-form');assert.ok(form);assert.equal(doc.querySelector('.panel-nav a[aria-current=page]').getAttribute('href'),'/admin/trust');type(window,form.elements.enamadHtml,'<script>bad()</script>');form.dispatchEvent(new window.Event('submit',{bubbles:true,cancelable:true}));await until(()=>doc.querySelector('.panel-alert-anchor'));assert.match(doc.querySelector('.panel-alert-anchor').textContent,/کد نماد معتبر نیست/);assert.equal(form.elements.enamadHtml.value,'<script>bad()</script>');assert.equal(data.lastAdmin,undefined);
  rejects=false;type(window,form.elements.enamadHtml,'<a href="https://trustseal.enamad.ir/?id=1"><img src="https://trustseal.enamad.ir/logo.aspx?id=1"></a>');form.dispatchEvent(new window.Event('submit',{bubbles:true,cancelable:true}));await until(()=>data.lastAdmin&&doc.querySelector('.panel-enamad-preview'));assert.match(data.lastAdmin.enamadHtml,/trustseal/);assert.equal(doc.querySelector('.panel-enamad-preview').getAttribute('sandbox'),'');assert.ok(requests.some(request=>request.path==='/api/admin/settings'&&request.body));
});

domTest('pending saves block navigation and GET cancellation never cancels a mutation or removes its form',async t=>{
  let finish,mutationOptions;
  const {window,requests}=await workspace(t,{route:'/seller/products',override:({url,body,options})=>{if(url.pathname==='/api/seller/products'&&body){mutationOptions=options;return new Promise(resolve=>{finish=resolve});}}}),doc=window.document;
  click(window,doc.querySelector('[data-panel-action=new-product]'));await until(()=>doc.querySelector('#panel-dialog-form'));const form=doc.querySelector('#panel-dialog-form');type(window,form.elements.name,'محصول در حال ذخیره');form.dispatchEvent(new window.Event('submit',{bubbles:true,cancelable:true}));await until(()=>finish);
  assert.equal(window.StorePanel.canLeave(),false);window.StorePanel.abort();assert.equal(mutationOptions.signal,undefined);assert.equal(doc.querySelector('#panel-dialog-form'),form);assert.equal(form.getAttribute('aria-busy'),'true');
  finish({ok:true,status:200,json:async()=>({ok:true})});await until(()=>doc.querySelector('.panel-toast')&&!doc.querySelector('.panel-modal'));assert.equal(requests.filter(request=>request.path==='/api/seller/products'&&request.body).length,1);
});

domTest('committing a same-panel SPA route closes an untouched modal instead of leaving it above the new page',async t=>{
  const {window}=await workspace(t,{route:'/seller/products',central:true}),doc=window.document;
  click(window,doc.querySelector('[data-panel-action=new-product]'));await until(()=>doc.querySelector('.panel-modal'));
  assert.equal(window.StorePanel.canLeave(),true);await window.Storefront.navigate('/seller/categories');
  assert.equal(doc.querySelector('.panel-modal-backdrop'),null);assert.equal(doc.body.style.overflow,'');assert.equal(window.location.pathname,'/seller/categories');assert.equal(doc.querySelector('.panel-nav a[aria-current=page]').dataset.panelRoute,'categories');
});

domTest('campaign category selection deduplicates normalized ZWNJ and Arabic keyboard variants and survives saving',async t=>{
  for(const [label,normalized]of [['نیم‌تنه','نیم تنه'],['كيف‌دستي','کیف دستی']]){
    const {window,data}=await workspace(t,{route:'/seller/campaigns',override:({data})=>{data.categories=[{id:'c1',name:label,slug:'clothes',active:true}];data.campaigns=[{id:'campaign1',name:'تخفیف پوشاک',code:'BAG',kind:'percent',value:10,startsAt:'2030-02-20T08:30:00.000Z',endsAt:'',categories:[normalized],tags:[],products:[],phones:[]}];}}),doc=window.document;
    click(window,doc.querySelector('[data-panel-action=campaign]'));await until(()=>doc.querySelector('#panel-dialog-form'));
    const form=doc.querySelector('#panel-dialog-form'),select=form.elements.campaignCategories;
    assert.equal(select.options.length,1);assert.equal(select.selectedOptions.length,1);assert.equal(select.value,normalized);assert.equal(select.selectedOptions[0].textContent,label);
    form.dispatchEvent(new window.Event('submit',{bubbles:true,cancelable:true}));await until(()=>data.lastCampaign&&doc.querySelector('.panel-toast'));
    assert.deepEqual(data.lastCampaign.categories,[normalized]);
  }
});


domTest('admin notification setup preserves a blank saved token and signed group IDs beyond Number precision',async t=>{
  const {window,data,requests}=await workspace(t,{route:'/admin/integrations',admin:true,role:'admin',override:({data})=>{if(!data.adminSettings.orderNotifications)data.adminSettings.orderNotifications={enabled:true,provider:'telegram',groupId:'-9007199254740993',configured:true,botToken:'must-never-be-rendered'};}}),doc=window.document,form=doc.querySelector('#panel-integrations-form');
  assert.equal(form.elements.orderNotificationsGroupId.value,'-9007199254740993');assert.equal(form.elements.orderNotificationsBotToken.type,'password');assert.equal(form.elements.orderNotificationsBotToken.value,'');assert.equal(doc.body.innerHTML.includes('must-never-be-rendered'),false);assert.equal(form.querySelector('#order-notification-settings').open,false);
  const provider=form.elements.orderNotificationsProvider;assert.ok(provider.classList.contains('ui-native-select'));click(window,provider.nextElementSibling.querySelector('.ui-select-trigger'));click(window,provider.nextElementSibling.querySelector('[data-value="bale"]'));assert.equal(form.elements.orderNotificationsBotToken.required,true);click(window,provider.nextElementSibling.querySelector('.ui-select-trigger'));click(window,provider.nextElementSibling.querySelector('[data-value="telegram"]'));assert.equal(form.elements.orderNotificationsBotToken.required,false);
  type(window,form.elements.orderNotificationsGroupId,'−۹۰۰۷۱۹۹۲۵۴۷۴۰۹۹۳');assert.equal(form.elements.orderNotificationsGroupId.value,'-9007199254740993');form.dispatchEvent(new window.Event('submit',{bubbles:true,cancelable:true}));await until(()=>data.lastAdmin&&doc.querySelector('.panel-toast'));
  assert.equal(data.lastAdmin.orderNotifications.provider,'telegram');assert.equal(data.lastAdmin.orderNotifications.groupId,'-9007199254740993');assert.equal(typeof data.lastAdmin.orderNotifications.groupId,'string');assert.equal(data.lastAdmin.orderNotifications.botToken,'');assert.equal(data.lastAdmin.orderNotifications.clearToken,false);assert.equal(data.lastAdmin.orderNotifications.enabled,true);assert.equal(form.elements.orderNotificationsBotToken.value,'');assert.ok(requests.some(request=>request.path==='/api/admin/order-notifications/status'));
});

domTest('new notification setup validates required token and group only when enabled and keeps failed drafts',async t=>{
  const {window,data,requests}=await workspace(t,{route:'/admin/integrations',admin:true,role:'admin'}),doc=window.document,form=doc.querySelector('#panel-integrations-form'),enabled=form.elements.orderNotificationsEnabled;
  assert.equal(form.elements.orderNotificationsBotToken.required,false);enabled.checked=true;enabled.dispatchEvent(new window.Event('change',{bubbles:true}));assert.equal(form.elements.orderNotificationsBotToken.required,true);assert.equal(form.elements.orderNotificationsGroupId.required,true);
  type(window,form.elements.orderNotificationsGroupId,'-1001234567890');form.dispatchEvent(new window.Event('submit',{bubbles:true,cancelable:true}));await new Promise(resolve=>setTimeout(resolve,15));assert.equal(data.lastAdmin,undefined);assert.equal(requests.some(request=>request.path==='/api/admin/settings'&&request.body),false);assert.equal(form.elements.orderNotificationsGroupId.value,'-1001234567890');assert.equal(form.elements.orderNotificationsBotToken.getAttribute('aria-invalid'),'true');
  const provider=form.elements.orderNotificationsProvider;click(window,provider.nextElementSibling.querySelector('.ui-select-trigger'));click(window,provider.nextElementSibling.querySelector('[data-value="bale"]'));type(window,form.elements.orderNotificationsBotToken,'123456789:abcdefghijklmnopqrstuvwxyzABCDE');form.dispatchEvent(new window.Event('submit',{bubbles:true,cancelable:true}));await until(()=>data.lastAdmin&&doc.querySelector('.panel-toast'));assert.equal(data.lastAdmin.orderNotifications.botToken,'123456789:abcdefghijklmnopqrstuvwxyzABCDE');assert.equal(data.lastAdmin.orderNotifications.provider,'bale');
});

domTest('clearing a saved notification token requires disabling sending and status retries preserve form drafts',async t=>{
  let statusCalls=0;const {window,data}=await workspace(t,{route:'/admin/integrations',admin:true,role:'admin',override:({url,data})=>{if(!data.adminSettings.orderNotifications)data.adminSettings.orderNotifications={enabled:true,provider:'telegram',groupId:'-1001234567890',configured:true};if(url.pathname==='/api/admin/order-notifications/status'&&++statusCalls===1)return {ok:false,status:503,json:async()=>({error:'secret provider URL must not be rendered'})};}}),doc=window.document,form=doc.querySelector('#panel-integrations-form');
  assert.match(doc.querySelector('#panel-notification-status').textContent,/وضعیت ارسال‌ها دریافت نشد/);assert.equal(doc.body.textContent.includes('secret provider URL'),false);type(window,form.elements.orderNotificationsGroupId,'-1009999999999');click(window,doc.querySelector('[data-panel-action=retry-notification-status]'));await until(()=>doc.querySelector('.panel-notification-counts'));assert.equal(form.elements.orderNotificationsGroupId.value,'-1009999999999');assert.equal(data.lastAdmin,undefined);
  const clear=form.elements.orderNotificationsClearToken;clear.checked=true;clear.dispatchEvent(new window.Event('change',{bubbles:true}));form.dispatchEvent(new window.Event('submit',{bubbles:true,cancelable:true}));await new Promise(resolve=>setTimeout(resolve,15));assert.equal(data.lastAdmin,undefined);assert.match(clear.validationMessage,/غیرفعال/);
  form.elements.orderNotificationsEnabled.checked=false;form.elements.orderNotificationsEnabled.dispatchEvent(new window.Event('change',{bubbles:true}));assert.equal(clear.hasAttribute('aria-invalid'),false);form.dispatchEvent(new window.Event('submit',{bubbles:true,cancelable:true}));await until(()=>data.lastAdmin&&doc.querySelector('.panel-toast'));assert.equal(data.lastAdmin.orderNotifications.clearToken,true);assert.equal(data.lastAdmin.orderNotifications.enabled,false);
});

domTest('notification delivery failures show safe useful status and open the configuration editor',async t=>{
  const {window}=await workspace(t,{route:'/admin/integrations',admin:true,role:'admin',override:({url,data})=>{if(!data.adminSettings.orderNotifications)data.adminSettings.orderNotifications={enabled:true,provider:'bale',groupId:'-1001234567890',configured:true};if(url.pathname==='/api/admin/order-notifications/status')return {ok:true,status:200,json:async()=>({pending:3,failed:2,sent:8,lastSentAt:'2026-11-23T12:00:00Z',lastErrorCode:'forbidden'})};}}),doc=window.document,details=doc.querySelector('#order-notification-settings');
  assert.equal(details.open,false);assert.match(doc.querySelector('#panel-notification-status').textContent,/مجوز بات/);assert.match(doc.querySelector('#panel-notification-status').textContent,/۸/);click(window,doc.querySelector('[data-panel-action=edit-notifications]'));assert.equal(details.open,true);assert.equal(doc.activeElement.name,'orderNotificationsBotToken');assert.equal(doc.querySelector('[data-panel-action=send-test]'),null);
});

domTest('sellers never request or render notification credentials and group configuration',async t=>{
  const {window,requests}=await workspace(t,{route:'/seller/dashboard'});assert.equal(window.document.querySelector('[name=orderNotificationsBotToken]'),null);assert.equal(window.document.querySelector('[name=orderNotificationsGroupId]'),null);assert.equal(requests.some(request=>request.path.startsWith('/api/admin/')),false);
});

const linkedOrder={id:'53d3218d-ab38-4d7a-9886-6f99103dfed6',createdAt:'2026-11-23T12:00:00Z',paymentStatus:'pending',status:'awaiting_payment',gateway:'zibal',address:{name:'خریدار نمونه',city:'تهران',province:'تهران',postal:'1234567890'},quote:{total:250000,subtotal:250000,shipping:0,discount:0,lines:[{name:'محصول سفارش خارج صفحه',variant:'سایز M',quantity:1,price:250000}]}};

domTest('notification order deep-link fetches details outside the first page and does not reopen after closing and paging',async t=>{
  const {window,requests}=await workspace(t,{route:'/seller/orders?order='+linkedOrder.id,override:({url})=>{
    if(url.pathname==='/api/seller/orders/'+linkedOrder.id)return {ok:true,status:200,json:async()=>linkedOrder};
    if(url.pathname==='/api/seller/orders/page')return {ok:true,status:200,json:async()=>({orders:[],total:26,page:Number(url.searchParams.get('page')||1),hasMore:url.searchParams.get('page')!=='2'})};
  }}),doc=window.document;await until(()=>doc.querySelector('#panel-modal-title')?.textContent==='سفارش '+linkedOrder.id.slice(0,8));assert.match(doc.querySelector('.panel-modal-body').textContent,/محصول سفارش خارج صفحه/);assert.equal(doc.querySelectorAll('#panel-orders-list tbody tr').length,0);assert.equal(requests.filter(request=>request.path==='/api/seller/orders/'+linkedOrder.id).length,1);
  click(window,doc.querySelector('.panel-modal-close'));click(window,doc.querySelector('[data-panel-action=list-next]'));await until(()=>requests.some(request=>request.path==='/api/seller/orders/page'&&request.query.get('page')==='2')&&!doc.querySelector('#panel-orders-list[aria-busy=true]'));assert.equal(doc.querySelector('.panel-modal'),null);assert.equal(requests.filter(request=>request.path==='/api/seller/orders/'+linkedOrder.id).length,1);assert.equal(window.location.hash,'');
});

domTest('missing linked orders have a useful recovery action without showing private server errors',async t=>{
  const {window}=await workspace(t,{route:'/seller/orders?order='+linkedOrder.id,override:({url})=>{if(url.pathname==='/api/seller/orders/'+linkedOrder.id)return {ok:false,status:404,json:async()=>({error:'internal secret diagnostic'})};}}),doc=window.document;await until(()=>doc.querySelector('#panel-modal-title')?.textContent==='سفارش پیدا نشد');assert.equal(doc.body.textContent.includes('internal secret diagnostic'),false);assert.equal(doc.querySelector('.panel-modal-body a').getAttribute('href'),'/seller/orders');assert.equal(doc.querySelector('[data-panel-action=retry-order-link]'),null);
});

domTest('a failed linked-order request can retry and closing its loading modal prevents a late reopen',async t=>{
  let reads=0,finish;const {window}=await workspace(t,{route:'/seller/orders?order='+linkedOrder.id,override:({url})=>{if(url.pathname==='/api/seller/orders/'+linkedOrder.id){reads++;if(reads===1)return {ok:false,status:503,json:async()=>({error:'private provider detail'})};return new Promise(resolve=>{finish=()=>resolve({ok:true,status:200,json:async()=>linkedOrder})});}}}),doc=window.document;await until(()=>doc.querySelector('[data-panel-action=retry-order-link]'));assert.equal(doc.body.textContent.includes('private provider detail'),false);click(window,doc.querySelector('[data-panel-action=retry-order-link]'));await until(()=>finish);assert.match(doc.querySelector('#panel-modal-title').textContent,/دریافت جزئیات/);click(window,doc.querySelector('.panel-modal-close'));finish();await new Promise(resolve=>setTimeout(resolve,20));assert.equal(doc.querySelector('.panel-modal'),null);assert.equal(reads,2);
});


domTest('clicking integrations Save focuses the first invalid notification field and expands its editor without a native-validation trap',async t=>{
  const {window,data,requests}=await workspace(t,{route:'/admin/integrations',admin:true,role:'admin'}),doc=window.document,form=doc.querySelector('#panel-integrations-form'),details=doc.querySelector('#order-notification-settings'),save=form.querySelector('button[type=submit]'),group=form.elements.orderNotificationsGroupId,token=form.elements.orderNotificationsBotToken;
  assert.equal(form.noValidate,true);form.elements.orderNotificationsEnabled.click();assert.equal(group.required,true);assert.equal(token.required,true);details.open=false;save.focus();save.click();await until(()=>group.getAttribute('aria-invalid')==='true');
  assert.equal(doc.activeElement,group);assert.equal(details.open,true);assert.equal(token.getAttribute('aria-invalid'),'true');assert.equal(data.lastAdmin,undefined);assert.equal(requests.some(request=>request.path==='/api/admin/settings'&&request.body),false);
  type(window,group,'-1001234567890');details.open=false;save.focus();form.requestSubmit(save);await until(()=>doc.activeElement===token);assert.equal(details.open,true);assert.equal(group.value,'-1001234567890');assert.equal(group.hasAttribute('aria-invalid'),false);assert.equal(data.lastAdmin,undefined);assert.equal(requests.some(request=>request.path==='/api/admin/settings'&&request.body),false);
});


domTest('notification configuration clearly describes verified gateway payments instead of unpaid order creation',async t=>{
  const {window}=await workspace(t,{route:'/admin/integrations',admin:true,role:'admin'}),card=window.document.querySelector('.panel-notifications-card');
  assert.equal(card.querySelector('h2').textContent,'اعلان سفارش‌های پرداخت‌شده');assert.match(card.textContent,/پس از تأیید موفق پرداخت توسط درگاه/);assert.match(card.textContent,/پرداختشان توسط درگاه تأیید شود/);assert.equal(card.textContent.includes('پس از ثبت سفارش'),false);assert.match(card.querySelector('[name=orderNotificationsEnabled]').closest('label').textContent,/اعلان پرداخت موفق/);
});

domTest('desktop sidebar collapses accessibly and the active navigation group stays available after reopening',async t=>{
 const {window}=await workspace(t,{hash:'products'}),doc=window.document;
 const toggle=doc.querySelector('.panel-sidebar-toggle'),sidebar=doc.querySelector('.panel-sidebar');
 assert.ok(doc.querySelector('details[data-panel-group="products"]').open);
 assert.equal(toggle.getAttribute('aria-expanded'),'true');
 click(window,toggle);
 assert.equal(toggle.getAttribute('aria-expanded'),'false');
 assert.ok(doc.querySelector('.panel-layout').classList.contains('sidebar-collapsed'));
 assert.equal(sidebar.getAttribute('aria-hidden'),'true');assert.ok(sidebar.hasAttribute('inert'));
 assert.equal(doc.activeElement,toggle);
 click(window,toggle);
 assert.equal(toggle.getAttribute('aria-expanded'),'true');assert.equal(sidebar.hasAttribute('inert'),false);
 assert.ok(doc.querySelector('details[data-panel-group="products"] a[aria-current="page"]'));
});

domTest('seller and admin sidebars expose native expandable navigation groups',async t=>{
 for(const admin of [false,true]){
  const {window}=await workspace(t,{admin,role:admin?'admin':'seller',hash:admin?'gateways':'dashboard'}),doc=window.document,sections=[...doc.querySelectorAll('.panel-nav-section')];
  assert.ok(sections.length>0);assert.ok(sections.every(section=>section.querySelector('summary.panel-nav-group')));
  assert.ok(sections.find(section=>section.querySelector('a[aria-current="page"]')).open);
 }
});

domTest('gateway management adds, edits and removes drafts and saves a changed provider count',async t=>{
 const {window,data}=await workspace(t,{route:'/admin/gateways',admin:true,role:'admin'}),doc=window.document,form=doc.querySelector('#panel-gateways-form');
 for(const card of [...form.querySelectorAll('[data-gateway-id]')])click(window,card.querySelector('[data-panel-action=remove-gateway]'));
 assert.equal(doc.querySelector('#gateway-empty').hidden,false);click(window,doc.querySelector('[data-panel-action=add-gateway]'));const card=form.querySelector('[data-gateway-id=zibal]');assert.ok(card);assert.equal(doc.querySelector('#gateway-empty').hidden,true);type(window,card.querySelector('[name=gatewayName]'),'زیبال جدید');type(window,card.querySelector('[data-credential-field=merchant]'),'merchant-replacement');click(window,card.querySelector('[name=enabled]'));form.dispatchEvent(new window.Event('submit',{bubbles:true,cancelable:true}));await until(()=>data.lastAdmin&&doc.querySelector('.panel-toast'));assert.equal(data.lastAdmin.gateways.length,1);assert.equal(data.lastAdmin.gateways[0].name,'زیبال جدید');assert.equal(data.lastAdmin.gateways[0].credentialUpdates.merchant,'merchant-replacement');assert.equal(data.lastAdmin.gateways[0].enabled,true);
});
domTest('seller defines arbitrary attributes and saves distinct combinations with independent price and stock',async t=>{
 const {window,data}=await workspace(t,{hash:'products'}),doc=window.document;click(window,doc.querySelector('[data-panel-action=new-product]'));await until(()=>doc.querySelector('#product-variant-editor'));const form=doc.querySelector('#panel-dialog-form');type(window,form.elements.name,'تابلو ترکیبی');
 for(const [name,values]of [['طرح',['گل','دریا']],['جنس',['چوب','فلز']],['مدل',['مدرن']]]){click(window,form.querySelector('[data-variant-action=add-attribute]'));let a=[...form.querySelectorAll('[data-attribute]')].at(-1);type(window,a.querySelector('[name=attributeName]'),name);type(window,a.querySelector('[name=optionValue]'),values[0]);if(values.length>1){click(window,a.querySelector('[data-variant-action=add-option]'));a=[...form.querySelectorAll('[data-attribute]')].at(-1);type(window,a.querySelectorAll('[name=optionValue]')[1],values[1]);}}
 click(window,form.querySelector('[data-variant-action=generate]'));assert.equal(form.querySelectorAll('[data-combination]').length,4);type(window,form.querySelectorAll('[name=stock]')[0],'3');type(window,form.querySelectorAll('[name=price]')[0],'40000');type(window,form.querySelectorAll('[name=stock]')[1],'1');type(window,form.querySelectorAll('[name=price]')[1],'70000');form.dispatchEvent(new window.Event('submit',{bubbles:true,cancelable:true}));await until(()=>data.lastProduct&&doc.querySelector('.panel-toast'));assert.deepEqual(data.lastProduct.attributes.map(a=>a.name),['طرح','جنس','مدل']);assert.equal(data.lastProduct.variants.length,4);assert.equal(data.lastProduct.variants[0].stock,3);assert.equal(data.lastProduct.variants[1].price,700000);assert.match(data.lastProduct.variants[0].name,/طرح: گل.*جنس: چوب.*مدل: مدرن/);
});

domTest('admin tests the saved messenger connection without saving settings or creating an order',async t=>{
 for(const provider of ['telegram','bale']){
  let finish;const response=new Promise(resolve=>{finish=resolve;});
  const {window,data,requests}=await workspace(t,{route:'/admin/integrations',admin:true,role:'admin',override:({url,data})=>{data.adminSettings.orderNotifications??={enabled:false,provider,groupId:'-1001234567890',configured:true};if(url.pathname==='/api/admin/order-notifications/test')return response;}}),doc=window.document,button=doc.querySelector('[data-panel-action=test-notifications]');
  assert.equal(button.disabled,false);assert.equal(button.type,'button');click(window,button);click(window,button);assert.equal(button.disabled,true);
  await until(()=>requests.some(r=>r.path==='/api/admin/order-notifications/test'));
  assert.equal(requests.filter(r=>r.path==='/api/admin/order-notifications/test').length,1);const request=requests.find(r=>r.path.endsWith('/test'));assert.deepEqual(request.body,{});assert.equal(request.options.headers['X-CSRF-Token'],'csrf-test');
  finish({ok:true,status:200,json:async()=>({sent:true,provider})});await until(()=>doc.querySelector('#panel-notification-test-result').textContent.includes('موفقیت'));
  assert.equal(button.disabled,false);assert.equal(data.lastAdmin,undefined);assert.equal(requests.some(r=>r.path==='/api/orders'),false);assert.ok(doc.querySelector('#panel-notification-test-result').classList.contains('success'));
 }
});

domTest('messenger test requires saving changed routing and never claims failed delivery succeeded',async t=>{
 const {window,requests}=await workspace(t,{route:'/admin/integrations',admin:true,role:'admin',override:({url,data})=>{data.adminSettings.orderNotifications??={enabled:true,provider:'bale',groupId:'-1001234567890',configured:true};if(url.pathname==='/api/admin/order-notifications/test')return {ok:true,status:200,json:async()=>({sent:false,provider:'bale',errorCode:'forbidden'})};}}),doc=window.document,form=doc.querySelector('#panel-integrations-form'),button=form.querySelector('[data-panel-action=test-notifications]');
 type(window,form.elements.orderNotificationsGroupId,'-100999');assert.equal(button.disabled,true);assert.match(doc.querySelector('#panel-notification-test-help').textContent,/ابتدا.*ذخیره/);click(window,button);assert.equal(requests.some(r=>r.path.endsWith('/test')),false);
 type(window,form.elements.orderNotificationsGroupId,'-1001234567890');assert.equal(button.disabled,false);type(window,form.elements.orderNotificationsBotToken,'replacement_token');assert.equal(button.disabled,true);type(window,form.elements.orderNotificationsBotToken,'');click(window,button);
 await until(()=>doc.querySelector('#panel-notification-test-result').classList.contains('error'));assert.match(doc.querySelector('#panel-notification-test-result').textContent,/مجوز بات/);assert.doesNotMatch(doc.querySelector('#panel-notification-test-result').textContent,/موفقیت/);
});

domTest('unconfigured messenger test is disabled and explains how to connect',async t=>{
 const {window,requests}=await workspace(t,{route:'/admin/integrations',admin:true,role:'admin'}),doc=window.document,button=doc.querySelector('[data-panel-action=test-notifications]');assert.equal(button.disabled,true);click(window,button);assert.equal(requests.some(r=>r.path.endsWith('/test')),false);assert.match(doc.querySelector('#panel-notification-test-help').textContent,/ابتدا.*ذخیره/);
});

domTest('admin and seller can dispatch and complete orders with every fulfillment field empty',async t=>{
  for(const role of ['admin','seller'])for(const kind of ['shipping','courier','pickup']){
    const order={...linkedOrder,status:'processing',paymentStatus:'paid',quote:{...linkedOrder.quote,delivery:{kind}}};
    const {window,requests}=await workspace(t,{route:'/seller/orders',role,override:({url,body})=>{
      if(url.pathname==='/api/seller/orders/page')return {ok:true,status:200,json:async()=>({orders:[order],total:1,page:1,limit:25,hasMore:false})};
      if(url.pathname==='/api/seller/orders/'+order.id+'/shipment'&&body){order.status=kind==='pickup'?'ready_for_pickup':'shipped';return {ok:true,status:200,json:async()=>({ok:true})};}
      if(url.pathname==='/api/seller/orders/'+order.id&&body){order.status=body.status;return {ok:true,status:200,json:async()=>({ok:true})};}
    }}),doc=window.document;
    click(window,doc.querySelector('[data-panel-action=order]'));click(window,doc.querySelector('[data-panel-action=shipment]'));
    const form=doc.querySelector('#panel-dialog-form');
    assert.equal(form.querySelectorAll('[required],[aria-required=true]').length,0);
    assert.match(form.textContent,/همه اطلاعات اختیاری است/);
    for(const input of form.querySelectorAll('input,textarea'))assert.equal(input.value,'');
    assert.equal(form.checkValidity(),true);form.requestSubmit();
    await until(()=>requests.some(r=>r.path.endsWith('/shipment')&&r.body)&&!doc.querySelector('.panel-modal'));
    const sent=requests.find(r=>r.path.endsWith('/shipment')&&r.body);assert.deepEqual(sent.body,{carrier:'',trackingCode:'',note:''});assert.equal(sent.options.headers['X-CSRF-Token'],'csrf-test');
    click(window,doc.querySelector('[data-panel-action=order]'));click(window,doc.querySelector('[data-panel-action=complete-order]'));
    const completion=doc.querySelector('#panel-dialog-form');assert.equal(completion.querySelectorAll('[required]').length,0);completion.requestSubmit();
    await until(()=>order.status==='completed'&&!doc.querySelector('.panel-modal'));
    assert.deepEqual(requests.find(r=>r.path==='/api/seller/orders/'+order.id&&r.body).body,{status:'completed'});
  }
});


domTest('ordinary seller orders keep unpaid filters in their own sidebar section',async t=>{
 const {window,requests}=await workspace(t,{route:'/seller/orders'}),doc=window.document;
 assert.equal(doc.querySelector('[data-panel-route="unpaid-orders"]').getAttribute('href'),'/seller/unpaid-orders');
 assert.equal(doc.querySelector('#panel-order-status option[value=awaiting_payment]'),null);
 assert.equal(doc.querySelector('#panel-order-status option[value=payment_review]'),null);
 assert.equal(requests.filter(r=>r.path==='/api/seller/orders/page').every(r=>!r.query.has('payment')),true);
});

domTest('unpaid order section preserves payment scope and route through search and pagination',async t=>{
 const unpaid={...linkedOrder,id:'unpaid-order-01'};
 const {window,requests}=await workspace(t,{route:'/seller/unpaid-orders',override:({url})=>{
  if(url.pathname==='/api/seller/orders/page')return {ok:true,status:200,json:async()=>({orders:[unpaid],total:26,page:Number(url.searchParams.get('page')||1),hasMore:url.searchParams.get('page')!=='2'})};
 }}),doc=window.document;
 assert.equal(doc.querySelector('[data-panel-route="unpaid-orders"]').getAttribute('aria-current'),'page');
 assert.ok(doc.querySelector('#panel-order-status option[value=awaiting_payment]'));
 assert.equal(doc.querySelector('#panel-order-status option[value=processing]'),null);
 assert.match(doc.querySelector('#panel-orders-list').textContent,/unpaid-o/);
 click(window,doc.querySelector('[data-panel-action=list-next]'));
 await until(()=>requests.some(r=>r.path==='/api/seller/orders/page'&&r.query.get('page')==='2')&&!doc.querySelector('#panel-orders-list[aria-busy=true]'));
 assert.equal(window.location.pathname,'/seller/unpaid-orders');
 assert.equal(window.location.search,'?page=2');
 type(window,doc.querySelector('#panel-order-query'),'سفارش');
 await until(()=>requests.some(r=>r.path==='/api/seller/orders/page'&&r.query.get('q')==='سفارش')&&!doc.querySelector('#panel-orders-list[aria-busy=true]'));
 const reads=requests.filter(r=>r.path==='/api/seller/orders/page');
 assert.ok(reads.length>=3);assert.ok(reads.every(r=>r.query.get('payment')==='unpaid'));
 assert.equal(window.location.pathname,'/seller/unpaid-orders');
 assert.equal(new URLSearchParams(window.location.search).get('q'),'سفارش');
});

domTest('analytics retains the unpaid count and links to the separate list',async t=>{
 const {window}=await workspace(t,{route:'/seller/analytics',override:({data})=>{data.report.current.unpaid=17;}}),doc=window.document;
 const tile=[...doc.querySelectorAll('.panel-stat')].find(tile=>tile.textContent.includes('سفارش پرداخت‌نشده'));
 assert.ok(tile);assert.equal(tile.querySelector('strong').textContent,'۱۷');
 assert.equal(tile.querySelector('a').getAttribute('href'),'/seller/unpaid-orders');
});
