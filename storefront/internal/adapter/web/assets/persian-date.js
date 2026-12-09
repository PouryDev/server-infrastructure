/* Persian calendar input. Form values are UTC instants; presentation is always Asia/Tehran.
 * Date-only values use Tehran noon as a civil-date anchor, avoiding historical midnight DST gaps.
 * Calendar conversion delegates to the browser's ECMA-402 Persian calendar, not a guessed leap rule.
 */
(() => {
  'use strict';
  const ZONE='Asia/Tehran',DAY=86400000,MIN_YEAR=1,MAX_YEAR=3000;
  const months=['فروردین','اردیبهشت','خرداد','تیر','مرداد','شهریور','مهر','آبان','آذر','دی','بهمن','اسفند'];
  const weekdays=['شنبه','یکشنبه','دوشنبه','سه‌شنبه','چهارشنبه','پنجشنبه','جمعه'];
  const esc=value=>String(value??'').replace(/[&<>"']/g,char=>({'&':'&amp;','<':'&lt;','>':'&gt;','"':'&quot;',"'":'&#39;'}[char]));
  const digits=value=>String(value??'').replace(/[۰-۹]/g,char=>String('۰۱۲۳۴۵۶۷۸۹'.indexOf(char))).replace(/[٠-٩]/g,char=>String('٠١٢٣٤٥٦٧٨٩'.indexOf(char)));
  const num=value=>new Intl.NumberFormat('fa-IR',{useGrouping:false}).format(value);
  const calendar=new Intl.DateTimeFormat('en-US-u-ca-persian-nu-latn',{timeZone:'UTC',year:'numeric',month:'numeric',day:'numeric'});
  const tehranCalendar=new Intl.DateTimeFormat('en-US-u-ca-persian-nu-latn',{timeZone:ZONE,year:'numeric',month:'numeric',day:'numeric',hour:'2-digit',minute:'2-digit',second:'2-digit',hourCycle:'h23'});
  const tehranClock=new Intl.DateTimeFormat('en-US-u-ca-gregory-nu-latn',{timeZone:ZONE,year:'numeric',month:'numeric',day:'numeric',hour:'2-digit',minute:'2-digit',second:'2-digit',hourCycle:'h23'});
  const parts=(formatter,value)=>Object.fromEntries(formatter.formatToParts(new Date(value)).filter(part=>['year','month','day','hour','minute','second'].includes(part.type)).map(part=>[part.type,Number(part.value)]));
  const dayKey=value=>value.year*10000+value.month*100+value.day;
  const monthStarts=new Map();
  function gregorianDay(year,month,day){
    year=Number(year);month=Number(month);day=Number(day);
    if(!Number.isInteger(year)||year<MIN_YEAR||year>MAX_YEAR||!Number.isInteger(month)||month<1||month>12||!Number.isInteger(day)||day<1||day>31)return null;
    const wanted=year*10000+month*100+day;
    let low=Math.floor(Date.UTC(year+621,0,1)/DAY),high=Math.floor(Date.UTC(year+623,0,1)/DAY);
    while(low<=high){const mid=Math.floor((low+high)/2),actual=dayKey(parts(calendar,mid*DAY+DAY/2));if(actual===wanted)return mid;if(actual<wanted)low=mid+1;else high=mid-1;}
    return null;
  }
  function monthStart(year,month){const key=year+'-'+month;if(!monthStarts.has(key))monthStarts.set(key,gregorianDay(year,month,1));return monthStarts.get(key);}
  function monthLength(year,month){
    year=Number(year);month=Number(month);const start=monthStart(year,month);if(start===null)return 0;
    const next=month===12?gregorianDay(Number(year)+1,1,1):monthStart(Number(year),Number(month)+1);
    if(next!==null)return next-start;
    // The final supported year can still be measured through the native calendar.
    let count=28;while(count<32&&gregorianDay(year,month,count+1)!==null)count++;return count;
  }
  function civilUTC(year,month,day,hour=0,minute=0,second=0){
    const wanted=Date.UTC(year,month-1,day,hour,minute,second);
    const check=new Date(wanted);if(check.getUTCFullYear()!==year||check.getUTCMonth()+1!==month||check.getUTCDate()!==day)return null;
    let instant=wanted;
    for(let attempt=0;attempt<5;attempt++){const actual=parts(tehranClock,instant),asUTC=Date.UTC(actual.year,actual.month-1,actual.day,actual.hour,actual.minute,actual.second),difference=wanted-asUTC;if(!difference)break;instant+=difference;}
    const matches=value=>{const actual=parts(tehranClock,value);return actual.year===year&&actual.month===month&&actual.day===day&&actual.hour===hour&&actual.minute===minute&&actual.second===second;};
    if(!matches(instant))return null; // A historical spring clock gap is not a valid time.
    // During a historical autumn fold, choose the earlier occurrence consistently.
    for(const shift of [3600000,1800000])if(matches(instant-shift))instant-=shift;
    return new Date(instant).toISOString();
  }
  function toUTC(year,month,day,hour=0,minute=0){
    year=Number(year);month=Number(month);day=Number(day);hour=Number(hour);minute=Number(minute);
    if(!Number.isInteger(hour)||hour<0||hour>23||!Number.isInteger(minute)||minute<0||minute>59)return null;
    const epochDay=gregorianDay(year,month,day);if(epochDay===null)return null;
    const date=new Date(epochDay*DAY);return civilUTC(date.getUTCFullYear(),date.getUTCMonth()+1,date.getUTCDate(),hour,minute);
  }
  function fromUTC(value){
    if(!value||String(value).startsWith('0001'))return null;const time=Date.parse(value);if(!Number.isFinite(time))return null;
    const actual=parts(tehranCalendar,time);return {year:actual.year,month:actual.month,day:actual.day,hour:actual.hour,minute:actual.minute};
  }
  function dateValue(raw,kind='datetime'){
    if(!raw||String(raw).startsWith('0001'))return '';
    const value=String(raw).trim();
    const local=value.match(/^(\d{4})-(\d{2})-(\d{2})(?:T(\d{2}):(\d{2})(?::(\d{2}))?)?$/);
    if(local)return civilUTC(Number(local[1]),Number(local[2]),Number(local[3]),kind==='date'?12:Number(local[4]||0),kind==='date'?0:Number(local[5]||0),kind==='date'?0:Number(local[6]||0))||'';
    const time=Date.parse(value);if(!Number.isFinite(time))return '';
    return /Z$/i.test(value)?value:new Date(time).toISOString();
  }
  function format(value,options={}){const date=fromUTC(value);if(!date)return '';const pad=value=>num(value).padStart(2,'۰');return `${num(date.year)}/${pad(date.month)}/${pad(date.day)}${options.dateOnly?'':`  ${pad(date.hour)}:${pad(date.minute)}`}`;}
  function parse(value,kind){
    const match=digits(value).trim().match(/^(\d{1,4})[\/.-](\d{1,2})[\/.-](\d{1,2})(?:[ T]+(\d{1,2}):(\d{2}))?$/);
    if(!match||kind!=='date'&&match[4]===undefined||kind==='date'&&match[4]!==undefined)return null;
    return toUTC(Number(match[1]),Number(match[2]),Number(match[3]),kind==='date'?12:Number(match[4]),kind==='date'?0:Number(match[5]));
  }
  let sequence=0,active=null,started=false;
  const arrow=direction=>`<svg viewBox="0 0 24 24" aria-hidden="true"${direction==='right'?' class="ui-date-arrow-right"':''}><path d="m15 5-7 7 7 7"/></svg>`;
  const calendarIcon='<svg viewBox="0 0 24 24" aria-hidden="true"><rect x="3" y="5" width="18" height="16" rx="3"/><path d="M7 3v4m10-4v4M3 11h18"/><path d="M7 15h2m3 0h2m3 0h1M7 18h2m3 0h2"/></svg>';
  function enhance(native){
    if(native.dataset.uiDate)return;native.dataset.uiDate='1';
    const kind=native.dataset.dateKind==='date'||native.type==='date'?'date':'datetime',originalType=native.type;
    const raw=native.value||native.getAttribute('value')||'';native.type='text';native.value=dateValue(raw,kind);native.classList.add('ui-date-native');native.tabIndex=-1;native.setAttribute('aria-hidden','true');
    const id=native.id||(native.id='store-date-'+(++sequence)),label=document.querySelector(`label[for="${id}"]`)||native.closest('label');
    const labelText=native.getAttribute('aria-label')||[...(label?.childNodes||[])].filter(node=>node!==native&&node.getAttribute?.('aria-hidden')!=='true').map(node=>node.nodeType===3?node.textContent:node.matches?.('span')?node.textContent:'').join(' ').trim()||'تاریخ';
    const wrapper=document.createElement('div');wrapper.className='ui-date';wrapper.innerHTML=`<div class="ui-date-entry"><input class="ui-date-text" id="${esc(id)}-jalali" type="text" dir="ltr" autocomplete="off" maxlength="32" placeholder="${kind==='date'?'۱۴۰۵/۰۱/۰۱':'۱۴۰۵/۰۱/۰۱  ۱۲:۳۰'}" aria-label="${esc(labelText)}" aria-haspopup="dialog" aria-expanded="false" aria-controls="${esc(id)}-calendar" ${native.required?'aria-required="true"':''}><button type="button" class="ui-date-open" aria-label="انتخاب تاریخ ${esc(labelText)}" aria-controls="${esc(id)}-calendar" aria-expanded="false">${calendarIcon}</button></div><div class="ui-date-popover" id="${esc(id)}-calendar" role="dialog" aria-label="تقویم ${esc(labelText)}" hidden></div><span class="ui-date-announcement" aria-live="polite"></span>`;
    native.insertAdjacentElement('afterend',wrapper);
    const display=wrapper.querySelector('.ui-date-text'),openButton=wrapper.querySelector('.ui-date-open'),popover=wrapper.querySelector('.ui-date-popover'),announcement=wrapper.querySelector('.ui-date-announcement');
    if(label?.getAttribute('for')===id)label.setAttribute('for',display.id);
    if(native.getAttribute('aria-describedby'))display.setAttribute('aria-describedby',native.getAttribute('aria-describedby'));
    const host=native.closest('.panel-field,.ui-field,label')||wrapper;
    let draft=null,view=null,mode='days',yearPage=0,focusedDay=1,writing=false;
    const error=message=>{let node=host.querySelector('.ui-field-error');if(message){if(!node){node=document.createElement('small');node.className='ui-field-error';node.id=id+'-date-error';node.setAttribute('role','alert');host.append(node);}node.textContent=message;display.setAttribute('aria-invalid','true');native.setAttribute('aria-invalid','true');display.setAttribute('aria-describedby',[native.getAttribute('aria-describedby'),node.id].filter(Boolean).join(' '));}else{node?.remove();display.removeAttribute('aria-invalid');native.removeAttribute('aria-invalid');if(native.getAttribute('aria-describedby'))display.setAttribute('aria-describedby',native.getAttribute('aria-describedby'));else display.removeAttribute('aria-describedby');}};
    const rangeError=value=>{if(!value)return '';const min=dateValue(native.getAttribute('min'),kind),max=dateValue(native.getAttribute('max'),kind),key=kind==='date'?dayKey(fromUTC(value)):Date.parse(value);if(min&&key<(kind==='date'?dayKey(fromUTC(min)):Date.parse(min)))return 'تاریخ انتخاب‌شده زودتر از بازه مجاز است.';if(max&&key>(kind==='date'?dayKey(fromUTC(max)):Date.parse(max)))return 'تاریخ انتخاب‌شده بعد از بازه مجاز است.';return '';};
    function sync(){display.value=format(native.value,{dateOnly:kind==='date'});display.disabled=native.disabled;display.readOnly=native.readOnly;openButton.disabled=native.disabled||native.readOnly;display.setAttribute('aria-required',String(native.required));}
    function emit(type){writing=true;native.dispatchEvent(new Event(type,{bubbles:true}));writing=false;}
    function commit(value){const message=rangeError(value);if(message){native.setCustomValidity(message);error(message);return false;}native.value=value;native.setCustomValidity('');error('');sync();emit('input');emit('change');announcement.textContent=value?'تاریخ انتخاب شد: '+format(value,{dateOnly:kind==='date'}):'تاریخ پاک شد.';return true;}
    function place(){if(popover.hidden)return;const rect=wrapper.getBoundingClientRect(),width=Math.min(340,Math.max(280,window.innerWidth-24));popover.style.width=Math.min(width,window.innerWidth-24)+'px';const height=Math.min(popover.scrollHeight||470,window.innerHeight-24),below=window.innerHeight-rect.bottom-10,above=rect.top-10,top=below>=height?rect.bottom+7:above>=height?rect.top-height-7:Math.max(12,Math.min(window.innerHeight-height-12,rect.bottom+7));popover.style.left=Math.max(12,Math.min(window.innerWidth-width-12,rect.left))+'px';popover.style.top=top+'px';}
    function close(focus=false){popover.hidden=true;display.setAttribute('aria-expanded','false');openButton.setAttribute('aria-expanded','false');if(active===controller)active=null;if(focus)display.focus();}
    const disabledDay=(year,month,day)=>{const value=toUTC(year,month,day,12,0);if(!value)return true;const min=dateValue(native.getAttribute('min'),kind),max=dateValue(native.getAttribute('max'),kind),key=year*10000+month*100+day;return Boolean(min&&key<dayKey(fromUTC(min))||max&&key>dayKey(fromUTC(max)));};
    function render(focus=false){
      const today=fromUTC(new Date().toISOString()),year=view.year,month=view.month;
      const previousDisabled=mode==='years'?yearPage<=MIN_YEAR:year===MIN_YEAR&&month===1,nextDisabled=mode==='years'?yearPage+12>MAX_YEAR:year===MAX_YEAR&&month===12;
      let body='';
      if(mode==='days'){
        const first=monthStart(year,month),offset=(new Date(first*DAY).getUTCDay()+1)%7,length=monthLength(year,month);
        const cells=Array.from({length:42},(_,index)=>{const day=index-offset+1;if(day<1||day>length)return '<span class="ui-date-blank" role="gridcell" aria-disabled="true"></span>';const selected=draft.year===year&&draft.month===month&&draft.day===day,isToday=today.year===year&&today.month===month&&today.day===day;return `<button type="button" role="gridcell" class="ui-date-day ${selected?'is-selected':''} ${isToday?'is-today':''}" data-day="${day}" aria-label="${num(day)} ${months[month-1]} ${num(year)}" aria-selected="${selected}" ${isToday?'aria-current="date"':''} tabindex="${day===focusedDay?'0':'-1'}" ${disabledDay(year,month,day)?'disabled':''}>${num(day)}</button>`;});
        body=`<div class="ui-date-grid" role="grid" aria-label="${months[month-1]} ${num(year)}"><div class="ui-date-week" role="row">${weekdays.map(day=>`<span role="columnheader" aria-label="${day}">${day==='شنبه'?'ش':day==='یکشنبه'?'ی':day==='دوشنبه'?'د':day==='سه‌شنبه'?'س':day==='چهارشنبه'?'چ':day==='پنجشنبه'?'پ':'ج'}</span>`).join('')}</div>${Array.from({length:6},(_,row)=>`<div class="ui-date-week" role="row">${cells.slice(row*7,row*7+7).join('')}</div>`).join('')}</div>`;
      }else if(mode==='months')body=`<div class="ui-date-months" aria-label="انتخاب ماه">${months.map((name,index)=>`<button type="button" data-month="${index+1}" aria-pressed="${month===index+1}">${name}</button>`).join('')}</div>`;
      else body=`<div class="ui-date-year-entry"><label for="${esc(id)}-year">رفتن به سال</label><input type="text" inputmode="numeric" id="${esc(id)}-year" class="ui-date-year-input" value="${num(year)}" maxlength="4" aria-label="سال شمسی"><button type="button" data-year-go>برو</button></div><div class="ui-date-years" aria-label="انتخاب سال">${Array.from({length:12},(_,index)=>yearPage+index).filter(value=>value<=MAX_YEAR).map(value=>`<button type="button" data-year="${value}" aria-pressed="${value===year}">${num(value)}</button>`).join('')}</div>`;
      popover.innerHTML=`<div class="ui-date-header"><button type="button" class="ui-date-nav" data-move="-1" aria-label="${mode==='years'?'۱۲ سال قبل':'ماه قبل'}" ${previousDisabled?'disabled':''}>${arrow('right')}</button><div class="ui-date-heading"><button type="button" data-mode="months" aria-label="انتخاب ماه">${months[month-1]}</button><button type="button" data-mode="years" aria-label="انتخاب سال">${num(year)}</button></div><button type="button" class="ui-date-nav" data-move="1" aria-label="${mode==='years'?'۱۲ سال بعد':'ماه بعد'}" ${nextDisabled?'disabled':''}>${arrow('left')}</button></div>${body}${kind==='datetime'?`<div class="ui-date-time"><span>ساعت تهران</span><div dir="ltr"><label><span>ساعت</span><input type="text" inputmode="numeric" maxlength="2" data-time="hour" aria-label="ساعت" value="${num(draft.hour).padStart(2,'۰')}"></label><b aria-hidden="true">:</b><label><span>دقیقه</span><input type="text" inputmode="numeric" maxlength="2" data-time="minute" aria-label="دقیقه" value="${num(draft.minute).padStart(2,'۰')}"></label></div></div>`:''}<p class="ui-date-error" role="alert"></p><div class="ui-date-actions"><button type="button" data-today>امروز</button>${native.required?'':'<button type="button" data-clear>پاک کردن</button>'}<button type="button" class="ui-date-apply" data-apply>تأیید ${kind==='date'?'تاریخ':'تاریخ و ساعت'}</button></div><p class="ui-date-zone">${kind==='date'?'تقویم شمسی':'تقویم شمسی · ساعت تهران'}</p>`;
      place();if(focus)requestAnimationFrame(()=>{const target=mode==='days'?popover.querySelector(`[data-day="${focusedDay}"]:not(:disabled)`):mode==='months'?popover.querySelector(`[data-month="${month}"]`):popover.querySelector(`[data-year="${year}"]`);(target||popover.querySelector('button:not(:disabled)'))?.focus();});
    }
    function open(){if(native.disabled||native.readOnly)return;if(active&&active!==controller)active.close();active=controller;draft=fromUTC(native.value)||fromUTC(new Date().toISOString());view={year:draft.year,month:draft.month};focusedDay=draft.day;mode='days';yearPage=Math.max(MIN_YEAR,view.year-5);popover.hidden=false;display.setAttribute('aria-expanded','true');openButton.setAttribute('aria-expanded','true');render(true);}
    const controller={native,wrapper,close,place};native.focusDateUI=()=>display.focus();native.closeDateUI=close;
    openButton.addEventListener('click',()=>popover.hidden?open():close(true));
    display.addEventListener('keydown',event=>{if(event.key==='ArrowDown'||event.key==='F4'){event.preventDefault();open();}else if(event.key==='Escape'&&!popover.hidden){event.preventDefault();event.stopPropagation();close(true);}});
    display.addEventListener('input',event=>{event.stopPropagation();const raw=display.value.trim(),value=raw?parse(raw,kind):'',message=raw&&!value?kind==='date'?'تاریخ را به شکل ۱۴۰۵/۰۱/۰۱ وارد کنید.':'تاریخ و ساعت را به شکل ۱۴۰۵/۰۱/۰۱ ۱۲:۳۰ وارد کنید.':rangeError(value);native.setCustomValidity(message);if(!message)native.value=value;if(display.hasAttribute('aria-invalid'))error(message);emit('input');if(!message)emit('change');});
    display.addEventListener('change',event=>event.stopPropagation());
    display.addEventListener('blur',()=>{if(!native.validity.valid&&display.value.trim())error(native.validationMessage);else if(native.validity.valid)sync();});
    native.addEventListener('change',()=>{if(!writing){const value=dateValue(native.value,kind);native.value=value;native.setCustomValidity(rangeError(value));sync();}});
    native.addEventListener('invalid',event=>{event.preventDefault();error(native.validity.valueMissing?'تاریخ را انتخاب کنید.':native.validationMessage||'تاریخ انتخاب‌شده معتبر نیست.');display.focus();});
    native.form?.addEventListener('reset',()=>queueMicrotask(()=>{native.value=dateValue(native.value,kind);native.setCustomValidity('');error('');sync();close();}));
    wrapper.addEventListener('focusout',event=>{if(event.relatedTarget&&wrapper.contains(event.relatedTarget))return;setTimeout(()=>{if(!wrapper.contains(document.activeElement))close();},0);});
    popover.addEventListener('input',event=>{event.stopPropagation();if(event.target.matches('[data-time]')){const key=event.target.dataset.time,value=digits(event.target.value).trim();draft[key]=/^\d{1,2}$/.test(value)?Number(value):NaN;}});
    popover.addEventListener('change',event=>event.stopPropagation());
    function changeMonth(delta){let index=view.year*12+view.month-1+delta,year=Math.floor(index/12),month=index%12+1;if(year<MIN_YEAR||year>MAX_YEAR)return;view={year,month};focusedDay=Math.min(focusedDay,monthLength(year,month));render(true);}
    function selectYear(value){value=Number(digits(value));if(!Number.isInteger(value)||value<MIN_YEAR||value>MAX_YEAR){popover.querySelector('.ui-date-error').textContent='سال شمسی معتبر وارد کنید.';return;}view.year=value;focusedDay=Math.min(focusedDay,monthLength(view.year,view.month));mode='days';render(true);}
    popover.addEventListener('click',event=>{
      const button=event.target.closest('button');if(!button)return;
      if(button.hasAttribute('data-mode')){mode=button.dataset.mode;yearPage=Math.max(MIN_YEAR,view.year-5);render(true);}
      else if(button.hasAttribute('data-move')){const delta=Number(button.dataset.move);if(mode==='years'){yearPage=Math.max(MIN_YEAR,Math.min(MAX_YEAR-11,yearPage+delta*12));render();}else changeMonth(delta);}
      else if(button.hasAttribute('data-day')){draft={...draft,...view,day:Number(button.dataset.day)};focusedDay=draft.day;render(true);}
      else if(button.hasAttribute('data-month')){view.month=Number(button.dataset.month);focusedDay=Math.min(focusedDay,monthLength(view.year,view.month));mode='days';render(true);}
      else if(button.hasAttribute('data-year'))selectYear(button.dataset.year);
      else if(button.hasAttribute('data-year-go'))selectYear(popover.querySelector('.ui-date-year-input').value);
      else if(button.hasAttribute('data-today')){draft=fromUTC(new Date().toISOString());view={year:draft.year,month:draft.month};focusedDay=draft.day;mode='days';render(true);}
      else if(button.hasAttribute('data-clear')){commit('');close(true);}
      else if(button.hasAttribute('data-apply')){const value=toUTC(draft.year,draft.month,draft.day,kind==='date'?12:draft.hour,kind==='date'?0:draft.minute),message=!value?'تاریخ یا ساعت معتبر نیست؛ ساعت را از ۰۰ تا ۲۳ و دقیقه را از ۰۰ تا ۵۹ انتخاب کنید.':rangeError(value);if(message){popover.querySelector('.ui-date-error').textContent=message;return;}if(commit(value))close(true);}
    });
    popover.addEventListener('keydown',event=>{
      if(event.key==='Escape'){event.preventDefault();event.stopPropagation();close(true);return;}
      if(event.target.matches('.ui-date-year-input')&&event.key==='Enter'){event.preventDefault();selectYear(event.target.value);return;}
      if(event.target.matches('[data-time]')&&['ArrowUp','ArrowDown'].includes(event.key)){event.preventDefault();const key=event.target.dataset.time,max=key==='hour'?24:60;draft[key]=((Number.isFinite(draft[key])?draft[key]:0)+(event.key==='ArrowUp'?1:-1)+max)%max;event.target.value=num(draft[key]).padStart(2,'۰');return;}
      if(!event.target.matches('[data-day]'))return;
      if(event.key==='PageUp'||event.key==='PageDown'){event.preventDefault();changeMonth((event.key==='PageUp'?-1:1)*(event.shiftKey?12:1));return;}
      const day=Number(event.target.dataset.day),epoch=gregorianDay(view.year,view.month,day),weekday=(new Date(epoch*DAY).getUTCDay()+1)%7,delta={ArrowRight:-1,ArrowLeft:1,ArrowUp:-7,ArrowDown:7,Home:-weekday,End:6-weekday}[event.key];
      if(delta===undefined)return;event.preventDefault();const next=parts(calendar,(epoch+delta)*DAY+DAY/2);if(next.year<MIN_YEAR||next.year>MAX_YEAR||disabledDay(next.year,next.month,next.day))return;view={year:next.year,month:next.month};focusedDay=next.day;render(true);
    });
    if(typeof MutationObserver!=='undefined')new MutationObserver(()=>{sync();if(!popover.hidden)render();}).observe(native,{attributes:true,attributeFilter:['disabled','readonly','required','min','max']});
    if(raw&&!native.value&&!String(raw).startsWith('0001'))native.setCustomValidity('تاریخ ثبت‌شده معتبر نیست؛ تاریخ را دوباره انتخاب کنید.');
    sync();native.setAttribute('data-date-kind',kind);native.dataset.originalDateType=originalType;
  }
  function mount(root=document){const selector='input[type=date],input[type=datetime-local],input[data-persian-date]';[...(root.matches?.(selector)?[root]:[]),...(root.querySelectorAll?.(selector)||[])].forEach(enhance);}
  function start(){if(started)return;started=true;mount();document.addEventListener('pointerdown',event=>{if(active&&!active.wrapper.contains(event.target))active.close();});const reposition=()=>{if(active){if(!active.native.isConnected)active.close();else active.place();}};window.addEventListener('resize',reposition);document.addEventListener('scroll',reposition,true);window.visualViewport?.addEventListener('resize',reposition);if(typeof MutationObserver!=='undefined')new MutationObserver(records=>{for(const record of records)for(const node of record.addedNodes)if(node.nodeType===1)mount(node);if(active&&!active.native.isConnected)active.close();}).observe(document.body,{childList:true,subtree:true});}
  window.StorePersianDate={mount,toUTC,fromUTC,format,dateValue,parse,monthLength,months:[...months],timeZone:ZONE};
  if(typeof document!=='undefined'){if(document.readyState==='loading')document.addEventListener('DOMContentLoaded',start,{once:true});else start();}
})();
