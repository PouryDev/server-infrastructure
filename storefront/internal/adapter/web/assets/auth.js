(() => {
  'use strict';
  let disposeCurrent=()=>{};
  const phoneLogin=value=>{const compact=value.replace(/[\s()\-\u00ad\u061c\u200b-\u200f\u202a-\u202e\u2060-\u206f\ufeff]/g,'');if(/^09[0-9]{9}$/.test(compact))return '+98'+compact.slice(1);if(/^00989[0-9]{9}$/.test(compact))return '+'+compact.slice(2);if(/^989[0-9]{9}$/.test(compact))return '+'+compact;if(/^\+989[0-9]{9}$/.test(compact))return compact;return value;};
  const safeNext=value=>{try{const url=new URL(value||'/account',location.origin);return url.origin===location.origin?url.pathname+url.search+url.hash:'/account';}catch{return '/account';}};
  async function login(full=false){
    disposeCurrent();
    const S=window.Storefront,C=window.StoreControls,esc=S.escape;
    let host,options,mode='otp',phone='',name='',resendAt=0,timer;
    const dispose=()=>{clearInterval(timer);};disposeCurrent=dispose;
    const next=full?safeNext(new URLSearchParams(location.search).get('next')):location.pathname+location.search+location.hash;
    const loading='<div class="auth-loading" role="status">در حال آماده‌سازی ورود…</div>';
    if(full){document.querySelector('#app').innerHTML='<section class="login-page"><div class="login-card auth-card" id="auth-card"><h1>ورود یا ساخت حساب</h1><div id="auth-content">'+loading+'</div></div></section>';host=document.querySelector('#auth-content');}
    else{host=S.modal('ورود یا ساخت حساب','<div id="auth-content">'+loading+'</div>').querySelector('#auth-content');}
    const busy=(form,value,text)=>{form.setAttribute('aria-busy',String(value));form.querySelectorAll('button,input').forEach(el=>{if(value){el.dataset.authDisabled=String(el.disabled);el.disabled=true;}else{el.disabled=el.dataset.authDisabled==='true';delete el.dataset.authDisabled;}});const button=form.querySelector('[type=submit]');if(button)button.textContent=text;};
    const error=(form,message)=>{const el=form.querySelector('.form-error');el.textContent=message;el.setAttribute('role','alert');};
    function remember(){const form=host.querySelector('form');if(form?.elements.phone){const value=C.normalizeDigits(form.elements.phone.value).trim();phone=mode==='password'?phoneLogin(value):value;}if(form?.elements.name)name=form.elements.name.value.trim();}
    function switchMode(nextMode){remember();mode=nextMode;render();}
    function render(){
      if(!host.isConnected)return;
      const register=mode==='register',code=mode==='code',password=mode==='password'||register;
      const field=(label,fieldName,type,attrs='')=>`<label class="auth-field"><span>${label}</span><input name="${fieldName}" type="${type}" aria-label="${label}" ${attrs}></label>`;
      const username=mode==='password';
      const phoneField=username?field('شماره همراه یا آیدی اینستاگرام','phone','text',`autocomplete="username" dir="ltr" value="${esc(phone)}" maxlength="255" required`):field('شماره همراه','phone','tel',`autocomplete="tel" inputmode="tel" dir="ltr" value="${esc(phone)}" maxlength="16" pattern="(0|\\+98|0098)?9[0-9]{9}" required`);
      host.innerHTML=`${!code?`<div class="auth-methods" role="group" aria-label="روش ورود">${options.otp?`<button type="button" data-auth-mode="otp" aria-pressed="${mode==='otp'}">ورود با پیامک</button>`:''}<button type="button" data-auth-mode="password" aria-pressed="${mode==='password'}">ورود با رمز عبور</button>${options.registration?`<button type="button" data-auth-mode="register" aria-pressed="${register}">ساخت حساب</button>`:''}</div>`:''}<p class="auth-description">${register?'نام و شماره همراه خود را وارد کنید و یک رمز عبور بسازید.':code?'کد تأیید شماره همراه خود را وارد کنید.':password?'با شماره همراه یا آیدی اینستاگرام و رمز عبور وارد حساب شوید.':'شماره همراه خود را برای دریافت کد ورود وارد کنید.'}</p><form id="login-form" class="auth-form" novalidate>${register?field('نام و نام خانوادگی','name','text',`value="${esc(name)}" autocomplete="name" minlength="2" maxlength="120" required`):''}${code?`<p class="auth-phone"><bdi>${esc(phone)}</bdi><button type="button" class="text-button" id="change-phone">ویرایش شماره</button></p>${field('کد تأیید','code','text','autocomplete="one-time-code" inputmode="numeric" dir="ltr" pattern="[0-9]{6}" minlength="6" maxlength="6" required')}`:phoneField}${password?field('رمز عبور','password','password',`autocomplete="${register?'new-password':'current-password'}" ${register?'minlength="10" maxlength="128"':''} required`):''}${register?field('تکرار رمز عبور','passwordRepeat','password','autocomplete="new-password" minlength="10" maxlength="128" required')+'<p class="auth-help">رمز عبور باید بین ۱۰ تا ۱۲۸ نویسه باشد.</p>':''}<p class="form-error" role="alert"></p><button class="btn-primary" type="submit">${register?'ساخت حساب':code?'تأیید و ورود':password?'ورود':'دریافت کد ورود'}</button>${code?'<div class="auth-code-actions"><button type="button" class="text-button" id="resend-code" disabled>ارسال مجدد کد</button><button type="button" class="text-button" data-auth-mode="password">ورود با رمز عبور</button></div>':''}<p class="consent">با ادامه، <a href="/pages/terms">قوانین فروشگاه</a> را می‌پذیرید.</p></form>`;
      const form=host.querySelector('form');C.mount(form);
      host.querySelectorAll('[data-auth-mode]').forEach(button=>button.onclick=()=>switchMode(button.dataset.authMode));
      host.querySelector('#change-phone')?.addEventListener('click',()=>switchMode('otp'));
      form.querySelectorAll('[name=phone],[name=code]').forEach(input=>input.addEventListener('input',()=>{input.value=C.normalizeDigits(input.value).replace(/\s+/g,'');}));
      form.onsubmit=submit;
      if(code){host.querySelector('#resend-code').onclick=()=>requestCode(form,true);paintCountdown();clearInterval(timer);timer=setInterval(()=>{if(!host.isConnected){dispose();return;}paintCountdown();},1000);}
      requestAnimationFrame(()=>{if(host.isConnected)form.querySelector(code?'[name=code]':register?'[name=name]':'[name=phone]')?.focus();});
    }
    function paintCountdown(){const button=host.querySelector('#resend-code');if(!button)return;const seconds=Math.max(0,Math.ceil((resendAt-Date.now())/1000));button.disabled=seconds>0;button.textContent=seconds?`ارسال مجدد تا ${new Intl.NumberFormat('fa-IR').format(seconds)} ثانیه`:'ارسال مجدد کد';}
    async function requestCode(form,resend=false){
      const buttonText=resend?'تأیید و ورود':'دریافت کد ورود';busy(form,true,resend?'در حال ارسال مجدد…':'در حال ارسال کد…');error(form,'');
      try{const result=await S.api('/api/auth/otp',{phone});if(!host.isConnected)return;resendAt=Date.now()+60000;mode='code';render();if(options.mock&&result.demoCode){const input=host.querySelector('[name=code]');input.value=C.normalizeDigits(result.demoCode);input.dispatchEvent(new Event('input',{bubbles:true}));}}
      catch(err){if(host.isConnected){busy(form,false,buttonText);error(form,err.message);}}
    }
    async function submit(event){
      event.preventDefault();const form=event.currentTarget;remember();if(!C.validate(form))return;
      if(mode==='otp'){await requestCode(form);return;}
      if(mode==='register'&&form.elements.password.value!==form.elements.passwordRepeat.value){error(form,'رمز عبور و تکرار آن یکسان نیست.');form.elements.passwordRepeat.focus();return;}
      const action=mode==='register'?'ساخت حساب':mode==='code'?'تأیید و ورود':'ورود';
      const body=mode==='register'?{name,phone,password:form.elements.password.value}:mode==='code'?{phone,code:C.normalizeDigits(form.elements.code.value)}:{phone,password:form.elements.password.value};
      busy(form,true,'در حال ورود…');error(form,'');
      try{const result=await S.api(mode==='register'?'/api/auth/register':'/api/auth/login',body);if(!host.isConnected)return;if(S.session)Object.assign(S.session,{user:result.user,csrf:result.csrf});dispose();S.closeModal();if(S.navigate)await S.navigate(next,{refreshSession:true,replace:full});else location.href=next;}
      catch(err){if(host.isConnected){busy(form,false,action);error(form,err.message);}}
    }
    async function load(){
      try{options=await S.api('/api/auth/options');if(!host.isConnected)return;mode=options.otp?'otp':'password';render();}
      catch(err){if(!host.isConnected)return;host.innerHTML=`<div class="auth-loading" role="alert"><p>${esc(err.message)}</p><button type="button" class="btn-outline" id="auth-retry">تلاش دوباره</button></div>`;host.querySelector('#auth-retry').onclick=load;}
    }
    await load();
  }
  window.StoreAuth={login,dispose:()=>disposeCurrent()};
})();
