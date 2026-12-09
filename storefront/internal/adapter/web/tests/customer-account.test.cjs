const test=require('node:test');
const assert=require('node:assert/strict');
const fs=require('node:fs');
const path=require('node:path');
const vm=require('node:vm');

function fixture(route='/account',responder=()=>({}),user={id:'customer',phone:'+989120000003',name:''}) {
  const start=new URL(route,'https://store.example'), elements=new Map(), calls=[];
  class Element {
    constructor(selector){this.selector=selector;this.innerHTML='';this.textContent='';this.value='';this.checked=false;this.disabled=false;this.attrs={};this.style={};this.listeners=new Map();this.classList={add(){},remove(){},toggle(){}};this.elements={namedItem:name=>element(`${selector} [name=${name}]`)};}
    querySelector(selector){return element(`${this.selector} ${selector}`);}
    querySelectorAll(){return [];}
    addEventListener(kind,callback){this.listeners.set(kind,callback);}
    setAttribute(key,value){this.attrs[key]=value;}
    focus(){this.focused=true;}
    reportValidity(){return true;}
    reset(){}
  }
  const element=selector=>{if(!elements.has(selector))elements.set(selector,new Element(selector));return elements.get(selector);};
  const document={querySelector:element,querySelectorAll:()=>[],body:new Element('body')};
  const escape=value=>String(value??'').replace(/[&<>"']/g,c=>({'&':'&amp;','<':'&lt;','>':'&gt;','"':'&quot;',"'":'&#39;'}[c]));
  const storefront={session:{user,demo:true},settings:{modules:{wishlist:true}},escape,icon:name=>`<svg data-icon="${name}"></svg>`,money:value=>String(Number(value)/10),toast(){},getWishlist:()=>[],resolveProducts:async()=>[],products:[],api:async(url,body,method)=>{calls.push({url,body,method});return responder(url,body,method);},modal:(title,html)=>{const modal=element('.modal');modal.innerHTML=html;return modal;},closeModal(){},login(){}};
  class FakeFormData{constructor(form){this.form=form;}get(name){return this.form.elements.namedItem(name).value;}}
  const context={window:{Storefront:storefront,StoreControls:{mount(){},validate:()=>true}},document,location:{pathname:start.pathname,search:start.search,href:start.href},URLSearchParams,Intl,FormData:FakeFormData,localStorage:{getItem:()=>null,setItem(){}}};
  vm.runInNewContext(fs.readFileSync(path.join(__dirname,'../assets/customer.js'),'utf8'),context);
  return {element,calls,storefront,context,render:()=>context.window.StoreCustomer.renderAccount()};
}
const base=url=>url.startsWith('/api/account/orders')?{orders:[],hasMore:false}:url==='/api/account/summary'?{Total:0,Pending:0,Processing:0,Delivered:0}:url==='/api/account/addresses'?[]:{};

test('account landing shows a real overview and useful next actions even with no orders',async()=>{
 const f=fixture('/account',base);await f.render();
 const content=f.element('#customer-content').innerHTML;
 assert.match(content,/سلام، دوست عزیز/);assert.match(content,/هنوز خریدی ثبت نکرده/);
 assert.match(content,/\/account\?tab=profile/);assert.match(content,/افزودن اولین آدرس/);assert.match(content,/مشاهده محصولات/);
 assert.equal(f.element('#customer-content').attrs['aria-busy'],'false');
 assert.deepEqual(f.calls.map(c=>c.url).sort(),['/api/account/addresses','/api/account/orders?page=1','/api/account/summary']);
});

test('partial account failure keeps identity, navigation and successful order statistics visible',async()=>{
 const f=fixture('/account',url=>{if(url.startsWith('/api/account/orders'))throw new Error('ارتباط با سفارش‌ها قطع شد');return base(url);});
 await f.render();const html=f.element('#customer-content').innerHTML;
 assert.match(html,/سلام، دوست عزیز/);assert.match(html,/سفارش‌ها دریافت نشدند/);assert.match(html,/overview-orders-retry/);
 assert.doesNotMatch(html,/هنوز خریدی ثبت نکرده/,'a fetch failure cannot masquerade as an empty purchase history');
 assert.match(html,/پیگیری سفارش/);assert.match(html,/افزودن اولین آدرس/);
});

test('account loading is explicit until all overview data settles',async()=>{
 const waiting=[];const f=fixture('/account',url=>new Promise(resolve=>waiting.push(()=>resolve(base(url)))));
 const rendering=f.render();assert.match(f.element('#app').innerHTML,/aria-busy="true"/);assert.match(f.element('#app').innerHTML,/در حال دریافت اطلاعات حساب/);
 waiting.forEach(resolve=>resolve());await rendering;assert.equal(f.element('#customer-content').attrs['aria-busy'],'false');
});

test('customer order filters are requested before server pagination',async()=>{
 const f=fixture('/account?tab=orders&status=processing&page=2',url=>url.startsWith('/api/account/orders')?{orders:[{id:'paid',status:'processing',createdAt:'2026-11-23',quote:{total:100000,lines:[]}}],hasMore:true}:base(url));
 await f.render();assert.ok(f.calls.some(c=>c.url==='/api/account/orders?page=2&status=processing'));
 assert.match(f.element('#customer-orders').innerHTML,/paid/i);
 assert.match(f.element('#customer-content').innerHTML,/status=processing&page=3/);
});

test('profile saves keep entered information and show recoverable inline errors',async()=>{
 const f=fixture('/account?tab=profile',(url)=>{if(url==='/api/account/profile')throw new Error('ذخیره موقتاً ممکن نیست');return base(url);});
 await f.render();const form=f.element('#customer-profile-form');form.elements.namedItem('name').value='نام تازه';
 await form.onsubmit({preventDefault(){},currentTarget:form});
 assert.equal(form.elements.namedItem('name').value,'نام تازه');
 assert.match(f.element('#customer-profile-form .form-error').textContent,/ذخیره موقتاً ممکن نیست/);
 assert.equal(f.element('#customer-profile-form button[type=submit]').disabled,false);
});

test('password mismatch stays inline and never sends an unintended credential change',async()=>{
 const f=fixture('/account?tab=profile',base);await f.render();const form=f.element('#customer-password-form');
 form.elements.namedItem('password').value='different-password-a';form.elements.namedItem('confirm').value='different-password-b';
 await form.onsubmit({preventDefault(){},currentTarget:form});
 assert.match(f.element('#customer-password-form .form-error').textContent,/یکسان نیست/);
 assert.equal(f.calls.some(c=>c.url==='/api/auth/password'),false);
 assert.equal(form.elements.namedItem('confirm').focused,true);
});


test('account history has no unpaid tab and old unpaid links open ordinary history',async()=>{
 const f=fixture('/account?tab=orders&status=awaiting_payment',base);await f.render();
 assert.ok(f.calls.some(c=>c.url==='/api/account/orders?page=1&status=all'));
 assert.doesNotMatch(f.element('#customer-content').innerHTML,/data-order-filter="awaiting_payment"|در انتظار پرداخت/);
 const overview=fixture('/account',base);await overview.render();
 assert.doesNotMatch(overview.element('#customer-content').innerHTML,/status=awaiting_payment|در انتظار پرداخت/);
});
