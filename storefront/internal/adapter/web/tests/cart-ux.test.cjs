const test=require('node:test');
const assert=require('node:assert/strict');
const fs=require('node:fs');
const path=require('node:path');
let JSDOM;
try{({JSDOM}=require('jsdom'));}catch(_){try{({JSDOM}=require(path.resolve(__dirname,'../../../../../manager/web/node_modules/jsdom')));}catch(_){}}
const source=fs.readFileSync(path.join(__dirname,'../assets/storefront.js'),'utf8');
const variantValueSource=source.slice(source.indexOf('function meaningfulVariantValue('),source.indexOf('\nfunction ',source.indexOf('function meaningfulVariantValue(')));
const cartSource=source.slice(source.indexOf('function cart(){'),source.indexOf('\nfunction login('));
const saveSource=source.slice(source.indexOf('function saveCart(){'),source.indexOf('\nfunction cartItems()'));
const domTest=(name,fn)=>test(name,{skip:!JSDOM&&'jsdom is required for DOM interaction tests'},fn);
function fixture(t,{cart,stock=8,products,theme}={}){
 const dom=new JSDOM('<!doctype html><html lang="fa" dir="rtl"><body><main id="app"></main></body></html>',{url:'http://shoptest.localhost/order',runScripts:'outside-only',pretendToBeVisual:true});t.after(()=>dom.window.close());const w=dom.window;if(theme){w.document.documentElement.setAttribute('data-storefront-template',theme);w.eval(fs.readFileSync(path.join(__dirname,'../assets/hamid.js'),'utf8'));}
 const product={id:'p1',slug:'shirt',name:'پیراهن نمونه',active:true,image:'/assets/shirt.jpg',variants:[{id:'v1',name:'آبی / متوسط',sku:'SKU-1',price:2000000,oldPrice:2500000,stock}]};
 w.initialCart=cart||[{productId:'p1',variantId:'v1',quantity:1,attachments:['upload-a']},{productId:'p1',variantId:'v1',quantity:1,attachments:['upload-b']}];w.initialProducts=products||[product];
 w.eval(`const $=(s,r=document)=>r.querySelector(s),$$=(s,r=document)=>[...r.querySelectorAll(s)];const esc=v=>String(v??'').replace(/[&<>"']/g,c=>({'&':'&amp;','<':'&lt;','>':'&gt;','"':'&quot;',"'":'&#39;'}[c]));const image=esc,num=v=>new Intl.NumberFormat('fa-IR').format(v),money=v=>num(v/10),icon=()=>'<svg></svg>';const state={cart:initialCart,products:initialProducts};const detailedProducts=new Map(initialProducts.map(p=>[p.id,p]));const productInStock=p=>p.variants.some(v=>v.stock>0),card=p=>'<article>'+esc(p.name)+'</article>',rail=()=>'',bindCards=()=>{},empty=(title,sub)=>'<div class="empty"><h3>'+esc(title)+'</h3><p>'+esc(sub)+'</p><a class="btn-primary" href="/shop">مشاهده محصولات</a></div>';const saves=[];let headerCount=0,footerCount=0;function save(key,value){saves.push({key,value:JSON.parse(JSON.stringify(value))});}function header(){headerCount++;}function footer(){footerCount++;}${variantValueSource}\n${saveSource}\n${cartSource}\nwindow.cartUX={render:cart,get lines(){return state.cart},get saves(){return saves},get headerCount(){return headerCount},get footerCount(){return footerCount}};`);
 w.cartUX.render();const click=selector=>{const el=w.document.querySelector(selector);assert.ok(el,'control exists: '+selector);el.dispatchEvent(new w.MouseEvent('click',{bubbles:true,cancelable:true}));};
 return {w,click,get checkout(){return w.document.querySelector('.summary a[href="/checkout"]')},get rows(){return w.document.querySelectorAll('[data-cart-line]')}};
}

domTest('cart quantity changes only the selected row when a variant has different attachments',t=>{
 const f=fixture(t);f.click('[data-cart-line="1"] [data-qty="1"]');
 assert.equal(f.w.cartUX.lines[0].quantity,1);assert.equal(f.w.cartUX.lines[1].quantity,2);
 assert.deepEqual(Array.from(f.w.cartUX.lines[0].attachments),['upload-a']);assert.deepEqual(Array.from(f.w.cartUX.lines[1].attachments),['upload-b']);
 assert.equal(f.w.cartUX.saves.at(-1).key,'storefront:cart');assert.equal(f.w.cartUX.saves.at(-1).value[1].quantity,2);
 assert.equal(f.w.cartUX.headerCount,1);assert.equal(f.w.cartUX.footerCount,1);assert.equal(f.w.document.activeElement.dataset.lineIndex,'1');
});

domTest('cart removes only the selected attachment row and preserves the other uploaded files',t=>{
 const f=fixture(t);f.click('[data-cart-line="1"] [data-remove]');assert.equal(f.w.cartUX.lines.length,1);assert.deepEqual(Array.from(f.w.cartUX.lines[0].attachments),['upload-a']);assert.equal(f.rows.length,1);assert.ok(f.checkout);
});

domTest('Hamid presentation keeps authoritative totals, stock limits and focus after removing the final item',t=>{
 const f=fixture(t,{theme:'hamid-diamond',stock:2,cart:[{productId:'p1',variantId:'v1',quantity:1}]});
 assert.ok(f.w.document.querySelector('.hd-cart .hd-cart-summary a[href="/checkout"]'));assert.equal(f.rows.length,1);
 f.click('[data-qty="1"]');assert.equal(f.w.cartUX.lines[0].quantity,2);assert.equal(f.w.document.querySelector('[data-qty="1"]').disabled,true);assert.match(f.w.document.querySelector('.summary-row.total').textContent,/۴۰۰٬۰۰۰/);
 f.click('[data-remove]');assert.equal(f.w.cartUX.lines.length,0);assert.equal(f.w.document.querySelector('.hd-cart-summary'),null);const heading=f.w.document.querySelector('[data-cart-empty-title]');assert.ok(heading);assert.equal(f.w.document.activeElement,heading);assert.equal(f.w.document.querySelector('.hd-cart-empty .btn-primary').getAttribute('href'),'/shop');
});

domTest('Hamid presentation retains the blocking notice and repair action for changed stock',t=>{
 const f=fixture(t,{theme:'hamid-diamond',stock:2,cart:[{productId:'p1',variantId:'v1',quantity:4}]});assert.equal(f.checkout,null);assert.ok(f.w.document.querySelector('.hd-cart-summary button[disabled]'));assert.match(f.w.document.querySelector('.cart-item-notice').textContent,/موجودی/);
 f.click('[data-cart-fix]');assert.equal(f.w.cartUX.lines[0].quantity,2);assert.ok(f.checkout);assert.equal(f.w.document.querySelector('.cart-item-notice'),null);
});

domTest('decreasing one attachment row to zero removes only that row',t=>{
 const f=fixture(t);f.click('[data-cart-line="1"] [data-qty="-1"]');assert.equal(f.w.cartUX.lines.length,1);assert.deepEqual(Array.from(f.w.cartUX.lines[0].attachments),['upload-a']);
});

domTest('out-of-stock lines block checkout with an inline removal action and useful empty state',t=>{
 const f=fixture(t,{stock:0,cart:[{productId:'p1',variantId:'v1',quantity:1}]});assert.equal(f.checkout,null);assert.ok(f.w.document.querySelector('.summary button[disabled]'));assert.match(f.w.document.querySelector('.cart-item-notice').textContent,/ناموجود/);
 assert.equal(f.w.document.querySelector('[data-qty="1"]').disabled,true);f.click('[data-remove]');assert.equal(f.w.cartUX.lines.length,0);assert.match(f.w.document.querySelector('.empty').textContent,/سبد خرید شما خالی است/);assert.equal(f.w.document.querySelector('.empty a').getAttribute('href'),'/shop');
});

domTest('unresolved product and removed variant are retained visibly until the shopper removes or reselects them',t=>{
 const f=fixture(t,{cart:[{productId:'deleted',variantId:'missing',quantity:1},{productId:'p1',variantId:'old-size',quantity:2}]});assert.equal(f.w.cartUX.lines.length,2);assert.equal(f.rows.length,2);assert.equal(f.checkout,null);
 assert.match(f.rows[0].textContent,/دیگر برای خرید در دسترس نیست/);assert.equal(f.rows[0].querySelector('.cart-reselect').getAttribute('href'),'/shop');
 assert.match(f.rows[1].textContent,/رنگ یا سایز/);assert.equal(f.rows[1].querySelector('.cart-reselect').getAttribute('href'),'/products/shirt');assert.equal(f.w.cartUX.saves.length,0,'render must not silently delete stale cart data');
 f.click('[data-cart-line="0"] [data-remove]');assert.equal(f.w.cartUX.lines.length,1);assert.equal(f.w.cartUX.lines[0].variantId,'old-size');
});

domTest('aggregate stock is enforced across separately attached copies and a one-click repair re-enables checkout',t=>{
 const f=fixture(t,{stock:3,cart:[{productId:'p1',variantId:'v1',quantity:1,attachments:['a']},{productId:'p1',variantId:'v1',quantity:3,attachments:['b']}]});assert.equal(f.checkout,null);
 assert.equal(f.w.document.querySelectorAll('[data-qty="1"]:disabled').length,2);assert.match(f.rows[1].textContent,/مجموع تعداد/);assert.equal(f.rows[1].querySelector('[data-cart-fix]').dataset.cartFix,'2');
 f.click('[data-cart-line="1"] [data-cart-fix]');assert.equal(f.w.cartUX.lines[0].quantity,1);assert.equal(f.w.cartUX.lines[1].quantity,2);assert.ok(f.checkout);assert.equal(f.w.document.querySelectorAll('.cart-item-notice').length,0);
});

domTest('stock reduction offers direct correction rather than requiring many decrement clicks',t=>{
 const f=fixture(t,{stock:2,cart:[{productId:'p1',variantId:'v1',quantity:40}]});assert.equal(f.checkout,null);assert.match(f.w.document.querySelector('[data-cart-fix]').textContent,/۲/);f.click('[data-cart-fix]');assert.equal(f.w.cartUX.lines[0].quantity,2);assert.ok(f.checkout);assert.equal(f.w.document.querySelector('[data-qty="1"]').disabled,true);
});

domTest('invalid stored quantity cannot yield an enabled checkout or a NaN total',t=>{
 const f=fixture(t,{cart:[{productId:'p1',variantId:'v1',quantity:-2}]});assert.equal(f.checkout,null);assert.match(f.w.document.querySelector('.cart-item-notice').textContent,/معتبر نیست/);assert.doesNotMatch(f.w.document.querySelector('.summary').textContent,/NaN/);f.click('[data-cart-fix]');assert.equal(f.w.cartUX.lines[0].quantity,1);assert.ok(f.checkout);
});

domTest('an inactive product cannot be purchased or linked to a broken product route',t=>{
 const f=fixture(t,{cart:[{productId:'p2',variantId:'v2',quantity:1}],products:[{id:'p2',active:false,slug:'old',name:'محصول قدیمی',image:'/assets/old.jpg',variants:[{id:'v2',stock:10,price:100000}]}]});assert.equal(f.checkout,null);assert.equal(f.w.document.querySelector('.cart-line a[href="/products/old"]'),null);assert.match(f.w.document.querySelector('.cart-item-notice').textContent,/در دسترس نیست/);
});
