const test=require('node:test');
const assert=require('node:assert/strict');
const fs=require('node:fs');
const path=require('node:path');
const vm=require('node:vm');
const {execFileSync}=require('node:child_process');
const sourcePath=path.join(__dirname,'../assets/persian-date.js'),source=fs.readFileSync(sourcePath,'utf8'),controls=fs.readFileSync(path.join(__dirname,'../assets/controls.js'),'utf8');
const pure={window:{},Intl,Date};vm.runInNewContext(source,pure);const D=pure.window.StorePersianDate;
let JSDOM;try{({JSDOM}=require('jsdom'));}catch(_){try{({JSDOM}=require(path.resolve(__dirname,'../../../../../manager/web/node_modules/jsdom')));}catch(_){}}
const domTest=(name,fn)=>test(name,{skip:!JSDOM&&'jsdom required for datepicker interaction tests'},fn);
async function until(check){for(let n=0;n<150;n++){if(check())return;await new Promise(resolve=>setTimeout(resolve,5));}assert.ok(check(),'expected datepicker state was not reached');}
function fixture(t,markup='<label for="schedule">شروع تخفیف</label><input id="schedule" name="startsAt" type="text" data-persian-date data-date-kind="datetime" required value="2026-11-23T09:00:00Z">'){
 const dom=new JSDOM('<!doctype html><html lang="fa" dir="rtl"><body><form novalidate><div class="ui-field">'+markup+'</div><button type="submit">ذخیره</button></form><button id="outside">بیرون</button></body></html>',{url:'http://shoptest.localhost/seller/campaigns',runScripts:'outside-only',pretendToBeVisual:true});t.after(()=>dom.window.close());const w=dom.window;w.eval(source);w.eval(controls);w.StoreControls.mount(w.document);return {w,document:w.document,native:w.document.querySelector('input[name]'),display:w.document.querySelector('.ui-date-text'),popover:w.document.querySelector('.ui-date-popover'),form:w.document.querySelector('form')};
}
const click=(w,el)=>{assert.ok(el,'expected button exists');el.dispatchEvent(new w.MouseEvent('click',{bubbles:true,cancelable:true}));};
const key=(w,el,value,extra={})=>el.dispatchEvent(new w.KeyboardEvent('keydown',{key:value,bubbles:true,cancelable:true,...extra}));
const type=(w,el,value)=>{el.value=value;el.dispatchEvent(new w.Event('input',{bubbles:true}));};

test('Jalali date/time conversion uses Tehran and returns UTC, including date rollover',()=>{
 assert.equal(D.toUTC(1405,9,2,12,30),'2026-11-23T09:00:00.000Z');
 assert.equal(D.toUTC(1405,1,1,0,0),'2026-03-20T20:30:00.000Z');
 assert.equal(JSON.stringify(D.fromUTC('2026-03-20T20:30:00Z')),JSON.stringify({year:1405,month:1,day:1,hour:0,minute:0}));
 assert.equal(D.format('2026-11-23T09:00:00Z'),'۱۴۰۵/۰۹/۰۲  ۱۲:۳۰');
});

test('Persian leap days and month lengths are validated by the native calendar rather than overflow',()=>{
 assert.equal(D.monthLength(1403,12),30);assert.equal(D.monthLength(1404,12),29);
 assert.equal(D.monthLength(1405,6),31);assert.equal(D.monthLength(1405,7),30);
 assert.equal(D.toUTC(1404,12,30,12,0),null);assert.equal(D.toUTC(1405,7,31,12,0),null);
 for(const args of [[1405,0,1],[1405,13,1],[1405,1,0],[1405,1,1,24],[1405,1,1,12,60],[1405,1.5,1]])assert.equal(D.toUTC(...args),null);
 assert.equal(D.parse('۱۴۰۳/۱۲/۳۰  ۰۹:۴۵','datetime'),'2025-03-20T06:15:00.000Z');
 assert.equal(D.parse('١٤٠٥/٠٩/٠٢ ١٢:٣٠','datetime'),'2026-11-23T09:00:00.000Z');
});

test('calendar and Tehran clock round trips across years, months and boundaries',()=>{
 for(const year of [1398,1399,1400,1401,1403,1404,1405,1410])for(let month=1;month<=12;month++)for(const day of [1,D.monthLength(year,month)]){
  const value=D.toUTC(year,month,day,12,17);assert.ok(value);const back=D.fromUTC(value);assert.equal(JSON.stringify(back),JSON.stringify({year,month,day,hour:12,minute:17}));
 }
});

test('historical Tehran DST gaps are rejected and real summer offsets are respected',()=>{
 assert.equal(D.toUTC(1401,1,2,0,0),null,'a skipped midnight must not silently move to another hour');
 assert.equal(D.toUTC(1400,4,1,12,0),'2021-06-22T07:30:00.000Z');
 assert.equal(D.toUTC(1405,4,1,12,0),'2026-06-22T08:30:00.000Z');
 const fold=D.toUTC(1401,6,30,23,30);assert.ok(fold);assert.equal(D.format(fold),'۱۴۰۱/۰۶/۳۰  ۲۳:۳۰');
});

test('browser host timezone never changes a UTC value or a date-only civil date',()=>{
 const script=`const fs=require('node:fs'),vm=require('node:vm');const c={window:{},Intl,Date};vm.runInNewContext(fs.readFileSync(${JSON.stringify(sourcePath)},'utf8'),c);const d=c.window.StorePersianDate;process.stdout.write(JSON.stringify([d.toUTC(1405,9,2,12,30),d.format('2026-11-23T09:00:00Z'),d.dateValue('2026-11-23','date'),d.dateValue('2026-11-23T12:30')]));`;
 const results=['UTC','America/Los_Angeles','Pacific/Auckland'].map(TZ=>execFileSync(process.execPath,['-e',script],{env:{...process.env,TZ},encoding:'utf8'}));assert.equal(results[0],results[1]);assert.equal(results[0],results[2]);
 assert.equal(D.dateValue('2026-11-23','date'),'2026-11-23T08:30:00.000Z');
 assert.equal(D.format(D.dateValue('2026-11-23','date'),{dateOnly:true}),'۱۴۰۵/۰۹/۰۲');
 assert.equal(D.dateValue('0001-01-01T00:00:00Z'),'');assert.equal(D.dateValue(''),'');
});

domTest('enhancement preserves raw UTC form values and labels while all native date widgets disappear',t=>{
 const f=fixture(t);assert.equal(f.native.value,'2026-11-23T09:00:00Z');assert.equal(f.display.value,'۱۴۰۵/۰۹/۰۲  ۱۲:۳۰');assert.equal(f.native.type,'text');assert.equal(f.native.tabIndex,-1);assert.equal(f.document.querySelector('label').htmlFor,f.display.id);assert.equal(f.document.querySelectorAll('input[type=date],input[type=datetime-local]').length,0);assert.equal(new f.w.FormData(f.form).get('startsAt'),'2026-11-23T09:00:00Z');
 f.w.StoreControls.mount(f.document);assert.equal(f.document.querySelectorAll('.ui-date').length,1);
});

domTest('native datetime markup can recover an ISO value that the browser rejects before enhancement',t=>{
 const f=fixture(t,'<label for="schedule">شروع</label><input id="schedule" name="startsAt" type="datetime-local" value="2026-11-23T09:00:00Z">');assert.equal(f.native.value,'2026-11-23T09:00:00Z');assert.equal(f.display.value,'۱۴۰۵/۰۹/۰۲  ۱۲:۳۰');
});

domTest('manual Persian and Arabic entry writes UTC; invalid leap dates cannot be submitted',t=>{
 const f=fixture(t);let changes=0;f.native.addEventListener('change',()=>changes++);
 type(f.w,f.display,'١٤٠٣/١٢/٣٠ ٠٩:٤٥');assert.equal(f.native.value,'2025-03-20T06:15:00.000Z');assert.equal(changes,1);
 type(f.w,f.display,'۱۴۰۴/۱۲/۳۰  ۰۹:۴۵');assert.equal(f.w.StoreControls.validate(f.form),false);assert.equal(f.document.activeElement,f.display);assert.equal(f.native.value,'2025-03-20T06:15:00.000Z','invalid draft must not overwrite the last UTC value');assert.ok(f.document.querySelector('.ui-field-error'));
 type(f.w,f.display,'۱۴۰۵/۰۹/۰۲ ۱۲:۳۰');assert.equal(f.w.StoreControls.validate(f.form),true);assert.equal(f.display.hasAttribute('aria-invalid'),false);
});

domTest('calendar browsing and year/time draft edits do not dirty the form before an explicit commit',async t=>{
 const f=fixture(t);let inputEvents=0,changes=0;f.form.addEventListener('input',()=>inputEvents++);f.native.addEventListener('change',()=>changes++);
 click(f.w,f.document.querySelector('.ui-date-open'));await until(()=>f.document.activeElement.matches('[data-day]'));
 assert.equal(f.popover.hidden,false);click(f.w,f.popover.querySelector('[data-mode=years]'));type(f.w,f.popover.querySelector('.ui-date-year-input'),'۱۴۰۳');key(f.w,f.popover.querySelector('.ui-date-year-input'),'Enter');
 click(f.w,f.popover.querySelector('[data-mode=months]'));click(f.w,f.popover.querySelector('[data-month="12"]'));click(f.w,f.popover.querySelector('[data-day="30"]'));
 type(f.w,f.popover.querySelector('[data-time=hour]'),'٠٩');type(f.w,f.popover.querySelector('[data-time=minute]'),'٤٥');
 assert.equal(inputEvents,0);assert.equal(changes,0);assert.equal(f.native.value,'2026-11-23T09:00:00Z');
 click(f.w,f.popover.querySelector('[data-apply]'));assert.equal(f.native.value,'2025-03-20T06:15:00.000Z');assert.equal(changes,1);assert.equal(inputEvents,1);assert.equal(f.popover.hidden,true);assert.equal(f.document.activeElement,f.display);
});

domTest('RTL keyboard arrows cross month boundaries and Escape closes the calendar before its enclosing modal',async t=>{
 const f=fixture(t,'<label for="schedule">شروع</label><input id="schedule" name="startsAt" type="text" data-persian-date data-date-kind="datetime" value="2026-04-20T08:30:00Z">');let escaped=0;f.document.addEventListener('keydown',event=>{if(event.key==='Escape')escaped++;});
 key(f.w,f.display,'ArrowDown');await until(()=>f.document.activeElement.matches('[data-day="31"]'));
 key(f.w,f.document.activeElement,'ArrowLeft');await until(()=>f.document.activeElement.matches('[data-day="1"]'));assert.match(f.popover.querySelector('.ui-date-grid').getAttribute('aria-label'),/اردیبهشت/);
 key(f.w,f.document.activeElement,'ArrowRight');await until(()=>f.document.activeElement.matches('[data-day="31"]'));assert.match(f.popover.querySelector('.ui-date-grid').getAttribute('aria-label'),/فروردین/);
 key(f.w,f.document.activeElement,'Escape');assert.equal(f.popover.hidden,true);assert.equal(f.document.activeElement,f.display);assert.equal(escaped,0);assert.equal(f.native.value,'2026-04-20T08:30:00Z');
});

domTest('min and max disable unavailable days; optional clear commits only an empty value',t=>{
 const f=fixture(t,'<label for="schedule">تاریخ</label><input id="schedule" name="startsAt" type="text" data-persian-date data-date-kind="date" value="2026-11-23" min="2026-11-22" max="2026-11-24">');
 assert.equal(f.native.value,'2026-11-23T08:30:00.000Z');assert.equal(f.display.value,'۱۴۰۵/۰۹/۰۲');click(f.w,f.document.querySelector('.ui-date-open'));
 assert.equal(f.popover.querySelector('[data-day="1"]').disabled,false);assert.equal(f.popover.querySelector('[data-day="3"]').disabled,false);assert.equal(f.popover.querySelector('[data-day="4"]').disabled,true);assert.equal(f.popover.querySelector('.ui-date-time'),null);
 click(f.w,f.popover.querySelector('[data-clear]'));assert.equal(f.native.value,'');assert.equal(f.display.value,'');assert.equal(f.w.StoreControls.validate(f.form),true);
});

domTest('invalid clock values and invalid years stay recoverable in the open calendar',t=>{
 const f=fixture(t);click(f.w,f.document.querySelector('.ui-date-open'));assert.equal(f.popover.querySelector('[data-clear]'),null,'required fields do not offer a clear action');
 type(f.w,f.popover.querySelector('[data-time=hour]'),'۹۹');click(f.w,f.popover.querySelector('[data-apply]'));assert.match(f.popover.querySelector('.ui-date-error').textContent,/ساعت/);assert.equal(f.popover.hidden,false);assert.equal(f.native.value,'2026-11-23T09:00:00Z');
 click(f.w,f.popover.querySelector('[data-mode=years]'));type(f.w,f.popover.querySelector('.ui-date-year-input'),'۴۰۰۰');key(f.w,f.popover.querySelector('.ui-date-year-input'),'Enter');assert.match(f.popover.querySelector('.ui-date-error').textContent,/سال شمسی معتبر/);
 type(f.w,f.popover.querySelector('.ui-date-year-input'),'۱۴۰۵');key(f.w,f.popover.querySelector('.ui-date-year-input'),'Enter');assert.ok(f.popover.querySelector('[data-day]'));
});

domTest('opening another date field and outside pointer dismiss uncommitted drafts',async t=>{
 const f=fixture(t);await until(()=>f.document.readyState==='complete');const second=f.document.createElement('input');second.name='endsAt';second.dataset.persianDate='';second.dataset.dateKind='datetime';second.value='2027-01-01T09:00:00Z';f.form.append(second);f.w.StoreControls.mount(second);
 const wrappers=f.document.querySelectorAll('.ui-date');click(f.w,wrappers[0].querySelector('.ui-date-open'));click(f.w,wrappers[0].querySelector('[data-day="3"]'));click(f.w,wrappers[1].querySelector('.ui-date-open'));assert.equal(wrappers[0].querySelector('.ui-date-popover').hidden,true);assert.equal(f.native.value,'2026-11-23T09:00:00Z');
 f.document.querySelector('#outside').dispatchEvent(new f.w.MouseEvent('pointerdown',{bubbles:true}));assert.equal(wrappers[1].querySelector('.ui-date-popover').hidden,true);assert.equal(second.value,'2027-01-01T09:00:00Z');
});

domTest('disabled controls and form reset preserve the canonical value and visible label',async t=>{
 const f=fixture(t);f.native.disabled=true;await Promise.resolve();assert.equal(f.display.disabled,true);assert.equal(f.document.querySelector('.ui-date-open').disabled,true);f.native.disabled=false;await Promise.resolve();
 type(f.w,f.display,'۱۴۰۳/۱۲/۳۰ ۰۹:۴۵');assert.equal(f.native.value,'2025-03-20T06:15:00.000Z');f.form.reset();await Promise.resolve();assert.equal(f.native.value,'2026-11-23T09:00:00Z');assert.equal(f.display.value,'۱۴۰۵/۰۹/۰۲  ۱۲:۳۰');
});
