(() => {
  'use strict';
  const escape = value => String(value ?? '').replace(/[&<>"']/g, c => ({'&':'&amp;','<':'&lt;','>':'&gt;','"':'&quot;',"'":'&#39;'}[c]));
  const closeIcon = () => '<svg class="ui-close-icon" viewBox="0 0 24 24" aria-hidden="true" focusable="false"><path d="m6 6 12 12M18 6 6 18"/></svg>';
  const normalizeDigits = value => String(value ?? '').replace(/[۰-۹]/g, c => String('۰۱۲۳۴۵۶۷۸۹'.indexOf(c))).replace(/[٠-٩]/g, c => String('٠١٢٣٤٥٦٧٨٩'.indexOf(c))).replace(/[٬,]/g, '').replace(/٫/g, '.');
  const normalizeTag = value => String(value ?? '').normalize('NFKC').replace(/[يى]/g,'ی').replace(/ك/g,'ک').replace(/‌/g,' ').trim().replace(/\s+/g,' ').toLowerCase();
  let sequence = 0;
  let activeSelect=null;
  const fieldID = name => `store-field-${String(name).replace(/[^a-zA-Z0-9-]/g,'-')}-${++sequence}`;
  const field = ({name,label,value='',type='text',help='',placeholder='',required=false}) => {
    const id=fieldID(name);
    return `<div class="ui-field"><label for="${id}">${escape(label)}${required?'<span class="ui-required" aria-hidden="true">*</span>':''}</label><input id="${id}" class="panel-input" name="${escape(name)}" type="${escape(type)}" value="${escape(value)}" placeholder="${escape(placeholder)}" ${required?'required':''} ${help?`aria-describedby="${id}-help"`:''}>${help?`<small id="${id}-help">${escape(help)}</small>`:''}</div>`;
  };
  const select = ({name,label,options=[],value='',placeholder='انتخاب کنید',clearable=false,multiple=false,help='',required=false}) => {
    const id=fieldID(name), chosen=Array.isArray(value)?value.map(String):[String(value??'')];
    return `<div class="panel-field ui-field"><label for="${id}">${escape(label)}${required?'<span class="ui-required" aria-hidden="true">*</span>':''}</label><select id="${id}" class="panel-select" name="${escape(name)}" data-combobox data-placeholder="${escape(placeholder)}" ${clearable?'data-clearable':''} ${multiple?'multiple':''} ${required?'required':''} ${help?`aria-describedby="${id}-help"`:''}>${!multiple?`<option value="">${escape(placeholder)}</option>`:''}${options.map(item=>`<option value="${escape(item.value)}" ${chosen.includes(String(item.value))?'selected':''}>${escape(item.label)}</option>`).join('')}</select>${help?`<small id="${id}-help">${escape(help)}</small>`:''}</div>`;
  };
  const tags = ({name,label,values=[],suggestions=[],help='با نوشتن هر تگ و زدن Enter یا دکمه افزودن، آن را ثبت کنید.',max=50}) => {
    const id=fieldID(name);
    return `<div class="panel-field ui-field ui-tags-field"><label for="${id}-entry">${escape(label)}</label><input type="hidden" id="${id}" name="${escape(name)}" data-tags data-label="${escape(label)}" data-max="${Number(max)||50}" data-suggestions="${escape(JSON.stringify(suggestions))}" value="${escape(JSON.stringify(values))}"><small id="${id}-help">${escape(help)}</small></div>`;
  };
  function tagValues(input) {
    if(!input)return [];
    try {const value=JSON.parse(input.value||'[]');if(Array.isArray(value))return [...new Set(value.map(normalizeTag).filter(Boolean))];}catch(_){/* Legacy pasted list is accepted during migration. */}
    return [...new Set(String(input.value||'').split(/[,،\n]+/).map(normalizeTag).filter(Boolean))];
  }
  const status = ({kind='empty',title,body='',action}) => `<div class="ui-state ui-state-${escape(kind)}" ${kind==='error'?'role="alert"':'role="status"'}><span class="ui-state-icon" aria-hidden="true">${kind==='error'?'!':kind==='success'?'✓':kind==='loading'?'':'◇'}</span><strong>${escape(title)}</strong>${body?`<p>${escape(body)}</p>`:''}${action? action.href?`<a class="panel-button primary" href="${escape(action.href)}">${escape(action.label)}</a>`:`<button type="button" class="panel-button primary" id="${escape(action.id)}">${escape(action.label)}</button>`:''}</div>`;
  function emit(element,type='change') {element.dispatchEvent(new Event(type,{bubbles:true}));}
  function placePopover(anchor,popover,list){const rect=anchor.getBoundingClientRect(),boundary=anchor.closest('.panel-modal-body')?.getBoundingClientRect(),top=Math.max(12,boundary?.top||12),bottom=Math.min(window.innerHeight-12,boundary?.bottom||window.innerHeight-12),below=bottom-rect.bottom,above=rect.top-top,up=below<230&&above>below,space=Math.max(100,Math.min(310,(up?above:below)-8));popover.style.top=up?'auto':'calc(100% + 6px)';popover.style.bottom=up?'calc(100% + 6px)':'auto';popover.style.maxHeight=space+'px';if(list)list.style.maxHeight=Math.max(70,space-(popover.querySelector('input')?.hidden?24:75))+'px';}
  function enhanceTags(input) {
    if(input.dataset.uiMounted)return;
    input.dataset.uiMounted='1';input.type='hidden';
    const maximum=Math.max(1,Math.min(Number(input.dataset.max)||50,500));
    let values=tagValues(input), suggestions=[];
    try {suggestions=JSON.parse(input.dataset.suggestions||'[]');}catch(_){}
    const wrapper=document.createElement('div');wrapper.className='ui-tags';
    const id=input.id||(input.id=fieldID(input.name));
    wrapper.innerHTML=`<div class="ui-tag-list" aria-live="polite"></div><div class="ui-tag-entry"><input type="text" id="${escape(id)}-entry" autocomplete="off" placeholder="تگ را بنویسید…" aria-label="${escape(input.dataset.label||'تگ')}" aria-describedby="${escape(id)}-help"><button type="button" class="ui-tag-add" aria-label="افزودن تگ">افزودن</button></div><div class="ui-tag-suggestions" role="listbox" aria-label="تگ‌های پیشنهادی" hidden></div><small class="ui-tag-message" aria-live="polite"></small>`;
    input.insertAdjacentElement('afterend',wrapper);
    const list=wrapper.querySelector('.ui-tag-list'),entry=wrapper.querySelector('.ui-tag-entry input'),message=wrapper.querySelector('.ui-tag-message'),suggestionList=wrapper.querySelector('.ui-tag-suggestions');
    function paint(notify=false) {
      input.value=JSON.stringify(values);
      list.innerHTML=values.map((value,index)=>`<span class="ui-tag"><span>${escape(value)}</span><button type="button" data-remove-tag="${index}" aria-label="حذف تگ ${escape(value)}">${closeIcon()}</button></span>`).join('');
      message.textContent=values.length?`${new Intl.NumberFormat('fa-IR').format(values.length)} تگ انتخاب شده`:'';
      if(notify){emit(input,'input');emit(input);}
      suggest();
    }
    function add(raw) {
      const additions=String(raw||'').split(/[,،\n]+/).map(normalizeTag).filter(Boolean);
      if(!additions.length)return;
      if(additions.some(value=>value.length>200)){message.textContent='نام هر تگ باید کوتاه‌تر از ۲۰۰ کاراکتر باشد.';return;}
      const next=[...new Set([...values,...additions])];
      if(next.length>maximum){message.textContent=`حداکثر ${new Intl.NumberFormat('fa-IR').format(maximum)} تگ می‌توانید انتخاب کنید.`;return;}
      values=next;entry.value='';paint(true);entry.focus();
    }
    function suggest() {
      const query=normalizeTag(entry.value);
      const items=suggestions.filter(item=>!values.includes(normalizeTag(item))&&normalizeTag(item).includes(query)).slice(0,8);
      suggestionList.innerHTML=items.map(item=>`<button type="button" role="option" data-suggest-tag="${escape(item)}">${escape(item)}</button>`).join('');
      suggestionList.hidden=!items.length||document.activeElement!==entry;if(!suggestionList.hidden)placePopover(wrapper,suggestionList);
    }
    wrapper.addEventListener('click',event=>{
      const remove=event.target.closest('[data-remove-tag]'),suggestion=event.target.closest('[data-suggest-tag]');
      if(remove){values.splice(Number(remove.dataset.removeTag),1);paint(true);entry.focus();}
      if(suggestion)add(suggestion.dataset.suggestTag);
      if(event.target.closest('.ui-tag-add'))add(entry.value);
    });
    entry.addEventListener('input',suggest);entry.addEventListener('focus',suggest);
    entry.addEventListener('keydown',event=>{
      if(event.key==='Enter'||event.key===','||event.key==='،'){event.preventDefault();add(entry.value);}
      if(event.key==='Backspace'&&!entry.value&&values.length){values.pop();paint(true);}
      if(event.key==='Escape'){suggestionList.hidden=true;event.stopPropagation();}
      if(event.key==='ArrowDown'&&!suggestionList.hidden){event.preventDefault();suggestionList.querySelector('button')?.focus();}
    });
    wrapper.addEventListener('focusout',()=>{queueMicrotask(()=>{if(!wrapper.contains(document.activeElement))suggestionList.hidden=true;});});
    input.flushTags=()=>{if(entry.value.trim())add(entry.value);if(entry.value.trim()){entry.focus();return false;}return true;};
    paint();
  }
  function enhanceSelect(select) {
    if(select.dataset.uiMounted)return;
    select.dataset.uiMounted='1';
    const id=select.id||(select.id=fieldID(select.name||'select'));
    const label=document.querySelector(`label[for="${id}"]`)||select.closest('label');
    const labelText=select.getAttribute('aria-label')||[...(label?.childNodes||[])].filter(node=>node!==select&&!node.classList?.contains('ui-select')&&node.getAttribute?.('aria-hidden')!=='true').map(node=>node.nodeType===3?node.textContent:node.matches?.('span')?node.textContent:'').join(' ').replace(/\s+/g,' ').trim()||'انتخاب گزینه';
    const wrapper=document.createElement('div');wrapper.className='ui-select';
    wrapper.innerHTML=`<button type="button" class="ui-select-trigger" role="combobox" aria-expanded="false" aria-controls="${escape(id)}-options" aria-label="${escape(labelText)}"><span></span><svg viewBox="0 0 24 24" aria-hidden="true"><path d="m7 10 5 5 5-5"/></svg></button><div class="ui-select-chips"></div><div class="ui-select-popover" hidden><input type="search" placeholder="جستجو…" aria-label="جستجو در ${escape(labelText)}" autocomplete="off"><div class="ui-select-options" id="${escape(id)}-options" role="listbox" aria-label="${escape(labelText)}"></div></div>`;
    select.insertAdjacentElement('afterend',wrapper);select.classList.add('ui-native-select');select.tabIndex=-1;
    const chips=wrapper.querySelector('.ui-select-chips');
    const trigger=wrapper.querySelector('.ui-select-trigger'),popover=wrapper.querySelector('.ui-select-popover'),search=wrapper.querySelector('input'),list=wrapper.querySelector('.ui-select-options');
    select.setAttribute('aria-hidden','true');
    const options=()=>[...select.options].filter(option=>!option.disabled);
    function paint() {const selected=[...select.selectedOptions];trigger.querySelector('span').textContent=select.multiple?(selected.length?`${new Intl.NumberFormat('fa-IR').format(selected.length)} گزینه انتخاب شده`:select.dataset.placeholder||'انتخاب کنید'):selected[0]?.textContent||select.dataset.placeholder||'انتخاب کنید';trigger.disabled=select.disabled;trigger.classList.toggle('ui-select-placeholder',!select.value);chips.innerHTML=select.multiple?selected.map(option=>`<span class="ui-tag"><span>${escape(option.textContent)}</span><button type="button" data-remove-option="${escape(option.value)}" aria-label="حذف ${escape(option.textContent)}">${closeIcon()}</button></span>`).join(''):'';}
    function filter() {
      const query=normalizeTag(search.value),items=options().filter(option=>normalizeTag(option.textContent).includes(query));
      list.innerHTML=items.length?items.map(option=>`<button type="button" role="option" aria-selected="${option.selected}" data-value="${escape(option.value)}">${escape(option.textContent)}${option.selected?'<span aria-hidden="true">✓</span>':''}</button>`).join(''):'<p class="ui-select-empty">گزینه‌ای پیدا نشد.</p>';
    }
    function close(focus=false){popover.hidden=true;trigger.setAttribute('aria-expanded','false');if(activeSelect===wrapper)activeSelect=null;if(focus)trigger.focus();}wrapper.closeUI=close;wrapper.placeUI=()=>placePopover(wrapper,popover,list);
    function open(){if(activeSelect&&activeSelect!==wrapper)activeSelect.closeUI?.();activeSelect=wrapper;popover.hidden=false;trigger.setAttribute('aria-expanded','true');search.value='';filter();search.hidden=options().length<=7;if(search.hidden)list.querySelector('button[aria-selected=true],button')?.focus();else search.focus();placePopover(wrapper,popover,list);}
    trigger.addEventListener('click',()=>popover.hidden?open():close());
    trigger.addEventListener('keydown',event=>{if(['ArrowDown','ArrowUp'].includes(event.key)){event.preventDefault();open();}});
    list.addEventListener('click',event=>{const option=event.target.closest('[data-value]');if(!option)return;if(select.multiple){const native=options().find(item=>item.value===option.dataset.value);if(native)native.selected=!native.selected;emit(select);paint();filter();search.focus();}else{select.value=option.dataset.value;emit(select);paint();close(true);}});
    // Keep the search focus during a mouse selection. A blur may otherwise hide
    // the option before the browser dispatches its click (especially after scroll).
    list.addEventListener('mousedown',event=>{if(event.button===0&&event.target.closest('[data-value]'))event.preventDefault();});
    chips.addEventListener('click',event=>{const remove=event.target.closest('[data-remove-option]');if(!remove)return;const native=options().find(item=>item.value===remove.dataset.removeOption);if(native)native.selected=false;emit(select);paint();});
    search.addEventListener('input',filter);
    wrapper.addEventListener('keydown',event=>{
      if(event.key==='Escape'&&!popover.hidden){event.preventDefault();event.stopPropagation();close(true);}
      if(event.key==='ArrowDown'||event.key==='ArrowUp'){
        if(popover.hidden)return;event.preventDefault();const items=[...list.querySelectorAll('button')],index=items.indexOf(document.activeElement),next=event.key==='ArrowDown'?Math.min(index+1,items.length-1):Math.max(index-1,0);items[next]?.focus();
      }
      if(event.key==='Enter'&&document.activeElement===search){event.preventDefault();list.querySelector('button')?.click();}
    });
    wrapper.addEventListener('focusout',event=>{if(event.relatedTarget){if(!wrapper.contains(event.relatedTarget))close();return;}setTimeout(()=>{if(!wrapper.contains(document.activeElement))close();},0);});
    select.addEventListener('change',()=>{paint();if(select.disabled)close();else if(!popover.hidden)filter();if(select.validity.valid){trigger.removeAttribute('aria-invalid');select.removeAttribute('aria-invalid');select.closest('.panel-field,.ui-field,label')?.querySelector('.ui-field-error')?.remove();}});
    select.addEventListener('invalid',event=>{event.preventDefault();trigger.setAttribute('aria-invalid','true');trigger.focus();});

    paint();
  }
  function mount(root=document) {
    window.StorePersianDate?.mount(root);
    window.StoreIranLocations?.mount(root);
    const include=(selector)=>[...(root.matches?.(selector)?[root]:[]),...(root.querySelectorAll?.(selector)||[])];
    include('input[data-tags]').forEach(enhanceTags);
    include('select').forEach(enhanceSelect);
    include('textarea.ui-textarea[data-autogrow]').forEach(input=>{
      if(input.dataset.uiTextarea)return;input.dataset.uiTextarea='1';
      input.resizeUI=()=>{const style=getComputedStyle(input),minimum=parseFloat(style.minHeight)||128,maximum=parseFloat(style.maxHeight)||320;input.style.height='auto';const height=input.scrollHeight+2;input.style.height=Math.max(minimum,Math.min(maximum,height))+'px';input.style.overflowY=height>maximum?'auto':'hidden';};
      input.addEventListener('input',input.resizeUI);requestAnimationFrame(input.resizeUI);
    });
    include('input[type=number]').forEach(input=>{if(input.dataset.uiNumber)return;input.dataset.uiNumber='1';input.type='text';input.inputMode='decimal';input.dir='ltr';input.addEventListener('input',()=>{input.value=normalizeDigits(input.value);input.setCustomValidity('');});});
    include('input,select,textarea').forEach(input=>{
      if(input.dataset.uiValidation||input.type==='hidden')return;input.dataset.uiValidation='1';
      input.addEventListener('invalid',event=>{event.preventDefault();input.setAttribute('aria-invalid','true');const host=input.closest('.panel-field,.ui-field,label');if(!host)return;let error=host.querySelector('.ui-field-error');if(!error){error=document.createElement('small');error.className='ui-field-error';error.setAttribute('role','alert');host.append(error);}error.textContent=input.validity.valueMissing?'این مورد را کامل کنید.':input.validity.typeMismatch?'قالب مقدار واردشده درست نیست.':input.validity.patternMismatch?'فرمت واردشده را بررسی کنید.':input.validity.tooShort?'این مقدار کوتاه است؛ اطلاعات را کامل کنید.':input.validity.tooLong?'این مقدار طولانی است؛ آن را کوتاه‌تر کنید.':input.validationMessage||'این مورد را بررسی کنید.';});
      input.addEventListener('input',()=>{input.removeAttribute('aria-invalid');input.closest('.panel-field,.ui-field,label')?.querySelector('.ui-field-error')?.remove();});
    });
  }
  function validate(form) {
    let tagsValid=true;form.querySelectorAll('input[data-tags]').forEach(input=>{if(input.flushTags?.()===false)tagsValid=false;});if(!tagsValid)return false;
    form.querySelectorAll('[data-ui-number]').forEach(input=>{input.value=normalizeDigits(input.value).trim();const number=Number(input.value),min=input.getAttribute('min'),max=input.getAttribute('max'),step=input.getAttribute('step')||'1',offStep=step!=='any'&&Number(step)>0&&Math.abs((number-Number(min||0))/Number(step)-Math.round((number-Number(min||0))/Number(step)))>1e-7;input.setCustomValidity(input.value!==''&&(!Number.isFinite(number)||min!==null&&number<Number(min)||max!==null&&number>Number(max))?'عدد واردشده خارج از محدوده مجاز است.':input.value!==''&&offStep?'مقدار واردشده باید عدد صحیح و مطابق گام مجاز باشد.':'');});
    const valid=form.checkValidity();if(!valid){const first=form.querySelector('input:invalid,select:invalid,textarea:invalid');if(first?.focusDateUI)first.focusDateUI();else if(first?.classList.contains('ui-native-select'))first.nextElementSibling?.querySelector('.ui-select-trigger')?.focus();else first?.focus();}return valid;
  }
  window.StoreControls={escape,closeIcon,normalizeDigits,normalizeTag,field,select,tags,tagValues,status,mount,validate};
  const start=()=>{
    mount();
    document.addEventListener('pointerdown',event=>{if(activeSelect&&!activeSelect.contains(event.target))activeSelect.closeUI?.();});
    document.addEventListener('scroll',event=>{if(activeSelect&&!activeSelect.contains(event.target)){if(activeSelect.isConnected)activeSelect.placeUI?.();else activeSelect.closeUI?.();}},true);
    window.addEventListener('resize',()=>{if(activeSelect?.isConnected)requestAnimationFrame(()=>activeSelect?.placeUI?.());else activeSelect?.closeUI?.();document.querySelectorAll('textarea[data-ui-textarea]').forEach(input=>requestAnimationFrame(()=>input.resizeUI?.()));});
    if(typeof MutationObserver!=='undefined')new MutationObserver(records=>{for(const record of records)for(const node of record.addedNodes)if(node.nodeType===1)mount(node);}).observe(document.body,{childList:true,subtree:true});
  };
  if(document.readyState==='loading')document.addEventListener('DOMContentLoaded',start);else start();
})();
