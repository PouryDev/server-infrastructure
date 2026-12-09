(() => {
  'use strict';
  const $ = (selector, root = document) => root.querySelector(selector);
  const $$ = (selector, root = document) => [...root.querySelectorAll(selector)];
  const statusNames = {awaiting_payment:'در انتظار پرداخت',processing:'در حال آماده‌سازی',ready_for_pickup:'آماده تحویل',shipped:'ارسال شده',completed:'تحویل شده',canceled:'لغو شده',cancel_pending:'در حال بررسی لغو',expired:'مهلت پرداخت تمام شده',payment_failed:'پرداخت ناموفق',payment_review:'در حال بررسی پرداخت',requested:'در انتظار بررسی',approved:'تأیید شده',rejected:'رد شده',received:'کالا دریافت شده',closed:'بسته شده'};
  let orders = [], returns = [], addresses = [], currentTab = 'overview', wishlistSequence = 0, accountSequence = 0;
  const ui = () => window.Storefront;
  const esc = value => ui().escape(String(value ?? ''));
  const user = () => ui().session?.user || {};
  const presentation = () => {const template=ui().settings?.theme?.template;if(!['jemeh-shop','hamid-diamond'].includes(template)||document.body.classList.contains('panel-mode'))return null;return template==='hamid-diamond'?window.StoreHamid:window.StoreJemeh;};
  const date = raw => { try { return new Intl.DateTimeFormat('fa-IR', {dateStyle:'long',timeZone:'Asia/Tehran'}).format(new Date(raw)); } catch { return '—'; } };
  const num = value => new Intl.NumberFormat('fa-IR').format(value || 0);
  const money = value => `${ui().money(value || 0)} <small>تومان</small>`;
  const badge = value => {const tone=['canceled','payment_failed','expired','rejected'].includes(value)?'muted':['awaiting_payment','payment_review','requested','cancel_pending'].includes(value)?'warning':['processing','ready_for_pickup','shipped'].includes(value)?'info':'success';return `<span class="status customer-status-${tone}">${esc(statusNames[value] || value)}</span>`;};
  const safeError = error => esc(error?.message || 'دریافت اطلاعات ممکن نشد؛ دوباره تلاش کنید.');
  const empty = (icon, title, text = '', link = true) => `<div class="empty">${ui().icon(icon)}<h3>${esc(title)}</h3>${text ? `<p>${esc(text)}</p>` : ''}${link ? '<a class="customer-link" href="/shop">مشاهده محصولات</a>' : ''}</div>`;
  const closeModal = () => ui().closeModal();

  function sidebar(tab) {
    const s = ui(), u = user();
    const links = [['overview','home','نمای کلی حساب'],['orders','box','سفارش‌های من'],['addresses','pin','آدرس‌های من'],...(s.settings?.modules?.wishlist ? [['wishlist','heart','علاقه‌مندی‌ها']] : []),['returns','return',s.settings.returnPolicy?.mode==='exceptions'?'گزارش مشکل کالا':'مرجوعی‌ها'],['profile','user','اطلاعات حساب']];
    return `<aside class="account-nav" aria-label="منوی حساب کاربری"><div class="account-person"><div class="customer-avatar">${s.icon('user')}</div><div><strong>${esc(u.name || 'کاربر گرامی')}</strong><p class="muted" dir="ltr">${esc(u.phone)}</p></div><span class="customer-verified">${s.icon('check')}حساب فعال</span></div><nav class="customer-nav-links">${links.map(([key, icon, title]) => `<a href="${key==='overview'?'/account':'/account?tab='+key}" class="${key === tab ? 'active' : ''}" ${key===tab?'aria-current="page"':''}>${s.icon(icon)}<span>${title}</span>${s.icon('chevron')}</a>`).join('')}</nav>${['seller','admin'].includes(u.role) ? `<a class="customer-business-link" href="/seller">${s.icon('home')}<span>ورود به پنل فروشنده</span></a>` : ''}<button id="customer-logout" class="customer-logout">${s.icon('user')}خروج از حساب</button></aside>`;
  }

  const loading = () => `<div class="customer-loading" role="status" aria-live="polite"><span class="customer-loading-title">در حال دریافت اطلاعات حساب…</span><div class="customer-skeleton-grid">${Array.from({length:3},()=>'<span class="customer-skeleton"></span>').join('')}</div></div>`;
  const accountError = (title, error, id='customer-retry') => `<div class="customer-error" role="alert"><strong>${esc(title)}</strong><p>${safeError(error)}</p><button class="btn-outline" id="${id}" type="button">تلاش دوباره</button></div>`;
  const mountControls = root => window.StoreControls?.mount(root);
  const controls = () => window.StoreControls;
  const inputField = (name,label,value='',options={}) => controls()?.field ? controls().field({name,label,value,...options}) : `<label>${esc(label)}<input name="${esc(name)}" value="${esc(value)}" ${options.required?'required':''} type="${esc(options.type||'text')}"></label>`;
  const selectField = options => controls()?.select ? controls().select(options) : `<label>${esc(options.label)}<select name="${esc(options.name)}">${options.options.map(o=>`<option value="${esc(o.value)}" ${String(o.value)===String(options.value)?'selected':''}>${esc(o.label)}</option>`).join('')}</select></label>`;
  const formNotice = (form,message,success=false) => { const error=$('.form-error',form);error.textContent=message;error.classList.toggle('customer-form-success',success);error.setAttribute('role',success?'status':'alert'); };
  const validateForm = form => controls()?.validate ? controls().validate(form) : form.reportValidity();

  async function renderAccount() {
    const s = ui(), app = $('#app'), sequence=++accountSequence;
    if (!app) return;
    document.body.classList.add('customer-mode');
    if (!user().id) {
      app.innerHTML = presentation()?.accountGuest ? presentation().accountGuest({esc,settings:s.settings}) : `<div class="login-page"><div class="login-card">${s.icon('user')}<h1>حساب کاربری شما</h1><p class="muted">برای پیگیری سفارش، ذخیره آدرس و نگه داشتن علاقه‌مندی‌ها وارد شوید.</p><button id="account-login" class="btn-primary">ورود / ثبت‌نام</button><a class="customer-link" href="/shop">فعلاً محصولات را ببینید</a></div></div>`;
      $('#account-login').onclick = () => s.login();
      return;
    }
    const query=new URLSearchParams(location.search), requestedTab=query.get('tab');
    const hasSubpage = ['orders','addresses','profile','wishlist','returns'].includes(requestedTab) || query.has('order');
    currentTab = query.has('order')?'orders':hasSubpage?requestedTab:'overview';
    const titles = {overview:'حساب کاربری',orders:'سفارش‌های من',addresses:'آدرس‌های من',profile:'اطلاعات حساب کاربری',wishlist:'علاقه‌مندی‌ها',returns:'درخواست‌های مرجوعی'};
    app.innerHTML = presentation()?.accountShell ? presentation().accountShell({esc,user:user(),tab:currentTab,titles,hasSubpage,settings:s.settings,loading:loading()}) : `<div class="container customer-account"><div class="breadcrumbs"><a href="/">خانه</a><span>›</span><a href="/account">حساب کاربری</a>${hasSubpage?'<span>›</span><span>'+titles[currentTab]+'</span>':''}</div><div class="account-layout ${hasSubpage?'account-subpage':'account-overview'}">${sidebar(currentTab)}<section class="account-content"><div class="customer-mobile-subpage"><a class="customer-mobile-back" href="/account" aria-label="بازگشت به حساب کاربری">${s.icon('chevron')}<span>حساب کاربری</span></a><strong>${titles[currentTab]}</strong></div>${currentTab==='overview'?'':`<div class="customer-page-heading"><h1>${titles[currentTab]}</h1><p>${{orders:'وضعیت خریدها و جزئیات ارسال را اینجا دنبال کنید.',addresses:'نشانی‌های تحویل را برای خریدهای بعدی آماده کنید.',profile:'اطلاعات شخصی و روش ورود خود را مدیریت کنید.',wishlist:'انتخاب‌های مورد علاقه شما برای خرید بعدی.',returns:'وضعیت درخواست‌های بازگشت کالا را پیگیری کنید.'}[currentTab]}</p></div>`}<div id="customer-content" class="customer-content" aria-busy="true">${loading()}</div></section></div></div>`;
    $('#customer-logout').onclick = async event => {
      event.currentTarget.disabled=true;
      try { await s.api('/api/auth/logout', {}); if(s.navigate)await s.navigate('/',{refreshSession:true,replace:true});else location.href='/'; } catch (error) { s.toast(error.message);event.currentTarget.disabled=false; }
    };
    try {
      if (currentTab === 'overview') await renderOverview(sequence);
      if (currentTab === 'orders') await renderOrders();
      if (currentTab === 'addresses') await renderAddresses();
      if (currentTab === 'profile') renderProfile();
      if (currentTab === 'wishlist') await renderWishlist();
      if (currentTab === 'returns') await renderReturns();
      if(sequence===accountSequence){$('#customer-content')?.setAttribute('aria-busy','false');mountControls($('#customer-content'));}
    } catch (error) {
      if(sequence!==accountSequence)return;
      $('#customer-content').innerHTML = accountError('اطلاعات این بخش دریافت نشد',error);
      $('#customer-content').setAttribute('aria-busy','false');
      $('#customer-retry').onclick = renderAccount;
    }
  }

  async function renderOverview(sequence) {
    const [summaryResult,ordersResult,addressResult]=await Promise.allSettled([ui().api('/api/account/summary'),ui().api('/api/account/orders?page=1'),ui().api('/api/account/addresses')]);
    if(sequence!==accountSequence)return;
    const summary=summaryResult.status==='fulfilled'?summaryResult.value:null;
    const recent=ordersResult.status==='fulfilled'?(ordersResult.value.orders||[]).slice(0,3):[];
    const savedAddresses=addressResult.status==='fulfilled'?(addressResult.value||[]):null;
    const metric=(key)=>summary?num(summary[key]):'—';
    const quick=[['orders','box','پیگیری سفارش','مشاهده وضعیت و جزئیات خرید'],['addresses','pin','آدرس‌های من',savedAddresses?`${num(savedAddresses.length)} آدرس ذخیره‌شده`:'مدیریت نشانی‌های تحویل'],...(ui().settings.modules?.wishlist?[['wishlist','heart','علاقه‌مندی‌ها',`${num(wishlistIds().length)} انتخاب برای بعد`]]:[]),['profile','user','اطلاعات حساب','نام و تنظیمات ورود'],...(['seller','admin'].includes(user().role)?[['seller','home','پنل فروشنده','مدیریت محصولات و سفارش‌ها']]:[])];
    $('#customer-content').innerHTML=presentation()?.accountOverview ? presentation().accountOverview({esc,metric,quick,recent,date,money,badge,user:user(),settings:ui().settings,summaryError:summaryResult.status==='rejected'?accountError('خلاصه سفارش‌ها در دسترس نیست',summaryResult.reason,'overview-summary-retry'):'',ordersError:ordersResult.status==='rejected'?accountError('سفارش‌ها دریافت نشدند',ordersResult.reason,'overview-orders-retry'):''}) : `<header class="customer-welcome"><div><p class="customer-eyebrow">خوش آمدید ${ui().session?.demo?'<span class="customer-demo-badge">حساب نمایشی</span>':''}</p><h1>سلام، ${esc(user().name||'دوست عزیز')}</h1><p>خریدها و اطلاعات حساب‌تان، همه در یک جا.</p></div><div class="customer-avatar">${ui().icon('user')}</div></header>${!user().name?`<div class="customer-completion"><div>${ui().icon('user')}<span><strong>حساب‌تان را کامل کنید</strong><small>نام خود را وارد کنید تا سفارش‌ها با اطلاعات درست ثبت شوند.</small></span></div><a href="/account?tab=profile" class="btn-outline">تکمیل اطلاعات</a></div>`:''}<section class="customer-overview-stats" aria-label="خلاصه سفارش‌ها">${[['Total','کل سفارش‌ها','all','bag'],['Processing','در حال ارسال و آماده‌سازی','processing','box'],['Delivered','تحویل‌شده','completed','check']].map(([key,label,status,icon])=>`<a href="/account?tab=orders&status=${status}">${ui().icon(icon)}<strong>${metric(key)}</strong><span>${label}</span></a>`).join('')}</section>${summaryResult.status==='rejected'?accountError('خلاصه سفارش‌ها در دسترس نیست',summaryResult.reason,'overview-summary-retry'):''}<section class="customer-quick-grid" aria-label="دسترسی سریع">${quick.map(([tab,icon,title,description])=>`<a href="${tab==='seller'?'/seller':'/account?tab='+tab}"><span class="customer-quick-icon">${ui().icon(icon)}</span><span><strong>${title}</strong><small>${description}</small></span>${ui().icon('chevron')}</a>`).join('')}</section><section class="customer-overview-orders"><div class="customer-section-heading"><div><h2>آخرین سفارش‌های شما</h2><p>وضعیت تازه‌ترین خریدها</p></div><a href="/account?tab=orders" class="customer-link">همه سفارش‌ها</a></div>${ordersResult.status==='rejected'?accountError('سفارش‌ها دریافت نشدند',ordersResult.reason,'overview-orders-retry'):recent.length?recent.map(o=>`<a class="customer-recent-order" href="/account?tab=orders&order=${encodeURIComponent(o.id)}"><span class="customer-recent-icon">${ui().icon('box')}</span><span><strong>سفارش <bdi>${esc(o.id.slice(0,8).toUpperCase())}</bdi></strong><small>${date(o.createdAt)}</small></span><span class="customer-recent-end">${badge(o.status)}<strong>${money(o.quote?.total)}</strong></span>${ui().icon('chevron')}</a>`).join(''):empty('bag','هنوز خریدی ثبت نکرده‌اید','بعد از اولین خرید، وضعیت سفارش و ارسال آن را همین‌جا می‌بینید.')} </section>${savedAddresses&&savedAddresses.length===0?`<section class="customer-address-setup"><div>${ui().icon('pin')}<span><strong>نشانی خرید بعدی را آماده کنید</strong><p>آدرس‌تان را یک بار ذخیره کنید و خرید بعدی را سریع‌تر انجام دهید.</p></span></div><a href="/account?tab=addresses" class="btn-outline">افزودن اولین آدرس</a></section>`:''}`;
    $('#overview-summary-retry')?.addEventListener('click',renderAccount);$('#overview-orders-retry')?.addEventListener('click',renderAccount);
  }

  function productImage(line) {
    const product = (ui().products || []).find(p => p.id === line.productId);
    return product?.variants?.find(v => v.id === line.variantId)?.image || product?.image || '/assets/favicon.svg';
  }

  async function renderOrders() {
    const query = new URLSearchParams(location.search), id = query.get('order');
    if (id) { await renderOrderDetail(id); return; }
    const page = Math.max(1, Number(query.get('page') || 1)), filter=['all','processing','completed','canceled'].includes(query.get('status'))?query.get('status'):'all';
    const [result, summary] = await Promise.all([ui().api(`/api/account/orders?page=${page}&status=${encodeURIComponent(filter)}`), ui().api('/api/account/summary')]);
    orders = result.orders || [];
    await ui().resolveProducts(orders.flatMap(o=>(o.quote?.lines||[]).map(line=>line.productId))).catch(()=>[]);
    const content = $('#customer-content');
    content.innerHTML = `<div class="customer-order-summary"><div>${ui().icon('bag')}<strong>${num(summary.Total)}</strong><span>کل سفارش‌ها</span></div><div>${ui().icon('box')}<strong>${num(summary.Processing)}</strong><span>سفارش جاری</span></div><div>${ui().icon('check')}<strong>${num(summary.Delivered)}</strong><span>تحویل شده</span></div></div><div class="account-tabs customer-order-tabs" role="tablist">${[['all','همه'],['processing','جاری'],['completed','تحویل شده'],['canceled','لغو شده']].map(([key,title], i) => `<button role="tab" aria-selected="${key === filter}" data-order-filter="${key}" class="${key === filter ? 'active' : ''}">${title}</button>`).join('')}</div><div id="customer-orders"></div><div class="pagination">${page > 1 ? `<a href="/account?tab=orders&status=${encodeURIComponent(filter)}&page=${page - 1}">صفحه قبل</a>` : ''}${result.hasMore ? `<a href="/account?tab=orders&status=${encodeURIComponent(filter)}&page=${page + 1}">صفحه بعد</a>` : ''}</div>`;
    showOrders(filter);
    $$('[data-order-filter]').forEach(button => button.onclick = () => {
      location.href='/account?tab=orders&status='+encodeURIComponent(button.dataset.orderFilter);
    });
  }

  function showOrders(filter) {
    const selected = orders;
    $('#customer-orders').innerHTML = selected.length ? selected.map(o => `<article class="order-card"><div class="order-header">${badge(o.status)}<time>${date(o.createdAt)}</time></div><div class="customer-order-meta"><span>شماره سفارش <b dir="ltr">${esc(o.id.slice(0, 12).toUpperCase())}</b></span><strong>${money(o.quote?.total)}</strong></div><div class="customer-order-products">${(o.quote?.lines || []).map(line => `<a href="/products/${encodeURIComponent(line.slug || '')}"><img src="${esc(productImage(line))}" alt="${esc(line.name)}" title="${esc(line.name)}"></a>`).join('')}</div><div class="customer-order-bottom"><span class="muted">${num((o.quote?.lines || []).reduce((total, l) => total + l.quantity, 0))} کالا</span><a class="customer-link" href="/account?tab=orders&order=${encodeURIComponent(o.id)}">جزئیات سفارش ${ui().icon('chevron')}</a></div></article>`).join('') : empty('box',filter==='all'?'هنوز سفارشی ثبت نکرده‌اید.':'سفارشی با این وضعیت ندارید.');
  }

  async function renderOrderDetail(id) {
    const o = await ui().api(`/api/orders/${encodeURIComponent(id)}`), lines = o.quote?.lines || [];
    await ui().resolveProducts(lines.map(line=>line.productId)).catch(()=>[]);
    $('#customer-content').innerHTML = `<a class="customer-link" href="/account?tab=orders">بازگشت به سفارش‌ها</a><article class="customer-order-detail"><div class="order-header"><h2>سفارش ${esc(o.id.slice(0, 12).toUpperCase())}</h2>${badge(o.status)}</div><p class="muted">تاریخ ثبت: ${date(o.createdAt)}</p>${['canceled','cancel_pending','payment_failed','payment_review','expired'].includes(o.status) ? '' : `<ol class="customer-timeline">${[['awaiting_payment','ثبت سفارش'],['processing','آماده‌سازی'],['shipped','ارسال سفارش'],['completed','تحویل سفارش']].map(([state,title],i) => `<li class="${['awaiting_payment','processing','shipped','completed'].indexOf(o.status) >= i || o.status === 'ready_for_pickup' && i < 2 ? 'done' : ''}">${ui().icon(i === 3 ? 'check' : 'box')}<span>${title}</span></li>`).join('')}</ol>`}<div class="customer-order-lines">${lines.map(line => `<div><a href="/products/${encodeURIComponent(line.slug || '')}"><img src="${esc(productImage(line))}" alt="${esc(line.name)}"></a><div><a href="/products/${encodeURIComponent(line.slug || '')}"><h3>${esc(line.name)}</h3></a><p class="muted">${esc(line.variant)} • ${num(line.quantity)} عدد</p><strong>${money(line.price * line.quantity)}</strong>${o.paymentStatus === 'paid' ? `<button class="customer-link customer-review-button" data-review-product="${esc(line.productId)}" data-review-name="${esc(line.name)}">ثبت دیدگاه</button>` : ''}</div></div>`).join('')}</div><div class="customer-detail-grid"><section><h3>اطلاعات گیرنده</h3><p>${esc(o.address?.name)} • <b dir="ltr">${esc(o.address?.phone)}</b></p><p>${esc(o.address?.province)}، ${esc(o.address?.city)}، ${esc(o.address?.street)}</p><p>کد پستی: ${esc(o.address?.postal)}</p></section><section><h3>اطلاعات پرداخت</h3><dl><dt>مبلغ کالاها</dt><dd>${money(o.quote?.subtotal)}</dd><dt>تخفیف</dt><dd>${money(o.quote?.discount)}</dd><dt>هزینه ارسال</dt><dd>${money(o.quote?.shipping)}</dd><dt>مبلغ نهایی</dt><dd><strong>${money(o.quote?.total)}</strong></dd></dl><p class="muted">${o.paymentStatus === 'paid' ? 'پرداخت موفق' : 'پرداخت تکمیل نشده'}${o.reference ? ` • شماره پیگیری ${esc(o.reference)}` : ''}</p></section></div>${o.shipment?.trackingCode ? `<div class="customer-notice">${ui().icon('truck')}<span>کد رهگیری مرسوله: <b dir="ltr">${esc(o.shipment.trackingCode)}</b></span></div>` : ''}<div class="customer-actions">${o.status === 'awaiting_payment' && o.paymentUrl && new Date(o.expiresAt) > new Date() ? `<a class="btn-primary" href="${esc(o.paymentUrl)}">ادامه پرداخت</a>` : ''}${o.status === 'awaiting_payment' ? '<button id="customer-cancel-order">لغو سفارش</button>' : ''}${o.paymentStatus === 'paid' && ['completed','shipped'].includes(o.status) ? `<button id="customer-return-order">${ui().settings.returnPolicy?.mode==='exceptions'?'گزارش مشکل کالا':'درخواست مرجوعی'}</button>` : ''}</div></article>`;
    $('#customer-cancel-order')?.addEventListener('click', () => {
      const modal = ui().modal('لغو سفارش', '<p>سفارش پرداخت‌نشده لغو شود؟</p><button id="confirm-order-cancel" class="btn-primary">تأیید لغو سفارش</button><p class="form-error" role="alert"></p>');
      $('#confirm-order-cancel', modal).onclick = async event => {
        event.currentTarget.disabled = true;
        try { await ui().api(`/api/orders/${encodeURIComponent(id)}/cancel`, {}); closeModal(modal); ui().toast('درخواست لغو ثبت شد.'); await renderOrderDetail(id); }
        catch (error) { $('.form-error', modal).textContent = error.message; event.currentTarget.disabled = false; }
      };
    });
    $('#customer-return-order')?.addEventListener('click', () => returnModal(o));
    $$('[data-review-product]').forEach(button => button.onclick = () => reviewModal(button.dataset.reviewProduct, button.dataset.reviewName));
  }

  function reviewModal(productId, name) {
    const modal = ui().modal('ثبت دیدگاه', `<p class="muted">${esc(name)}</p><form id="customer-review-form">${selectField({name:'rating',label:'امتیاز شما',value:'5',required:true,options:[{value:'5',label:'۵ — بسیار خوب'},{value:'4',label:'۴ — خوب'},{value:'3',label:'۳ — معمولی'},{value:'2',label:'۲ — ضعیف'},{value:'1',label:'۱ — بسیار ضعیف'}]})}<label>عنوان دیدگاه<input name="title" required maxlength="100" placeholder="نظر شما در یک جمله"></label><label>متن دیدگاه<textarea name="body" rows="4" maxlength="2500" placeholder="تجربه استفاده از این محصول را بنویسید."></textarea></label><p class="form-error" role="alert"></p><button class="btn-primary">ارسال دیدگاه</button><p class="muted small">دیدگاه خریداران پس از بررسی منتشر می‌شود.</p></form>`);
    mountControls(modal);
    $('#customer-review-form', modal).onsubmit = async event => {
      event.preventDefault(); const form = event.currentTarget;if(!validateForm(form))return; const values = new FormData(form), button = $('button', form); button.disabled = true;
      try { await ui().api('/api/reviews', {productId, rating:Number(values.get('rating')), title:values.get('title'), body:values.get('body')}); closeModal(modal); ui().toast('دیدگاه شما ثبت شد و پس از بررسی منتشر می‌شود.'); }
      catch (error) { $('.form-error', form).textContent = error.message; button.disabled = false; }
    };
  }

  async function renderAddresses() {
    addresses = await ui().api('/api/account/addresses') || [];
    $('#customer-content').innerHTML = `<div class="customer-toolbar"><p class="muted">نشانی‌های ذخیره‌شده برای ارسال سفارش‌های شما</p><button class="btn-outline" id="customer-add-address">+ افزودن آدرس جدید</button></div>${addresses.length ? addresses.map(a => `<article class="address-card"><div class="order-header"><strong>${esc(a.label)}</strong>${a.default ? '<span class="status">آدرس پیش‌فرض</span>' : ''}</div><p>${esc(a.address.province)}، ${esc(a.address.city)}، ${esc(a.address.street)}</p><div class="customer-address-meta"><span>کد پستی: ${esc(a.address.postal)}</span><span>${esc(a.address.name)}</span><span dir="ltr">${esc(a.address.phone)}</span></div><div class="customer-actions"><button class="customer-link" data-edit-address="${esc(a.id)}">ویرایش آدرس</button><button class="customer-danger" data-delete-address="${esc(a.id)}">حذف</button></div></article>`).join('') : empty('pin','هنوز آدرسی ثبت نکرده‌اید.','با افزودن آدرس، خرید بعدی را سریع‌تر انجام دهید.',false)}`;
    $('#customer-add-address').onclick = () => addressModal();
    $$('[data-edit-address]').forEach(button => button.onclick = () => addressModal(addresses.find(a => a.id === button.dataset.editAddress)));
    $$('[data-delete-address]').forEach(button => button.onclick = () => {
      const modal = ui().modal('حذف آدرس','<p>این آدرس از حساب شما حذف شود؟</p><button id="confirm-delete-address" class="btn-primary">حذف آدرس</button><p class="form-error" role="alert"></p>');
      $('#confirm-delete-address',modal).onclick = async event => {
        event.currentTarget.disabled = true;
        try { await ui().api(`/api/account/addresses/${encodeURIComponent(button.dataset.deleteAddress)}`,{},'DELETE'); closeModal(modal); await renderAddresses(); ui().toast('آدرس حذف شد.'); }
        catch (error) { $('.form-error',modal).textContent = error.message; event.currentTarget.disabled = false; }
      };
    });
  }

  function addressModal(saved = {}) {
    const a = saved.address || {}, u = user();
    const modal = ui().modal(saved.id ? 'ویرایش آدرس' : 'افزودن آدرس جدید', `<p class="muted">نشانی دقیق به تحویل به‌موقع سفارش کمک می‌کند.</p><form id="customer-address-form"><div class="field-grid">${inputField('label','عنوان آدرس',saved.label||'',{required:true,placeholder:'مثلاً خانه یا محل کار'})}${inputField('name','نام و نام خانوادگی گیرنده',a.name||u.name||'',{required:true})}${inputField('phone','شماره تماس گیرنده',a.phone||u.phone||'',{required:true,type:'tel',placeholder:'۰۹۱۲۱۲۳۴۵۶۷'})}${inputField('postal','کد پستی',a.postal||'',{required:true,help:'کد پستی ۱۰ رقمی؛ بدون خط تیره'})}${window.StoreIranLocations.fields(a)}<label class="full" for="customer-street">نشانی کامل<textarea id="customer-street" name="street" required minlength="10" maxlength="2000" rows="3" placeholder="خیابان، کوچه، پلاک، طبقه و واحد">${esc(a.street || '')}</textarea></label><label class="customer-checkbox full"><input name="default" type="checkbox" ${saved.default ? 'checked' : ''}>انتخاب به‌عنوان آدرس پیش‌فرض</label></div><p class="form-error" role="alert"></p><button class="btn-primary" type="submit">ذخیره آدرس</button></form>`);
    const form=$('#customer-address-form',modal);
    for(const [name,attributes] of Object.entries({label:{maxLength:50},name:{maxLength:120,minLength:2},phone:{dir:'ltr',inputMode:'tel'},postal:{dir:'ltr',inputMode:'numeric',maxLength:10,minLength:10}})){const input=form.elements.namedItem(name);if(input)Object.assign(input,attributes);}
    mountControls(modal);
    form.onsubmit = async event => {
      event.preventDefault();if(!validateForm(form))return;
      const values=new FormData(form), button=$('button[type=submit]',form);button.disabled=true;button.textContent='در حال ذخیره…';formNotice(form,'');
      const address = Object.fromEntries(['name','phone','postal','province','city','street'].map(key => [key,values.get(key)]));
      if(controls()?.normalizeDigits){address.phone=controls().normalizeDigits(address.phone);address.postal=controls().normalizeDigits(address.postal);}
      try { await ui().api('/api/account/addresses',{id:saved.id || '',label:values.get('label'),default:values.get('default') === 'on',address}); closeModal(); await renderAddresses(); ui().toast('آدرس با موفقیت ذخیره شد.'); }
      catch (error) { formNotice(form,error.message);button.disabled=false;button.textContent='ذخیره آدرس'; }
    };
  }

  function renderProfile() {
    const u = user();
    $('#customer-content').innerHTML = `<section class="customer-profile-section"><h2>اطلاعات شخصی</h2><p class="muted">نام شما برای ثبت و تحویل سفارش استفاده می‌شود.</p><form id="customer-profile-form" class="customer-profile-form"><div class="field-grid">${inputField('name','نام و نام خانوادگی',u.name||'',{required:true,placeholder:'نام کامل شما'})}${inputField('phone','شماره موبایل تأییدشده',u.phone||'',{help:'این شماره، شناسه ورود شماست و از این فرم تغییر نمی‌کند.'})}</div><p class="form-error" role="alert"></p><button class="btn-primary" type="submit">ذخیره اطلاعات</button></form></section><div class="customer-divider"></div><section class="customer-profile-section"><h2>روش ورود و امنیت</h2><p class="muted">کد یک‌بارمصرف همیشه در دسترس است. می‌توانید یک رمز عبور هم برای ورود سریع‌تر تنظیم کنید.</p><form id="customer-password-form" class="customer-profile-form"><div class="field-grid">${inputField('password','رمز عبور جدید','',{type:'password',required:true,help:'حداقل ۱۰ نویسه؛ از رمز حساب‌های دیگر استفاده نکنید.'})}${inputField('confirm','تکرار رمز عبور','',{type:'password',required:true})}</div><p class="form-error" role="alert"></p><button class="btn-outline" type="submit">ثبت رمز عبور</button></form></section>`;
    const profile=$('#customer-profile-form'),password=$('#customer-password-form');
    Object.assign(profile.elements.namedItem('name'),{minLength:2,maxLength:120,autocomplete:'name'});
    Object.assign(profile.elements.namedItem('phone'),{readOnly:true,dir:'ltr',autocomplete:'tel'});
    for(const name of ['password','confirm'])Object.assign(password.elements.namedItem(name),{minLength:10,maxLength:200,autocomplete:'new-password'});
    mountControls($('#customer-content'));
    profile.onsubmit = async event => {
      event.preventDefault();if(!validateForm(profile))return;
      const name = new FormData(profile).get('name').trim(), button=$('button[type=submit]',profile);button.disabled=true;button.textContent='در حال ذخیره…';formNotice(profile,'');
      try { await ui().api('/api/account/profile',{name});user().name=name;formNotice(profile,'اطلاعات شما با موفقیت ذخیره شد.',true);ui().toast('اطلاعات حساب ذخیره شد.'); }
      catch (error) {formNotice(profile,error.message);}
      finally{button.disabled=false;button.textContent='ذخیره اطلاعات';}
    };
    password.onsubmit = async event => {
      event.preventDefault();if(!validateForm(password))return;
      const values = new FormData(password), button=$('button[type=submit]',password);
      if(values.get('password')!==values.get('confirm')){formNotice(password,'رمز عبور و تکرار آن یکسان نیست.');password.elements.namedItem('confirm').focus();return;}
      button.disabled=true;button.textContent='در حال ثبت…';formNotice(password,'');
      try{await ui().api('/api/auth/password',{password:values.get('password')});password.reset();formNotice(password,'رمز عبور ثبت شد. ورود با کد یک‌بارمصرف هم فعال است.',true);}
      catch(error){formNotice(password,error.message);}
      finally{button.disabled=false;button.textContent='ثبت رمز عبور';}
    };
  }

  function wishlistIds() {
    if (typeof ui().getWishlist === 'function') return ui().getWishlist();
    try { return JSON.parse(localStorage.getItem('storefront:wishlist') || '[]'); } catch { return []; }
  }
  async function renderWishlist() {
    if (!ui().settings?.modules?.wishlist) { $('#customer-content').innerHTML = empty('heart','این بخش در فروشگاه فعال نیست.','',false); return; }
    const sequence=++wishlistSequence, ids = wishlistIds(), products = ids.length ? await ui().resolveProducts(ids) : [];
    if(sequence!==wishlistSequence||currentTab!=='wishlist')return;
    $('#customer-content').innerHTML = products.length ? `<div class="customer-wishlist-grid">${products.map(p => `<article class="customer-wish-item"><a href="/products/${encodeURIComponent(p.slug)}"><img src="${esc(p.image)}" alt="${esc(p.name)}"><h3>${esc(p.name)}</h3></a><strong>${money(p.variants?.length?Math.min(...p.variants.map(v=>v.price)):0)}</strong><button class="customer-link" data-remove-wish="${esc(p.id)}">حذف از علاقه‌مندی‌ها</button></article>`).join('')}</div>` : empty('heart','لیست علاقه‌مندی‌های شما خالی است.','محصول‌های مورد علاقه‌تان را با لمس قلب ذخیره کنید.');
    $$('[data-remove-wish]').forEach(button => button.onclick = () => {
      if (typeof ui().toggleWishlist === 'function') ui().toggleWishlist(button.dataset.removeWish);
      else localStorage.setItem('storefront:wishlist',JSON.stringify(ids.filter(id => id !== button.dataset.removeWish)));
      renderWishlist().catch(error=>ui().toast(error.message));
    });
  }

  async function renderReturns() {
    returns = await ui().api('/api/customer/returns') || [];
    $('#customer-content').innerHTML = `${ui().settings.returnPolicy?.mode==='exceptions'?`<div class="customer-notice">${esc(ui().settings.returnPolicy.notice)} <a href="/pages/returns">مطالعه شرایط</a></div>`:''}<p class="muted">برای گزارش مشکل، جزئیات سفارش را باز کنید. ثبت درخواست به معنی تأیید بازگشت کالا نیست.</p>${returns.length ? returns.map(r => `<article class="order-card"><div class="order-header"><strong>سفارش ${esc(r.orderId.slice(0,12).toUpperCase())}</strong>${badge(r.status)}</div><p class="muted">${date(r.createdAt)}</p><p>${esc(r.reason)}</p>${r.sellerNote ? `<div class="customer-notice">پاسخ فروشنده: ${esc(r.sellerNote)}</div>` : ''}<a class="customer-link" href="/account?tab=orders&order=${encodeURIComponent(r.orderId)}">جزئیات سفارش</a></article>`).join('') : `<div class="empty">${ui().icon('return')}<h3>درخواست مرجوعی ندارید</h3><p>برای کالای تحویل‌شده، درخواست را از جزئیات سفارش ثبت کنید.</p><a class="btn-outline" href="/account?tab=orders">مشاهده سفارش‌ها</a></div>`}`;
  }

  function returnModal(order) {
    const modal = ui().modal(ui().settings.returnPolicy?.mode==='exceptions'?'گزارش مشکل کالا':'درخواست مرجوعی', `${ui().settings.returnPolicy?.mode==='exceptions'?`<p class="customer-notice">${esc(ui().settings.returnPolicy.notice)}</p>`:''}<p class="muted">سفارش ${esc(order.id.slice(0,12).toUpperCase())}</p><form id="customer-return-form"><label>علت مرجوعی<textarea name="reason" required minlength="10" maxlength="2500" rows="5" placeholder="دلیل مرجوعی و وضعیت کالا را کامل بنویسید."></textarea></label><p class="muted small">پس از بررسی فروشنده، نتیجه در بخش درخواست‌های مرجوعی نمایش داده می‌شود.</p><p class="form-error" role="alert"></p><button class="btn-primary">ثبت درخواست</button></form>`);
    mountControls(modal);
    $('#customer-return-form',modal).onsubmit = async event => {
      event.preventDefault(); const form = event.currentTarget, button = $('button',form); button.disabled = true;
      try { await ui().api('/api/customer/returns',{orderId:order.id,reason:new FormData(form).get('reason')}); closeModal(modal); ui().toast('درخواست مرجوعی ثبت شد.'); if(ui().navigate)await ui().navigate('/account?tab=returns');else location.href='/account?tab=returns'; }
      catch (error) { $('.form-error',form).textContent = error.message; button.disabled = false; }
    };
  }

  window.StoreCustomer = {renderAccount};
})();
