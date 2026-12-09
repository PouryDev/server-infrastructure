const test=require('node:test');
const assert=require('node:assert/strict');
const fs=require('node:fs');
const path=require('node:path');
let JSDOM;try{({JSDOM}=require('jsdom'));}catch(_){try{({JSDOM}=require(path.resolve(__dirname,'../../../../../manager/web/node_modules/jsdom')));}catch(_){}}
const source=fs.readFileSync(path.join(__dirname,'../assets/categories.js'),'utf8');
const domTest=(name,fn)=>test(name,{skip:!JSDOM&&'jsdom required for category directory interaction tests'},fn);
const category=(id,name,parentId=null,extra={})=>({id,name,parentId,active:true,position:0,...extra});
const catalog=[category('women','لباس زنانه',null,{image:'/assets/images/category-2.png',productCount:6,position:1}),category('men','لباس مردانه',null,{productCount:4,position:2}),category('home','لوازم خانه',null,{image:'https://untrusted.example/image.jpg',position:3}),category('dress','پیراهن زنانه','women',{image:'/media/dress.jpg',productCount:3}),category('coat','پالتو زنانه','women',{image:'/assets/coat.jpg',productCount:3}),category('wool','پالتو پشمی','coat',{productCount:1}),category('shirt','پیراهن مردانه','men',{productCount:4}),category('archived','دسته بایگانی',null,{active:false}),category('archived-child','زیرگروه بایگانی','archived')];
function fixture(t,{route='/categories',categories=catalog,width=390}={}){
 const dom=new JSDOM('<!doctype html><html lang="fa" dir="rtl"><body><main id="app"></main></body></html>',{url:'http://shoptest.localhost'+route,runScripts:'outside-only',pretendToBeVisual:true});t.after(()=>dom.window.close());const w=dom.window;w.innerWidth=width;let requests=0;
 const escape=value=>String(value??'').replace(/[&<>"']/g,char=>({'&':'&amp;','<':'&lt;','>':'&gt;','"':'&quot;',"'":'&#39;'}[char]));w.fetch=()=>{requests++;throw new Error('category directory must use the cached taxonomy');};w.Storefront={taxonomy:{categories},settings:{name:'فروشگاه'},escape,icon:name=>'<svg class="icon" data-icon="'+name+'" viewBox="0 0 24 24"></svg>'};w.eval(source);w.StoreCategories.render();return {w,document:w.document,get requests(){return requests;}};
}
const click=(w,el,extra={})=>{assert.ok(el,'control must exist');return el.dispatchEvent(new w.MouseEvent('click',{bubbles:true,cancelable:true,button:0,...extra}));};
function input(w,el,value){el.value=value;el.dispatchEvent(new w.Event('input',{bubbles:true}));}


domTest('the root directory shows every active root with a direct product link and does not select a default category',t=>{
 const f=fixture(t);assert.equal(f.requests,0);assert.equal(f.document.querySelectorAll('.category-directory-card').length,3);assert.equal(new URL(f.w.location.href).search,'');assert.equal(f.document.querySelector('[data-category-id="women"] .category-directory-card-main').getAttribute('href'),'/shop?category='+encodeURIComponent('لباس زنانه'));assert.equal(f.document.querySelector('.category-directory-leaf'),null);
});
domTest('subcategories are accessible through actual product links without opening a dead-end intermediate page',t=>{
 const f=fixture(t);const links=[...f.document.querySelector('[data-category-id="women"] .category-directory-children').querySelectorAll('a')];assert.equal(links.length,2);assert.ok(links.some(a=>a.getAttribute('href')==='/shop?category='+encodeURIComponent('پالتو زنانه')));assert.equal(f.requests,0);
});
domTest('a deep category query shows the matching branch and its parents',t=>{
 const f=fixture(t,{route:'/categories?category='+encodeURIComponent('پالتو زنانه')});assert.equal(f.document.querySelectorAll('.category-directory-card').length,2);assert.match(f.document.querySelector('[data-category-id="wool"] .category-directory-parent').textContent,/لباس زنانه \/ پالتو زنانه/);assert.equal(f.requests,0);
});
domTest('leaf categories are direct shopping destinations',t=>{
 const f=fixture(t,{route:'/categories?category='+encodeURIComponent('پالتو پشمی')});assert.equal(f.document.querySelectorAll('.category-directory-card').length,1);assert.equal(f.document.querySelector('.category-directory-card-main').getAttribute('href'),'/shop?category='+encodeURIComponent('پالتو پشمی'));assert.equal(f.document.querySelector('.category-directory-empty'),null);
});
domTest('search normalizes Arabic keyboard variants while preserving focus',t=>{
 const f=fixture(t),search=f.document.querySelector('#category-directory-query');search.focus();input(f.w,search,'پيراهن');assert.equal(f.document.querySelectorAll('.category-directory-card').length,2);assert.equal(f.document.activeElement,search);assert.equal(f.document.querySelector('.category-directory-clear').hidden,false);input(f.w,search,'پشمي');assert.equal(f.document.querySelectorAll('.category-directory-card').length,1);assert.equal(f.requests,0);
});
domTest('clearing no-result search restores the whole directory and keyboard focus',t=>{
 const f=fixture(t),search=f.document.querySelector('#category-directory-query');input(f.w,search,'نام کاملاً ناموجود');assert.match(f.document.querySelector('.category-directory-empty h2').textContent,/پیدا نشد/);click(f.w,f.document.querySelector('[data-category-reset]'));assert.equal(search.value,'');assert.equal(f.document.activeElement,search);assert.equal(f.document.querySelectorAll('.category-directory-card').length,3);
});
domTest('missing images and failed images use a fallback; untrusted images never load',t=>{
 const f=fixture(t);assert.ok(f.document.querySelector('[data-category-id="men"] .category-directory-placeholder:not([hidden])'));assert.equal(f.document.querySelector('[data-category-id="home"] img'),null);const img=f.document.querySelector('[data-category-id="women"] img');img.dispatchEvent(new f.w.Event('error'));assert.equal(img.hidden,true);assert.equal(img.nextElementSibling.hidden,false);
});
domTest('archived ancestors hide the complete branch and an empty taxonomy has a shopping action',t=>{
 const f=fixture(t);assert.doesNotMatch(f.document.querySelector('#app').textContent,/بایگانی/);const empty=fixture(t,{categories:[]});assert.equal(empty.document.querySelector('.category-directory-empty .btn-primary').getAttribute('href'),'/shop');assert.equal(empty.requests,0);
});
domTest('canonical category slugs are preferred over query URLs',t=>{
 const f=fixture(t,{categories:[category('boards','تابلو',null,{slug:'boards'})]});assert.equal(f.document.querySelector('.category-directory-card-main').getAttribute('href'),'/category/boards');
});
