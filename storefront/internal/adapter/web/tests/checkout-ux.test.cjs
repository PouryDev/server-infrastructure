const test=require('node:test');
const assert=require('node:assert/strict');
const fs=require('node:fs');
const path=require('node:path');
let JSDOM;
try{({JSDOM}=require('jsdom'));}catch(_){try{({JSDOM}=require(path.resolve(__dirname,'../../../../../manager/web/node_modules/jsdom')));}catch(_){}}
const domTest=(name,fn)=>test(name,{skip:!JSDOM&&'jsdom is required for DOM interaction tests'},fn);
const controls=fs.readFileSync(path.join(__dirname,'../assets/controls.js'),'utf8');
const storefront=fs.readFileSync(path.join(__dirname,'../assets/storefront.js'),'utf8');
const tick=()=>new Promise(resolve=>setTimeout(resolve,5));
async function until(predicate){const end=Date.now()+2500;while(Date.now()<end){if(predicate())return;await tick();}assert.ok(predicate(),'expected checkout state did not appear');}
const saved=(id,province='تهران',preferred=false)=>({id,label:id==='home'?'خانه':'محل کار',default:preferred,address:{name:'مشتری نمونه',phone:'+989120000103',province,city:province,street:'خیابان نمونه، پلاک ۱۲، واحد ۳',postal:'1234567890'}});
const quote=(total=1200000,discount=0)=>({subtotal:1200000,discount,shipping:0,total,delivery:{methodId:'post',fee:0,postpaid:true},deliveryOptions:[{methodId:'post',name:'پست پیشتاز',from:'2026-11-24',to:'2026-11-26',fee:0,postpaid:true}],gateways:[{id:'zibal',name:'زیبال',enabled:true,sandbox:true}]});
const json=(body,status=200)=>({ok:status>=200&&status<300,status,json:async()=>body});
function click(window,el){assert.ok(el,'expected control exists');el.dispatchEvent(new window.MouseEvent('click',{bubbles:true,cancelable:true}));}
function input(window,el,value){assert.ok(el,'expected field exists');el.value=value;el.dispatchEvent(new window.Event('input',{bubbles:true}));}
function change(window,el){el.checked=true;el.dispatchEvent(new window.Event('change',{bubbles:true}));}
async function page(t,{addresses=[saved('home','تهران',true),saved('work','اصفهان')],override,waitQuote=true,discounts=true,cart=[{productId:'p1',variantId:'v1',quantity:1}],waitForm=true}={}){
 const dom=new JSDOM('<!doctype html><html lang="fa" dir="rtl"><body><header id="site-header"></header><main id="app"></main><footer id="site-footer"></footer><div id="modal-root"></div><div id="toast"></div></body></html>',{url:'http://shoptest.localhost/checkout',runScripts:'outside-only',pretendToBeVisual:true});
 t.after(()=>dom.window.close());const {window}=dom,requests=[];window.HTMLElement.prototype.scrollIntoView=function(){};
 window.matchMedia=()=>({matches:false,addEventListener(){},removeEventListener(){}});
 window.localStorage.setItem('storefront:cart',JSON.stringify(cart));
 window.fetch=async(raw,options={})=>{
  const url=new URL(raw,window.location.origin),body=options.body?JSON.parse(options.body):undefined;requests.push({url,path:url.pathname,body,options});
  if(override){const answer=await override({url,body,options,requests});if(answer!==undefined)return answer;}
  if(url.pathname==='/api/storefront')return json({settings:{name:'فروشگاه نمونه',theme:{},modules:{discounts}},taxonomy:{categories:[],brands:[]},collections:[]});
  if(url.pathname==='/api/session')return json({user:{id:'customer',phone:'+989120000103',name:'مشتری نمونه'},csrf:'csrf-test'});
  if(url.pathname==='/api/products')return json([{id:'p1',slug:'sample',name:'کالای نمونه',image:'/assets/images/category-1.png',variants:[{id:'v1',price:1200000,stock:3,size:'M',name:'M'}]}]);
  if(url.pathname==='/api/account/addresses'&&!body)return json(addresses);
  if(url.pathname==='/api/account/addresses'&&body)return json({...body,id:'new-address'});
  if(url.pathname==='/api/quote')return json(quote());
  if(url.pathname==='/api/checkout')return json({error:'خطای آزمایشی پرداخت'},503);
  throw new Error('Unexpected request '+url.pathname);
 };
 window.eval(fs.readFileSync(path.join(__dirname,'../assets/iran-locations.js'),'utf8'));window.eval(controls);window.eval(fs.readFileSync(path.join(__dirname,'../assets/payments.js'),'utf8'));window.eval(storefront);
 await until(()=>waitForm?window.document.querySelector('#checkout-form')&&!window.document.querySelector('#checkout-addresses .checkout-spinner'):window.document.querySelector('.checkout-cart-repair'));
 if(waitForm&&waitQuote&&addresses.length)await until(()=>!window.document.querySelector('#pay-button').disabled||window.document.querySelector('#checkout-error').textContent);
 return {window,requests,document:window.document};
}
function fillAddress(window){const form=window.document.querySelector('#checkout-form');for(const [name,value]of Object.entries({name:'گیرنده تازه',phone:'۰۹۱۲۰۰۰۰۱۰۳',province:'گیلان',city:'رشت',street:'خیابان گلستان، پلاک ۱۱، واحد ۲',postal:'۱۲۳۴۵۶۷۸۹۰'}))input(window,form.elements[name],value);return form;}

domTest('checkout starts with saved address cards and keeps the new address editor closed',async t=>{
 const {window,requests,document}=await page(t);
 assert.equal(document.querySelectorAll('.checkout-address-card').length,2);
 assert.equal(document.querySelector('[name=savedAddress]:checked').value,'home');
 assert.equal(document.querySelector('#new-checkout-address').hidden,true);
 assert.equal(document.querySelector('[name=street]'),null);
 assert.equal(document.querySelector('#pay-button').disabled,false);
 assert.equal(requests.find(r=>r.path==='/api/quote').body.delivery.province,'تهران');
 assert.equal(document.querySelector('#saved-address'),null,'addresses are readable cards, not a native select');
});

domTest('switching saved addresses blocks payment while shipping is recalculated for the selected address',async t=>{
 let finish;const {window,requests,document}=await page(t,{override:({url,body})=>{if(url.pathname==='/api/quote'&&body.delivery.province==='اصفهان')return new Promise(resolve=>{finish=resolve;});}});
 change(window,document.querySelector('[name=savedAddress][value=work]'));await until(()=>finish);
 assert.equal(document.querySelector('#pay-button').disabled,true);assert.equal(document.querySelector('#delivery-options').getAttribute('aria-busy'),'true');
 finish(json(quote(1500000)));await until(()=>!document.querySelector('#pay-button').disabled);
 assert.equal(document.querySelector('[name=savedAddress]:checked').value,'work');assert.match(document.querySelector('#checkout-mobile-total').textContent,/۱۵۰٬۰۰۰/);
 assert.equal(requests.filter(r=>r.path==='/api/account/addresses'&&r.body).length,0);
});

domTest('an empty address book has an explicit add action; opening and canceling does not select an incomplete address',async t=>{
 const {window,requests,document}=await page(t,{addresses:[]});
 assert.match(document.querySelector('#checkout-addresses').textContent,/هنوز نشانی ثبت نکرده/);
 assert.equal(document.querySelector('[name=street]'),null);assert.equal(document.querySelector('#pay-button').disabled,true);
 click(window,document.querySelector('#add-checkout-address'));assert.ok(document.querySelector('[name=street]'));
 assert.equal(document.querySelector('[name=province]').classList.contains('ui-native-select'),true);assert.equal(document.querySelector('[name=city]').tagName,'SELECT');assert.equal(document.querySelector('[name=city]').classList.contains('ui-native-select'),true);
 click(window,document.querySelector('#confirm-checkout-address'));assert.ok(document.querySelector('.ui-field-error'));assert.equal(requests.some(r=>r.path==='/api/account/addresses'&&r.body),false);
 fillAddress(window);click(window,document.querySelector('#cancel-checkout-address'));assert.equal(document.querySelector('[name=street]'),null);assert.equal(document.querySelector('#pay-button').disabled,true);
 click(window,document.querySelector('#add-checkout-address'));assert.equal(document.querySelector('[name=city]').value,'رشت');document.querySelector('#save-address').checked=false;
 click(window,document.querySelector('#confirm-checkout-address'));await until(()=>!document.querySelector('#pay-button').disabled);
 assert.equal(document.querySelector('[name=savedAddress]:checked').value,'checkout-local');assert.match(document.querySelector('.checkout-address-card').textContent,/فقط این سفارش/);
 assert.equal(requests.filter(r=>r.path==='/api/account/addresses'&&r.body).length,0);assert.equal(requests.find(r=>r.path==='/api/quote').body.delivery.province,'گیلان');
});

domTest('saving a new address preserves input on failure and saves exactly once before payment submission',async t=>{
 let saves=0;const {window,requests,document}=await page(t,{override:({url,body})=>{if(url.pathname==='/api/account/addresses'&&body){saves++;if(saves===1)return json({error:'ذخیره موقتاً ممکن نیست'},503);}}});
 click(window,document.querySelector('#add-checkout-address'));fillAddress(window);input(window,document.querySelector('[name=addressLabel]'),'خانه رشت');
 click(window,document.querySelector('#confirm-checkout-address'));await until(()=>document.querySelector('#new-address-error').textContent);
 assert.equal(document.querySelector('[name=city]').value,'رشت');assert.equal(document.querySelector('#confirm-checkout-address').disabled,false);assert.equal(document.querySelector('#pay-button').disabled,true);
 click(window,document.querySelector('#confirm-checkout-address'));await until(()=>document.querySelector('[name=savedAddress][value="new-address"]')&&!document.querySelector('#pay-button').disabled);
 const savedRequest=requests.filter(r=>r.path==='/api/account/addresses'&&r.body).at(-1);assert.equal(savedRequest.body.address.postal,'1234567890');assert.equal(savedRequest.body.address.phone,'09120000103');assert.equal(savedRequest.body.default,false);
 document.querySelector('#checkout-form').dispatchEvent(new window.Event('submit',{bubbles:true,cancelable:true}));await until(()=>requests.some(r=>r.path==='/api/checkout')&&document.querySelector('#checkout-error').textContent);
 const payment=requests.find(r=>r.path==='/api/checkout');assert.equal(payment.body.address.city,'رشت');assert.equal(payment.options.headers['X-CSRF-Token'],'csrf-test');assert.equal(saves,2,'submitting an order never saves an address again');
});

domTest('invalid discount preserves the last valid payable quote; valid code can be applied and removed',async t=>{
 const {window,requests,document}=await page(t,{override:({url,body})=>{if(url.pathname==='/api/quote'&&body.code==='BAD')return json({error:'کد تخفیف معتبر نیست'},400);if(url.pathname==='/api/quote'&&body.code==='GOOD')return json(quote(1000000,200000));}});
 const before=document.querySelector('#checkout-summary').textContent;input(window,document.querySelector('#discount-code'),'BAD');click(window,document.querySelector('#apply-code'));await until(()=>document.querySelector('#discount-message').textContent);
 assert.match(document.querySelector('#discount-message').textContent,/معتبر نیست/);assert.equal(document.querySelector('#checkout-summary').textContent,before);assert.equal(document.querySelector('#pay-button').disabled,false);assert.equal(document.querySelector('#discount-code').getAttribute('aria-invalid'),'true');
 input(window,document.querySelector('#discount-code'),'good');click(window,document.querySelector('#apply-code'));await until(()=>!document.querySelector('#applied-discount').hidden);
 assert.match(document.querySelector('#applied-discount').textContent,/GOOD/);assert.match(document.querySelector('#checkout-mobile-total').textContent,/۱۰۰٬۰۰۰/);
 click(window,document.querySelector('#remove-code'));await until(()=>document.querySelector('#applied-discount').hidden&&!document.querySelector('#pay-button').disabled);
 assert.equal(requests.filter(r=>r.path==='/api/quote').at(-1).body.code,'');assert.equal(document.querySelector('#discount-code').value,'');
 assert.equal(document.querySelector('#apply-code').classList.contains('text-button'),false);
});

domTest('stale shipping responses cannot replace the selected address quote',async t=>{
 let finishFirst,count=0;const {window,document}=await page(t,{waitQuote:false,override:({url})=>{if(url.pathname==='/api/quote'&&++count===1)return new Promise(resolve=>{finishFirst=resolve;});if(url.pathname==='/api/quote')return json(quote(1800000));}});
 await until(()=>finishFirst);change(window,document.querySelector('[name=savedAddress][value=work]'));await until(()=>!document.querySelector('#pay-button').disabled);
 finishFirst(json(quote(1)));await tick();await tick();assert.match(document.querySelector('#checkout-mobile-total').textContent,/۱۸۰٬۰۰۰/);assert.equal(document.querySelector('[name=savedAddress]:checked').value,'work');
});

domTest('address fetch failures are recoverable errors rather than an empty address book',async t=>{
 let attempts=0;const {window,document}=await page(t,{waitQuote:false,override:({url,body})=>{if(url.pathname==='/api/account/addresses'&&!body&&++attempts===1)return json({error:'ارتباط قطع شد'},503);}});
 assert.match(document.querySelector('#checkout-addresses').textContent,/دریافت نشانی‌ها انجام نشد/);assert.doesNotMatch(document.querySelector('#checkout-addresses').textContent,/هنوز نشانی ثبت نکرده/);
 click(window,document.querySelector('#retry-addresses'));await until(()=>document.querySelectorAll('.checkout-address-card').length===2&&!document.querySelector('#pay-button').disabled);assert.equal(attempts,2);
});

domTest('unavailable quote offers retry and never leaves the old delivery methods payable',async t=>{
 let attempts=0;const {window,document}=await page(t,{override:({url})=>{if(url.pathname==='/api/quote'&&++attempts===1)return json({error:'روش ارسال در دسترس نیست'},503);}});
 assert.equal(document.querySelector('#pay-button').disabled,true);assert.equal(document.querySelector('#checkout-quote-recovery').hidden,false);
 click(window,document.querySelector('#retry-quote'));await until(()=>!document.querySelector('#pay-button').disabled);assert.equal(document.querySelector('#checkout-quote-recovery').hidden,true);assert.equal(document.querySelector('#checkout-error').textContent,'');
});

domTest('payment is guarded against duplicate submit and recovers in place after a server error',async t=>{
 let finish;const {window,requests,document}=await page(t,{override:({url})=>{if(url.pathname==='/api/checkout')return new Promise(resolve=>{finish=resolve;});}});
 const add=document.querySelector('#add-checkout-address');add.disabled=true;const submit=()=>document.querySelector('#checkout-form').dispatchEvent(new window.Event('submit',{bubbles:true,cancelable:true}));submit();submit();await until(()=>finish);
 assert.equal(requests.filter(r=>r.path==='/api/checkout').length,1);assert.equal(document.querySelector('#pay-button').disabled,true);assert.ok(Array.from(document.querySelectorAll('#checkout-form button,#checkout-form input,#checkout-form textarea')).every(control=>control.disabled));click(window,add);assert.equal(document.querySelector('[name=street]'),null);assert.match(document.querySelector('#pay-button').textContent,/در حال ثبت/);
 finish(json({error:'درگاه موقتاً پاسخ نمی‌دهد'},503));await until(()=>!document.querySelector('#pay-button').disabled);assert.match(document.querySelector('#checkout-error').textContent,/درگاه/);assert.equal(document.querySelector('[name=savedAddress]:checked').value,'home');assert.equal(add.disabled,true,'preexisting disabled state is preserved');assert.equal(document.querySelector('[name=customerNote]').disabled,false);
});

domTest('zero total checkout requires no gateway',async t=>{
 const {window,document}=await page(t,{override:({url})=>{if(url.pathname==='/api/quote')return json({...quote(0,1200000),gateways:[]});}});
 assert.equal(document.querySelector('#pay-button').disabled,false);assert.match(document.querySelector('#gateway-options').textContent,/نیازی به پرداخت ندارد/);
});

domTest('a zero configured delivery tariff is shown as postpaid without changing the payable amount',async t=>{
 const {document}=await page(t);
 assert.equal(document.querySelector('.checkout-delivery-fee').textContent,'پس‌پرداخت');
 const shipping=Array.from(document.querySelectorAll('#checkout-summary .summary-row')).find(row=>row.firstElementChild.textContent==='هزینه ارسال');
 assert.equal(shipping.lastElementChild.textContent,'پس‌پرداخت');assert.doesNotMatch(document.querySelector('#checkout-summary').textContent,/رایگان/);
 assert.match(document.querySelector('#checkout-summary .summary-row.total').textContent,/۱۲۰٬۰۰۰/);assert.equal(document.querySelector('#pay-button').disabled,false);
});

domTest('paid delivery retains its amount and a waived paid tariff remains free rather than postpaid',async t=>{
 for(const scenario of [{name:'paid',fee:250000,shipping:250000,total:1450000,expected:'۲۵٬۰۰۰ تومان'},{name:'free threshold',fee:0,shipping:0,total:1200000,expected:'رایگان'},{name:'shipping discount',fee:250000,shipping:0,total:1200000,expected:'رایگان'}]){
  await t.test(scenario.name,async child=>{
   const q=quote(scenario.total);q.shipping=scenario.shipping;q.delivery={...q.delivery,fee:scenario.fee,postpaid:false};q.deliveryOptions=q.deliveryOptions.map(option=>({...option,fee:scenario.fee,postpaid:false}));
   const {document}=await page(child,{override:({url})=>url.pathname==='/api/quote'?json(q):undefined});
   const shipping=Array.from(document.querySelectorAll('#checkout-summary .summary-row')).find(row=>row.firstElementChild.textContent==='هزینه ارسال');
   assert.equal(shipping.lastElementChild.textContent,scenario.expected);assert.equal(document.querySelector('.checkout-delivery-fee').textContent,scenario.fee?'۲۵٬۰۰۰ تومان':'رایگان');
   assert.doesNotMatch(document.querySelector('#checkout-summary').textContent,/پس‌پرداخت/);assert.equal(document.querySelector('#pay-button').disabled,false);
  });
 }
});


domTest('positive checkout with no available gateway stays disabled and explains the problem',async t=>{
 const {document}=await page(t,{waitQuote:false,override:({url})=>{if(url.pathname==='/api/quote')return json({...quote(),gateways:[]});}});
 await until(()=>document.querySelector('#gateway-options').textContent.includes('روش پرداخت فعالی'));
 assert.equal(document.querySelector('#pay-button').disabled,true);assert.match(document.querySelector('#gateway-options').textContent,/روش پرداخت فعالی/);
});


domTest('checkout retry keeps the same key for the same payload and rotates it for address, gateway, note or code changes',async t=>{
 const {window,requests,document}=await page(t,{override:({url,body})=>{if(url.pathname==='/api/quote')return json({...quote(body.code?1000000:1200000,body.code?200000:0),gateways:[{id:'zibal',name:'زیبال',enabled:true},{id:'demo',name:'آزمایشی',enabled:true}]});}});
 const payments=()=>requests.filter(r=>r.path==='/api/checkout');
 const submit=async()=>{const count=payments().length;document.querySelector('#checkout-form').dispatchEvent(new window.Event('submit',{bubbles:true,cancelable:true}));await until(()=>payments().length===count+1&&!document.querySelector('#pay-button').disabled);return payments().at(-1).body.key;};
 const initial=await submit();assert.equal(await submit(),initial,'retries of an unchanged order must be idempotent');
 change(window,document.querySelector('[name=savedAddress][value=work]'));await until(()=>!document.querySelector('#pay-button').disabled);const addressKey=await submit();assert.notEqual(addressKey,initial);assert.equal(payments().at(-1).body.address.province,'اصفهان');
 change(window,document.querySelector('[name=gateway][value=demo]'));const gatewayKey=await submit();assert.notEqual(gatewayKey,addressKey);assert.equal(payments().at(-1).body.gateway,'demo');
 input(window,document.querySelector('[name=customerNote]'),'زنگ واحد دوم');const noteKey=await submit();assert.notEqual(noteKey,gatewayKey);
 input(window,document.querySelector('#discount-code'),'GOOD');click(window,document.querySelector('#apply-code'));await until(()=>!document.querySelector('#applied-discount').hidden&&!document.querySelector('#pay-button').disabled);const codeKey=await submit();assert.notEqual(codeKey,noteKey);assert.equal(payments().at(-1).body.code,'GOOD');assert.equal(await submit(),codeKey);
});

domTest('a failed quote for a changed address clears the previous amount and offers cart recovery',async t=>{
 const {window,document}=await page(t,{override:({url,body})=>{if(url.pathname==='/api/quote'&&body.delivery.province==='اصفهان')return json({error:'ارسال به این نشانی ممکن نیست'},400);}});
 assert.ok(document.querySelector('#checkout-summary .summary-row.total'));change(window,document.querySelector('[name=savedAddress][value=work]'));await until(()=>document.querySelector('#checkout-error').textContent);
 assert.equal(document.querySelector('#checkout-summary .summary-row.total'),null);assert.match(document.querySelector('#checkout-summary').textContent,/مبلغ سفارش محاسبه نشد/);assert.equal(document.querySelector('#checkout-quote-recovery').hidden,false);assert.equal(document.querySelector('.checkout-repair-link').getAttribute('href'),'/order');assert.equal(document.querySelector('#pay-button').disabled,true);
});

domTest('direct checkout with missing or excessive cart items routes the customer to cart repair before quoting',async t=>{
 for(const cart of [[{productId:'p1',variantId:'missing',quantity:1}],[{productId:'p1',variantId:'v1',quantity:2},{productId:'p1',variantId:'v1',quantity:2}],[{productId:'p1',variantId:'v1',quantity:1},{productId:'deleted',variantId:'old',quantity:1}]]){
  const {requests,document}=await page(t,{cart,waitForm:false});assert.match(document.querySelector('#app').textContent,/سبد خرید شما نیاز به بررسی دارد/);assert.equal(document.querySelector('.checkout-cart-repair a').getAttribute('href'),'/order');assert.equal(requests.some(r=>r.path==='/api/quote'||r.path==='/api/account/addresses'),false);
 }
});

domTest('checkout omits the exceptional-return notice and retains the store terms link',async t=>{
 const {document,requests}=await page(t,{override:({url})=>url.pathname==='/api/storefront'?json({settings:{name:'ایلی استور',modules:{discounts:true},returnPolicy:{mode:'exceptions',notice:'مرجوعی عادی نداریم؛ موارد استثنا پس از تأیید پشتیبانی بررسی می‌شوند.'}},taxonomy:{categories:[],brands:[]},collections:[]}):undefined});
 assert.equal(document.querySelector('.checkout-summary .return-policy-note'),null);assert.doesNotMatch(document.querySelector('#app').textContent,/مرجوعی عادی نداریم/);assert.equal(document.querySelector('.checkout-consent a').getAttribute('href'),'/pages/terms');assert.equal(requests.some(r=>r.path==='/api/checkout'),false);
});

domTest('every supported real gateway shows its local provider logo instead of an initial',async t=>{
 const ids=['zibal','zarinpal','snappay','digipay','azkivam','torobpay','tara'];const {document}=await page(t,{override:({url})=>url.pathname==='/api/quote'?json({...quote(),gateways:ids.map(id=>({id,name:'روش '+id,enabled:true}))}):undefined});
 for(const id of ids){const choice=document.querySelector(`[name=gateway][value="${id}"]`).closest('label'),mark=choice.querySelector('.gateway-mark'),img=mark.querySelector('img');assert.ok(img,id);assert.match(img.getAttribute('src'),new RegExp('^/assets/payments/'+id+'\\.(svg|png)$'));assert.equal(mark.textContent.trim(),'');assert.equal(img.getAttribute('alt'),'');assert.equal(img.getAttribute('aria-hidden'),'true');}
});
