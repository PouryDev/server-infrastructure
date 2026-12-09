(() => {
  'use strict';
  const clone=value=>JSON.parse(JSON.stringify(value));
  const id=()=>globalThis.crypto?.randomUUID?.()||`attr-${Date.now()}-${Math.random().toString(16).slice(2)}`;
  const esc=value=>String(value??'').replace(/[&<>"']/g,c=>({'&':'&amp;','<':'&lt;','>':'&gt;','"':'&quot;',"'":'&#39;'}[c]));
  const key=values=>Object.entries(values||{}).sort(([a],[b])=>a.localeCompare(b)).map(([a,b])=>`${a}:${b}`).join(';');
  const label=(attributes,v)=>attributes.map(a=>`${a.name}: ${a.options.find(o=>o.id===v.attributes?.[a.id])?.value||'انتخاب نشده'}`).join(' / ');
  function upgrade(product){
    const p=clone(product);p.attributes=p.attributes||[];p.variants=p.variants||[];
    if(p.attributes.length)return p;
    for(const [field,name] of [['size','سایز'],['colorName','رنگ']]){
      const values=[...new Set(p.variants.map(v=>v[field]).filter(Boolean))];if(!values.length)continue;
      if(p.variants.some(v=>!v[field]))values.push('پیش‌فرض');
      const attr={id:field==='size'?'size':'color',name:field==='colorName'&&values.every(v=>/^[0-9۰-۹٠-٩]+$/.test(v))?'طرح':name,options:values.map((value,index)=>({id:`option-${index}`,value,...(field==='colorName'?{color:p.variants.find(v=>v[field]===value)?.color||''}:{})}))};
      p.attributes.push(attr);p.variants.forEach(v=>{v.attributes={...v.attributes,[attr.id]:attr.options.find(o=>o.value===(v[field]||'پیش‌فرض')).id};});
    }
    // Some legacy products distinguish variants solely by their old display name.
    if(p.variants.length>1&&new Set(p.variants.map(v=>key(v.attributes))).size!==p.variants.length){
      const a={id:'model',name:'مدل',options:p.variants.map((v,i)=>({id:`model-${i}`,value:`${v.name||'مدل'} (${i+1})`}))};
      p.attributes.push(a);p.variants.forEach((v,i)=>v.attributes={...v.attributes,model:a.options[i].id});
    }
    return p;
  }
  function combinations(attributes,limit=100){
    let rows=[{}];for(const a of attributes){if(!a.options.length)throw Error('برای هر ویژگی حداقل یک گزینه بنویسید.');if(rows.length*a.options.length>limit)throw Error('حداکثر ۱۰۰ ترکیب مجاز است؛ تعداد گزینه‌ها را کم کنید یا ترکیب‌ها را تکی اضافه کنید.');rows=rows.flatMap(row=>a.options.map(o=>({...row,[a.id]:o.id})));}return rows;
  }
  function generate(attributes,old){
    const used=new Set();return combinations(attributes).map(values=>{
      let before=old.find(v=>!used.has(v.id)&&key(v.attributes)===key(values));
      if(!before){const candidates=old.filter(v=>!used.has(v.id)&&Object.entries(v.attributes||{}).every(([a,o])=>!attributes.some(x=>x.id===a)||values[a]===o));
        if(candidates.length>1)throw Error('چند تنوع قبلی به یک ترکیب تبدیل می‌شوند. ابتدا تنوع‌های اضافه را حذف و موجودی را تعیین کنید.');before=candidates[0];}
      if(before){used.add(before.id);return {...before,attributes:values};}
      return {id:id(),name:'پیش‌فرض',attributes:values,price:old[0]?.price||10000,oldPrice:0,stock:0,sku:''};
    });
  }
  function mount(root,product){
    const p=upgrade(product),original=new Map(p.variants.map(v=>[v.id,v.stock]));let attributes=p.attributes,variants=p.variants;let schemaDirty=false;
    const input=(name,value,type='text',extra='')=>`<input class="panel-input" name="${name}" type="${type}" value="${esc(value)}" ${extra}>`;
    const button=(text,action,extra='')=>`<button type="button" class="panel-button small" data-variant-action="${action}" ${extra}>${text}</button>`;
    function readSchema(){return [...root.querySelectorAll('[data-attribute]')].map(el=>({id:el.dataset.attribute,name:el.querySelector('[name=attributeName]').value.trim(),options:[...el.querySelectorAll('[data-option]')].map(o=>({id:o.dataset.option,value:o.querySelector('[name=optionValue]').value.trim(),color:o.dataset.color||''}))}));}
    function readRows(){return [...root.querySelectorAll('[data-combination]')].map(el=>{const before=variants.find(v=>v.id===el.dataset.combination)||{},get=name=>el.querySelector(`[name="${name}"]`)?.value;const v={...before,id:el.dataset.combination,attributes:Object.fromEntries([...el.querySelectorAll('[data-choice]')].map(s=>[s.dataset.choice,s.value])),name:attributes.length?'':get('variantName')||'پیش‌فرض',sku:get('sku'),price:Number(get('price'))*10,oldPrice:Number(get('oldPrice'))*10,stock:Number(get('stock'))};if(original.has(v.id))v.stockChange=v.stock-original.get(v.id);return v;});}
    function row(v,index){return `<article class="panel-combination" data-combination="${esc(v.id)}"><div class="panel-row panel-between"><h4 data-combination-label>${esc(attributes.length?label(attributes,v):v.name||'پیش‌فرض')}</h4>${button('حذف','remove-variant',`data-id="${esc(v.id)}"`)}</div><div class="panel-form-grid">${attributes.map(a=>`<label class="panel-field"><span>${esc(a.name)}</span><select class="panel-select" data-choice="${esc(a.id)}" required><option value="">انتخاب کنید</option>${a.options.map(o=>`<option value="${esc(o.id)}" ${v.attributes?.[a.id]===o.id?'selected':''}>${esc(o.value)}</option>`).join('')}</select></label>`).join('')}${!attributes.length?`<label class="panel-field"><span>نام تنوع</span>${input('variantName',v.name||'پیش‌فرض','text','maxlength="200" required')}</label>`:''}<label class="panel-field"><span>کد موجودی (SKU)</span>${input('sku',v.sku||'','text','maxlength="100" dir="ltr"')}</label><label class="panel-field"><span>قیمت فروش (تومان)</span>${input('price',(v.price||10000)/10,'number','min="1000" max="100000000000" step="1" required')}</label><label class="panel-field"><span>قیمت قبل از تخفیف (تومان)</span>${input('oldPrice',(v.oldPrice||0)/10,'number','min="0" max="100000000000" step="1"')}</label><label class="panel-field"><span>موجودی این ترکیب</span>${input('stock',v.stock||0,'number','min="0" max="1000000" step="1" required')}</label></div></article>`;}
    function paintRows(){root.querySelector('[data-combinations]').innerHTML=variants.map(row).join('');root.querySelector('[data-combination-count]').textContent=`${variants.length} ترکیب`;globalThis.StoreControls?.mount(root);}
    function paint(){root.innerHTML=`<div class="panel-section-head"><div><h3>ویژگی‌های قابل انتخاب</h3><p class="panel-help">مثل طرح، جنس، مدل، سایز یا رنگ؛ حداکثر ۶ ویژگی. مشخصات ثابت را در بخش مشخصات وارد کنید.</p></div>${button('افزودن ویژگی','add-attribute')}</div><div data-attributes>${attributes.map(a=>`<section class="panel-attribute" data-attribute="${esc(a.id)}"><div class="panel-row"><label class="panel-field"><span>نام ویژگی</span>${input('attributeName',a.name,'text','required maxlength="120" placeholder="مثلاً طرح"')}</label>${button('حذف ویژگی','remove-attribute',`data-id="${esc(a.id)}"`)}</div><span class="panel-help">گزینه‌ها</span><div class="panel-attribute-options">${a.options.map(o=>`<div data-option="${esc(o.id)}" data-color="${esc(o.color||'')}"><label><span class="sr-only">گزینه ویژگی ${esc(a.name)}</span>${input('optionValue',o.value,'text','required maxlength="160" placeholder="مثلاً گل‌دار"')}</label>${button('حذف','remove-option',`data-id="${esc(o.id)}" aria-label="حذف گزینه ${esc(o.value)}"`)}</div>`).join('')}</div>${button('افزودن گزینه','add-option',`data-id="${esc(a.id)}"`)}</section>`).join('')||'<p class="panel-help">محصول ساده است؛ برای انتخاب‌های مشتری یک ویژگی اضافه کنید.</p>'}</div><div class="panel-variant-toolbar">${button('ساخت / به‌روزرسانی همه ترکیب‌ها','generate')}<span class="panel-help">قیمت و موجودی ترکیب‌های قبلی حفظ می‌شود. ترکیب جدید با موجودی صفر ایجاد می‌شود.</span></div><p data-variant-message role="status" aria-live="polite" class="panel-help"></p><div class="panel-section-head"><h3>قیمت و موجودی هر ترکیب</h3><span data-combination-count></span></div><div data-combinations></div>${button('افزودن یک ترکیب','add-variant')}`;paintRows();}
    root.addEventListener('input',event=>{if(event.target.closest('[data-attribute]')){attributes=readSchema();}});
    root.addEventListener('change',event=>{if(event.target.matches('[data-choice]')){variants=readRows();root.querySelectorAll('[data-combination]').forEach(el=>{const v=variants.find(v=>v.id===el.dataset.combination);el.querySelector('[data-combination-label]').textContent=label(attributes,v);});}});
    root.addEventListener('click',event=>{const b=event.target.closest('[data-variant-action]');if(!b)return;event.preventDefault();event.stopPropagation();attributes=readSchema();variants=readRows();const action=b.dataset.variantAction;
      try{
        if(action==='add-attribute'){if(attributes.length>=6)throw Error('حداکثر ۶ ویژگی مجاز است.');attributes.push({id:id(),name:'',options:[{id:id(),value:''}]});schemaDirty=true;}
        if(action==='remove-attribute'){attributes=attributes.filter(a=>a.id!==b.dataset.id);schemaDirty=true;}
        if(action==='add-option'){const a=attributes.find(a=>a.id===b.dataset.id);if(a.options.length>=50)throw Error('حداکثر ۵۰ گزینه برای هر ویژگی مجاز است.');a.options.push({id:id(),value:''});schemaDirty=true;}
        if(action==='remove-option'){const a=attributes.find(a=>a.id===b.closest('[data-attribute]').dataset.attribute);a.options=a.options.filter(o=>o.id!==b.dataset.id);schemaDirty=true;}
        if(action==='generate'){validateSchema(attributes);variants=generate(attributes,variants);schemaDirty=false;}
        if(action==='add-variant'){validateSchema(attributes);if(variants.length>=100)throw Error('حداکثر ۱۰۰ ترکیب مجاز است.');variants.push({id:id(),attributes:{},name:'پیش‌فرض',price:variants[0]?.price||10000,stock:0});schemaDirty=false;}
        if(action==='remove-variant'){if(variants.length===1)throw Error('محصول باید حداقل یک تنوع داشته باشد.');variants=variants.filter(v=>v.id!==b.dataset.id);}
        paint();if(schemaDirty)root.querySelector('[data-variant-message]').textContent='پس از تغییر گزینه‌ها، ترکیب‌ها را به‌روزرسانی و قیمت و موجودی آن‌ها را بررسی کنید.';
        root.closest('form')?.dispatchEvent(new Event('input',{bubbles:true}));
      }catch(error){root.querySelector('[data-variant-message]').textContent=error.message;}
    });
    paint();return {read(){attributes=readSchema();variants=readRows();validateSchema(attributes);const seen=new Set();for(const v of variants){if(Object.keys(v.attributes).length!==attributes.length||attributes.some(a=>!a.options.some(o=>o.id===v.attributes[a.id])))throw Error('همه ویژگی‌های هر ترکیب را انتخاب کنید یا ترکیب‌ها را به‌روزرسانی کنید.');const k=key(v.attributes);if(attributes.length&&seen.has(k))throw Error('ترکیب تکراری وجود دارد؛ گزینه‌ها را اصلاح کنید.');seen.add(k);v.name=attributes.length?label(attributes,v):v.name;
      // Keep old size/color filters useful when editing migrated products.
      v.size='';v.colorName='';v.color='';for(const a of attributes){const o=a.options.find(o=>o.id===v.attributes[a.id]);if(a.id==='size')v.size=o?.value||'';if(a.id==='color'){v.colorName=o?.value||'';v.color=o?.color||'';}}
    }return {attributes,variants};}};
  }
  function validateSchema(attributes){const names=new Set();for(const a of attributes){const n=a.name.trim().replace(/\s+/g,' ').toLowerCase();if(!n||names.has(n))throw Error('نام ویژگی‌ها باید غیرخالی و یکتا باشد.');names.add(n);const values=new Set();if(!a.options.length)throw Error('برای هر ویژگی حداقل یک گزینه اضافه کنید.');for(const o of a.options){const v=o.value.trim().replace(/\s+/g,' ').toLowerCase();if(!v||values.has(v))throw Error('گزینه‌های هر ویژگی باید غیرخالی و یکتا باشند.');values.add(v);}}}
  globalThis.StoreVariants={key,label,upgrade,combinations,generate,mount};
})();
