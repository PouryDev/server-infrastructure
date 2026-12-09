(() => {
  'use strict';
  let hooks={},sequence=0,controller,renderQueue=Promise.resolve(),lastURL=location.href,historyIndex=0,restoringHistory=false;
  let progressTimer,progressRemovalTimer,progressValue=0;
  const routes=/^\/(?:$|shop$|search$|categories$|brands$|manufacturers$|flashsales$|outlet$|collections\/|category\/|products\/|pages\/|blog(?:\/|$)|account(?:\/|$)|seller(?:\/|$)|admin(?:\/|$)|login$|order$|cart$|checkout$|payment\/result$|demo-payment\/)/;
  function localURL(raw){try{const url=new URL(raw,location.href);return url.origin===location.origin&&routes.test(url.pathname)?url:null;}catch{return null;}}
  function progress(busy){
    document.getElementById('app')?.setAttribute('aria-busy',String(busy));
    document.documentElement.classList.toggle('route-pending',busy);
    clearTimeout(progressTimer);clearTimeout(progressRemovalTimer);
    let bar=document.getElementById('route-progress');
    const smooth=['ulduz-gallery','hamid-diamond'].includes(document.documentElement.getAttribute('data-storefront-template'))&&!document.body.classList.contains('panel-mode');
    const reducedMotion=window.matchMedia?.('(prefers-reduced-motion: reduce)').matches;
    if(busy){
      if(bar?.classList.contains('is-complete')){bar.remove();bar=null;}
      if(!bar){
        bar=document.createElement('div');bar.id='route-progress';
        if(smooth){
          bar.className='route-progress-smooth';bar.setAttribute('role','progressbar');bar.setAttribute('aria-label','در حال باز کردن صفحه');
          bar.innerHTML='<span class="route-progress-track"></span>';progressValue=reducedMotion ? .35 : .08;
          bar.firstElementChild.style.transform=`scaleX(${progressValue})`;
        }else{
          bar.setAttribute('role','status');bar.setAttribute('aria-live','polite');bar.innerHTML='<span class="route-progress-track"></span><span class="route-progress-label">در حال باز کردن صفحه…</span>';
        }
        document.body.append(bar);
      }
      if(bar.classList.contains('route-progress-smooth')&&!reducedMotion){
        const advance=()=>{
          if(!bar.isConnected||!document.documentElement.classList.contains('route-pending'))return;
          progressValue=Math.min(.9,progressValue+(1-progressValue)*.08);
          bar.firstElementChild.style.transform=`scaleX(${progressValue})`;
          if(progressValue<.9)progressTimer=setTimeout(advance,180);
        };
        if(progressValue<.9)progressTimer=setTimeout(advance,180);
      }
    }else if(bar?.classList.contains('route-progress-smooth')){
      bar.firstElementChild.style.transform='scaleX(1)';bar.classList.add('is-complete');
      progressRemovalTimer=setTimeout(()=>{bar.remove();progressValue=0;},reducedMotion?80:440);
    }else bar?.remove();
  }
  function recover(url,error){
    document.querySelector('.navigation-error')?.remove();
    const banner=document.createElement('div');banner.className='navigation-error';banner.setAttribute('role','alert');
    const text=document.createElement('span');text.textContent='صفحه باز نشد؛ اتصال را بررسی کنید و دوباره تلاش کنید.';banner.append(text);
    const retry=document.createElement('button');retry.type='button';retry.textContent='تلاش دوباره';retry.onclick=()=>{banner.remove();navigate(url,{force:true});};banner.append(retry);
    const close=document.createElement('button');close.type='button';close.setAttribute('aria-label','بستن پیام');close.textContent='بستن';close.onclick=()=>banner.remove();banner.append(close);
    document.getElementById('app')?.prepend(banner);
  }
  function restorePop(options){
    if(options.history!=='none')return;
    if(Number.isInteger(options.targetIndex)&&options.targetIndex!==historyIndex){restoringHistory=true;history.go(historyIndex-options.targetIndex);}
    else history.replaceState({...history.state,storefrontIndex:historyIndex},'',lastURL);
  }
  async function navigate(raw,options={}){
    const target=localURL(raw);if(!target)return false;
    const id=++sequence;
    if(!options.force&&!options.refreshSession&&target.href===lastURL&&!document.documentElement.classList.contains('route-pending'))return true;
    if(hooks.canLeave&&await hooks.canLeave()===false){restorePop(options);if(id===sequence)progress(false);return false;}
    if(id!==sequence)return false;
    controller?.abort();controller=new AbortController();const signal=controller.signal;
    hooks.abort?.();progress(true);
    try{
      await hooks.ready?.();if(id!==sequence)return false;
      const response=await fetch(target.href,{credentials:'same-origin',headers:{Accept:'text/html','X-Storefront-Navigation':'1'},signal});
      if(response.status>=500)throw new Error('unavailable');
      const source=await response.text();if(id!==sequence)return false;
      const page=new DOMParser().parseFromString(source,'text/html'),content=page.getElementById('app');
      if(!content)throw new Error('invalid page');
      let bootstrap={};try{bootstrap=JSON.parse(page.getElementById('storefront-bootstrap')?.textContent||'{}');}catch{}
      const canonical=localURL(response.url||target.href)||target;
      const perform=async()=>{
        if(id!==sequence)return;
        if(options.refreshSession)await hooks.refreshSession?.({signal});
        if(id!==sequence)return;
        if(options.history!=='none'){
          history.replaceState({...history.state,storefrontIndex:historyIndex,storefrontScroll:[window.scrollX||0,window.scrollY||0]},'',location.href);
          if(!options.replace)historyIndex++;
          history[options.replace?'replaceState':'pushState']({storefront:true,storefrontIndex:historyIndex},'',canonical.href);
        }
        const app=document.getElementById('app');app.innerHTML=content.innerHTML;
        document.title=page.title||document.title;
        for(const selector of ['meta[name="description"]','meta[name="robots"]','link[rel="canonical"]','meta[property^="og:"]','meta[name^="twitter:"]','script#storefront-structured-data']){document.head.querySelectorAll(selector).forEach(node=>node.remove());page.head.querySelectorAll(selector).forEach(node=>document.head.append(node.cloneNode(true)));}
        await hooks.render?.({bootstrap,signal,url:canonical,id});
        if(id!==sequence)return;
        if(options.history==='none'&&Number.isInteger(options.targetIndex))historyIndex=options.targetIndex;
        history.replaceState({...history.state,storefrontIndex:historyIndex},'',location.href);
        lastURL=location.href;
        const scroll=options.scroll||[0,0];
        window.scrollTo?.({left:scroll[0],top:scroll[1],behavior:'auto'});
        if(options.focus!==false&&!document.querySelector('[role=dialog]'))app.focus({preventScroll:true});
        document.dispatchEvent(new CustomEvent('storefront:navigated',{detail:{url:lastURL}}));
      };
      renderQueue=renderQueue.catch(()=>{}).then(perform);await renderQueue;return id===sequence;
    }catch(error){if(error.name!=='AbortError'&&id===sequence){restorePop(options);recover(target.href,error);}return false;}
    finally{if(id===sequence)progress(false);}
  }
  document.addEventListener('click',event=>{
    if(event.defaultPrevented||event.button>0||event.ctrlKey||event.metaKey||event.shiftKey||event.altKey)return;
    const link=event.target.closest('a[href]');if(!link||link.hasAttribute('data-panel-action')||link.download||link.dataset.noSpa!==undefined||link.target&&link.target!=='_self')return;
    const url=localURL(link.href);if(!url)return;
    if(url.hash&&url.pathname===location.pathname&&url.search===location.search)return;
    event.preventDefault();navigate(url.href);
  });
  document.addEventListener('submit',event=>{
    const form=event.target;if(!form.matches('form.search-form,form.mobile-search'))return;
    event.preventDefault();const url=new URL('/search',location.origin),value=new FormData(form).get('q');if(String(value||'').trim())url.searchParams.set('q',String(value).trim());navigate(url.href);
  });
  window.addEventListener('popstate',event=>{
    if(restoringHistory){restoringHistory=false;return;}
    if(new URL(lastURL).pathname+new URL(lastURL).search===location.pathname+location.search)return;
    navigate(location.href,{history:'none',targetIndex:event.state?.storefrontIndex,scroll:event.state?.storefrontScroll||[0,0],focus:false,force:true});
  });
  window.StoreNavigation={navigate,configure(value){hooks=value;lastURL=location.href;historyIndex=history.state?.storefrontIndex||0;history.replaceState({...history.state,storefrontIndex:historyIndex},'',lastURL);},get pending(){return document.documentElement.classList.contains('route-pending');}};
})();
