const test=require('node:test'),assert=require('node:assert/strict'),fs=require('node:fs'),path=require('node:path');
let JSDOM;try{({JSDOM}=require('jsdom'));}catch{try{({JSDOM}=require(path.resolve(__dirname,'../../../../../manager/web/node_modules/jsdom')));}catch{}}
const source=name=>fs.readFileSync(path.join(__dirname,'../assets/'+name),'utf8');
const domTest=(name,fn)=>test(name,{skip:!JSDOM&&'jsdom is required'},fn);
function fixture(t,address={}){
 const dom=new JSDOM('<!doctype html><html lang="fa" dir="rtl"><body><main id="app"></main><div id="modal-root"></div></body></html>',{url:'http://store.localhost/account?tab=addresses',runScripts:'outside-only',pretendToBeVisual:true});
 t.after(()=>dom.window.close());const w=dom.window;w.HTMLElement.prototype.scrollIntoView=function(){};w.fetch=()=>{throw new Error('Location selectors must not contact another service');};
 w.eval(source('iran-locations.js'));w.eval(source('controls.js'));
 w.document.querySelector('#app').innerHTML='<form>'+w.StoreIranLocations.fields(address)+'</form>';const form=w.document.querySelector('form');w.StoreControls.mount(form);
 return {w,form,province:form.elements.province,city:form.elements.city};
}
function choose(w,select,value){const trigger=select.nextElementSibling.querySelector('.ui-select-trigger');trigger.click();const option=[...select.nextElementSibling.querySelectorAll('[data-value]')].find(el=>el.dataset.value===value);assert.ok(option,'expected dropdown option '+value);option.click();}

domTest('Iran catalogue includes every province and the full 1404 city-name projection',t=>{
 const {w}=fixture(t),L=w.StoreIranLocations;
 const expected=['آذربایجان شرقی','آذربایجان غربی','اردبیل','اصفهان','البرز','ایلام','بوشهر','تهران','چهارمحال و بختیاری','خراسان جنوبی','خراسان رضوی','خراسان شمالی','خوزستان','زنجان','سمنان','سیستان و بلوچستان','فارس','قزوین','قم','کردستان','کرمان','کرمانشاه','کهگیلویه و بویراحمد','گلستان','گیلان','لرستان','مازندران','مرکزی','هرمزگان','همدان','یزد'];
 assert.equal(L.sourceCityCount,1672);assert.equal(L.sourceYear,1404);assert.deepEqual([...L.provinces].sort(),expected.sort());
 assert.equal(L.provinces.reduce((sum,province)=>sum+L.cities(province).length,0),1459);
 for(const province of L.provinces){assert.ok(L.cities(province).length,province);assert.equal(L.cities(province).some(name=>/[0-9۰-۹]/.test(name)),false,province);assert.equal(new Set(L.cities(province)).size,L.cities(province).length);}
 assert.equal(L.cities('فارس').length,126);assert.ok(L.cities('تهران').includes('ری'));assert.ok(L.cities('گیلان').includes('پیربازار'));assert.ok(L.cities('البرز').includes('مهستان'));assert.ok(L.cities('قم').includes('قاهان'));
});

domTest('both location fields are searchable dropdowns and changing province clears the old city',t=>{
 const {w,form,province,city}=fixture(t);assert.equal(province.tagName,'SELECT');assert.equal(city.tagName,'SELECT');assert.equal(province.options.length,32);assert.equal(city.disabled,true);assert.equal(city.nextElementSibling.querySelector('.ui-select-trigger').disabled,true);
 choose(w,province,'گیلان');assert.equal(city.disabled,false);choose(w,city,'رشت');assert.equal(city.value,'رشت');
 choose(w,province,'فارس');assert.equal(city.value,'');assert.equal(city.validity.valueMissing,true);assert.equal([...city.options].some(option=>option.value==='رشت'),false);
 city.nextElementSibling.querySelector('.ui-select-trigger').click();const search=city.nextElementSibling.querySelector('input');assert.equal(search.hidden,false);search.value='شيراز';search.dispatchEvent(new w.Event('input',{bubbles:true}));
 const options=city.nextElementSibling.querySelectorAll('[data-value]');assert.equal(options.length,1);assert.equal(options[0].dataset.value,'شیراز');options[0].click();assert.equal(city.value,'شیراز');assert.equal(new w.FormData(form).get('city'),'شیراز');
 choose(w,province,'');assert.equal(city.value,'');assert.equal(city.disabled,true);assert.match(city.nextElementSibling.textContent,/ابتدا استان/);
});

domTest('all provinces populate their own city dropdown without leaking another province cities',t=>{
 const {w,province,city}=fixture(t);
 for(const name of w.StoreIranLocations.provinces){province.value=name;province.dispatchEvent(new w.Event('change',{bubbles:true}));assert.deepEqual([...city.options].slice(1).map(o=>o.value),[...w.StoreIranLocations.cities(name)]);assert.equal(city.value,'');assert.equal(city.disabled,false);}
});

domTest('editing saved addresses normalizes Persian spellings and retains historical city names only in that editor',t=>{
 const {w,province,city,form}=fixture(t,{province:'چهارمحال وبختياري',city:'شهر تاریخی ذخیره‌شده'});
 assert.equal(province.value,'چهارمحال و بختیاری');assert.equal(city.value,'شهر تاریخی ذخیره‌شده');assert.equal(w.StoreIranLocations.cities(province.value).includes(city.value),false);
 w.StoreControls.mount(form);choose(w,province,'گیلان');assert.equal(city.value,'');assert.equal([...city.options].some(o=>o.value==='شهر تاریخی ذخیره‌شده'),false);
 const other=fixture(t,{province:'خراسان رضوي',city:'بيدخت'});assert.equal(other.province.value,'خراسان رضوی');assert.equal(other.city.value,'بیدخت');
});

domTest('account address editing uses the shared dependent dropdowns and submits the selected city',async t=>{
 const {w}=fixture(t),doc=w.document,calls=[];
 const saved={id:'old-address',label:'خانه',address:{province:'گیلان',city:'رشت',name:'گیرنده نمونه',phone:'09120000103',postal:'1234567890',street:'خیابان نمونه، پلاک ۱'}};
 w.Storefront={session:{user:{id:'customer',name:'گیرنده نمونه',phone:'09120000103'}},settings:{modules:{}},escape:w.StoreControls.escape,icon:()=>'',money:String,toast(){},closeModal(){doc.querySelector('#modal-root').innerHTML='';},modal(title,html){doc.querySelector('#modal-root').innerHTML='<div class="modal">'+html+'</div>';const modal=doc.querySelector('.modal');w.StoreControls.mount(modal);return modal;},api:async(url,body)=>{calls.push({url,body});return body?{...body,id:'old-address'}:[saved];}};
 w.eval(source('customer.js'));await w.StoreCustomer.renderAccount();doc.querySelector('[data-edit-address]').click();
 const form=doc.querySelector('#customer-address-form'),province=form.elements.province,city=form.elements.city;assert.equal(city.tagName,'SELECT');assert.equal(city.value,'رشت');choose(w,province,'تهران');assert.equal(city.value,'');choose(w,city,'پردیس');
 form.dispatchEvent(new w.Event('submit',{bubbles:true,cancelable:true}));await Promise.resolve();await Promise.resolve();
 const save=calls.find(call=>call.body);assert.ok(save);assert.equal(save.body.address.province,'تهران');assert.equal(save.body.address.city,'پردیس');
});
