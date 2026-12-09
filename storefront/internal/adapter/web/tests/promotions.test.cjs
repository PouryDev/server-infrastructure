const {test}=require('node:test');
const assert=require('node:assert/strict');
const fs=require('node:fs');
const vm=require('node:vm');
const source=fs.readFileSync(require('node:path').join(__dirname,'../assets/storefront.js'),'utf8');
const helper=source.slice(source.indexOf('function displayVariant('),source.indexOf('function card('));

test('public campaign prices match checkout discounts without changing authoritative prices',()=>{
 const state={settings:{modules:{discounts:true},promotions:[{kind:'percent',value:15,cap:0,products:['p'],startsAt:'2020-01-01',endsAt:'2036-01-01'}]}};
 const display=vm.runInNewContext(helper+';displayVariant',{state,Date,Math,normalizeLabel:s=>s.toLowerCase()});
 const product={id:'p',category:'تابلو'},variant={id:'v',price:15800000,stock:2};
 const shown=display(product,variant);
 assert.equal(shown.price,13430000);assert.equal(shown.oldPrice,15800000);
 assert.equal(variant.price,15800000,'checkout must still receive the original unit price');
 assert.equal(display({id:'other'},variant).price,15800000);
 state.settings.promotions[0].cap=500000;
 assert.equal(display(product,variant).price,15300000);
 state.settings.promotions[0].endsAt='2021-01-01';
 assert.equal(display(product,variant).price,15800000);
 state.settings.promotions[0].endsAt='2036-01-01';state.settings.modules.discounts=false;
 assert.equal(display(product,variant).price,15800000);
});
