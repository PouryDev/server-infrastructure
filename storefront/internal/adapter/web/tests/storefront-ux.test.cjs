const test = require('node:test');
const assert = require('node:assert/strict');
const fs = require('node:fs');
const path = require('node:path');
let JSDOM;
try { ({JSDOM} = require('jsdom')); }
catch (_) { try { ({JSDOM} = require(path.resolve(__dirname, '../../../../../manager/web/node_modules/jsdom'))); } catch (_) {} }
const assets = name => fs.readFileSync(path.join(__dirname, '../assets', name), 'utf8');
const domTest = (name, fn) => test(name, {skip: !JSDOM && 'jsdom required for UI interactions'}, fn);
async function until(check) {
  for(let i=0;i<100;i++){if(check())return;await new Promise(resolve=>setTimeout(resolve,10));}
  assert.ok(check(),'expected UI did not appear');
}
function fixture(t, width=390, route='/login', options={}) {
  const dom=new JSDOM('<!doctype html><html lang="fa" dir="rtl"><body><div id="site-header"></div><main id="app"></main><footer id="site-footer"></footer><div id="modal-root"></div><div id="toast"></div></body></html>',{url:'http://shoptest.localhost'+route,runScripts:'outside-only',pretendToBeVisual:true});
  t.after(()=>dom.window.close());
  const {window}=dom;window.innerWidth=width;if(options.html)window.document.querySelector('#app').innerHTML=options.html;if(options.bootstrap){const b=window.document.createElement('script');b.id='storefront-bootstrap';b.type='application/json';b.textContent=JSON.stringify(options.bootstrap);window.document.body.append(b);}
  window.HTMLElement.prototype.scrollIntoView=function(){};
  window.fetch=async url=>({ok:true,json:async()=>url==='/api/storefront'?{settings:{name:'فروشگاه',modules:{},...options.settings},taxonomy:{categories:[{id:'c1',name:'مردانه',active:true}],brands:[]},collections:[]}:url==='/api/session'?{user:{},csrf:'test'}:[]});
  window.eval(assets('controls.js'));window.eval(assets('storefront.js'));
  return dom;
}
const click=(window,element)=>element.dispatchEvent(new window.MouseEvent('click',{bubbles:true,cancelable:true}));
const key=(window,element,value,shiftKey=false)=>element.dispatchEvent(new window.KeyboardEvent('keydown',{key:value,bubbles:true,cancelable:true,shiftKey}));

domTest('all dynamically rendered selects use shared controls with the visible field label',async t=>{
  const dom=fixture(t),{window}=dom;await until(()=>window.document.querySelector('#login-form'));
  const host=window.document.createElement('div');host.innerHTML='<label>شیوه ارسال<select name="delivery"><option value="post">پست</option><option value="courier">پیک</option></select></label>';
  window.document.getElementById('app').append(host);
  await until(()=>host.querySelector('.ui-select-trigger'));
  const select=host.querySelector('select'),trigger=host.querySelector('.ui-select-trigger');
  assert.equal(trigger.getAttribute('aria-label'),'شیوه ارسال');assert.equal(select.getAttribute('aria-hidden'),'true');
  click(window,trigger);click(window,host.querySelector('[data-value=courier]'));
  assert.equal(select.value,'courier');assert.equal(trigger.textContent.trim(),'پیک');
  window.StoreControls.mount(host);assert.equal(host.querySelectorAll('.ui-select').length,1);
});

domTest('select pointer selection keeps its option available across the browser focus event sequence',async t=>{
  const {window}=fixture(t);await until(()=>window.document.querySelector('#login-form'));
  const host=window.document.createElement('div');host.innerHTML=window.StoreControls.select({name:'province',label:'استان',required:true,options:Array.from({length:10},(_,i)=>({value:String(i),label:i===7?'تهران':'استان '+i}))});window.document.getElementById('app').append(host);window.StoreControls.mount(host);
  const trigger=host.querySelector('.ui-select-trigger');assert.equal(trigger.getAttribute('aria-label'),'استان');click(window,trigger);
  const search=host.querySelector('.ui-select-popover input');search.value='تهران';search.dispatchEvent(new window.Event('input',{bubbles:true}));
  const option=host.querySelector('[data-value="7"]'),down=new window.MouseEvent('mousedown',{bubbles:true,cancelable:true,button:0});option.dispatchEvent(down);
  assert.equal(down.defaultPrevented,true,'mouse option selection should not blur the search before click');
  search.blur();assert.equal(window.document.activeElement,window.document.body);
  search.dispatchEvent(new window.FocusEvent('focusout',{bubbles:true,relatedTarget:option}));
  await Promise.resolve();assert.equal(host.querySelector('.ui-select-popover').hidden,false);
  click(window,option);assert.equal(host.querySelector('select').value,'7');assert.equal(trigger.textContent.trim(),'تهران');
});

domTest('mobile categories use an active real page link instead of an overlay-only route',async t=>{
 const {window}=fixture(t,390,'/categories');await until(()=>window.document.querySelector('.bottom-nav a[href="/categories"]'));
 const link=window.document.querySelector('.bottom-nav a[href="/categories"]');assert.equal(link.classList.contains('active'),true);assert.equal(window.document.querySelector('[data-bottom-menu]'),null);assert.equal(window.document.getElementById('mega-menu').getAttribute('aria-hidden'),'true');assert.equal(window.document.body.classList.contains('menu-open'),false);
});

domTest('modal makes the background inert, mounts custom controls and restores focus on close',async t=>{
  const dom=fixture(t,1280),{window}=dom;await until(()=>window.document.querySelector('#login-form'));
  const trigger=window.document.querySelector('#login-form button');trigger.focus();
  const modal=window.Storefront.modal('انتخاب','<form><label>گزینه<select><option>اول</option><option>دوم</option></select></label><button type="submit">ادامه</button></form>');
  assert.equal(window.document.getElementById('app').inert,true);assert.equal(modal.querySelectorAll('.ui-select').length,1);
  assert.equal(modal.getAttribute('aria-modal'),'true');window.Storefront.closeModal();
  assert.equal(window.document.getElementById('app').inert,false);assert.equal(window.document.querySelector('.modal'),null);assert.equal(window.document.activeElement,trigger);
  const other=window.document.querySelector('#login-form input');other.focus();window.Storefront.closeModal();assert.equal(window.document.activeElement,other,'closing no dialog must not steal focus');
});

domTest('article hydration preserves the server-rendered merchant article and does not invent placeholder content',async t=>{
 const {window}=fixture(t,390,'/blog/real-guide',{html:'<article class="article-page"><h1>راهنمای تابلو</h1><p>متن واقعی فروشگاه</p></article>',bootstrap:{article:{slug:'real-guide',title:'راهنمای تابلو'},articles:[]}});await until(()=>window.document.querySelector('#site-header .brand'));assert.equal(window.document.querySelector('#app h1').textContent,'راهنمای تابلو');assert.match(window.document.querySelector('#app').textContent,/متن واقعی فروشگاه/);assert.doesNotMatch(window.document.querySelector('#app').textContent,/استایل پاییزی/);
 const missing=fixture(t,390,'/blog/missing');await until(()=>missing.window.document.querySelector('#app .empty'));assert.equal(missing.window.document.querySelector('#app .btn-primary').getAttribute('href'),'/blog');
});
domTest('the banner is permanent and the original Enamad image remains an image after failure',async t=>{
 const {window}=fixture(t,390,'/login',{settings:{enamadHtml:'<a class="enamad-badge" href="https://trustseal.enamad.ir/?id=1"><img src="https://trustseal.enamad.ir/logo.aspx?id=1"></a>',socialLinks:[{label:'تلگرام',url:'https://t.me/iliystore'}]}});await until(()=>window.document.querySelector('.enamad-badge img'));assert.equal(window.document.querySelector('.banner-close'),null);const img=window.document.querySelector('.enamad-badge img');img.dispatchEvent(new window.Event('error'));assert.equal(img.hidden,false);assert.equal(window.document.querySelector('.enamad-fallback'),null);assert.match(window.document.querySelector('.footer-socials').textContent,/@iliystore/);
});

domTest('shared validation shows inline Persian errors without native browser validation bubbles',async t=>{
  const {window}=fixture(t);await until(()=>window.document.querySelector('#login-form'));
  const modal=window.Storefront.modal('فرم','<form><label>عنوان<input name="title" required></label><button type="submit">ثبت</button></form>');
  const form=modal.querySelector('form'),input=form.elements.title;let invalidWasCanceled=false;
  input.addEventListener('invalid',event=>{invalidWasCanceled=event.defaultPrevented;});
  form.reportValidity=()=>{throw new Error('native validation bubble must not be shown');};
  assert.equal(window.StoreControls.validate(form),false);assert.equal(invalidWasCanceled,true);assert.equal(window.document.activeElement,input);assert.match(modal.querySelector('.ui-field-error').textContent,/این مورد را کامل کنید/);
});

domTest('dialog opening skips hidden custom-select search inputs and focuses the first visible field',async t=>{
  const {window}=fixture(t);await until(()=>window.document.querySelector('#login-form'));
  window.HTMLElement.prototype.getClientRects=function(){return this.hidden||this.closest('[hidden]')?[]:[{}];};
  const dialog=window.Storefront.modal('دیدگاه','<form><label>امتیاز<select><option>۵</option><option>۴</option></select></label><label>عنوان<input name="title"></label></form>');
  const title=dialog.querySelector('[name=title]');await until(()=>window.document.activeElement===title);
  assert.equal(dialog.querySelector('.ui-select-popover').hidden,true);
});

domTest('desktop category trigger remains open when a click follows its hover and still opens on click alone',async t=>{
  const {window}=fixture(t,1280);await until(()=>window.document.querySelector('.nav-category'));
  const trigger=window.document.querySelector('.nav-category'),menu=window.document.getElementById('mega-menu');
  trigger.dispatchEvent(new window.MouseEvent('mouseenter'));assert.equal(menu.classList.contains('open'),true);
  click(window,trigger);assert.equal(menu.classList.contains('open'),true);assert.equal(trigger.getAttribute('aria-expanded'),'true');
  click(window,window.document.getElementById('app'));assert.equal(menu.classList.contains('open'),false);
  click(window,trigger);assert.equal(menu.classList.contains('open'),true);
});
