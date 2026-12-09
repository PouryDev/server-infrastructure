(() => {
  'use strict';
  // Host protocol follows Gapchi client/public/widget.js and WidgetApp.tsx.
  // Identity is delivered only by postMessage to the configured Gapchi origin.
  let mounted = null;
  const positions = ['right','left','bottom-right','bottom-left','top-right','top-left'];

  function mount(config, session, api) {
    mounted?.destroy();
    if (!config?.modules?.support || !config.gapchiUrl || !config.gapchiChannel) return;
    let base;
    try {
      const parsed = new URL(config.gapchiUrl);
      const local = host => host === 'localhost' || host.endsWith('.localhost');
      const localHTTP = parsed.protocol === 'http:' && local(parsed.hostname) && local(new URL(location.origin).hostname);
      if (parsed.protocol !== 'https:' && !localHTTP || parsed.username || parsed.password) return;
      base = parsed.origin;
    } catch { return; }

    const frame = document.createElement('iframe');
    frame.id = 'storefront-gapchi-widget';
    frame.src = `${base}/widget/${encodeURIComponent(config.gapchiChannel)}?parent_origin=${encodeURIComponent(location.origin)}`;
    frame.title = 'گفتگو با پشتیبانی';
    frame.allow = 'microphone; clipboard-write';
    frame.referrerPolicy = 'strict-origin-when-cross-origin';
    frame.style.cssText = 'position:fixed;width:76px;height:76px;border:0;background:transparent;box-shadow:none;z-index:2147483000;color-scheme:normal;display:block';
    let placement = {position:'right',offset_x:16,offset_y:16}, opened = false, proactive = false, visible = true, mobile = true, identity = null, identityPromise = null;
    let scrollLock = null;
    const send = (type, payload = {}) => frame.contentWindow?.postMessage({source:'saadat-host',type,...payload},base);
    const page = () => send('page',{url:location.href,title:document.title,referrer:document.referrer});
    const bounded = (value, fallback) => Number.isFinite(Number(value)) && value !== '' ? Math.max(0,Math.min(240,Number(value))) : fallback;
    const lockPage = locked => {
      if (locked === Boolean(scrollLock)) return;
      if (!locked) {
        if (!scrollLock) return;
        const saved = scrollLock; scrollLock = null;
        for (const [style, values] of saved.styles) for (const [name,value,priority] of values) {
          if (value) style.setProperty(name,value,priority); else style.removeProperty(name);
        }
        window.scrollTo?.(saved.x,saved.y);
        return;
      }
      const html = document.documentElement?.style, body = document.body?.style;
      if (!html?.getPropertyValue || !body?.getPropertyValue) return;
      const snapshot = (style,names) => [style,names.map(name => [name,style.getPropertyValue(name),style.getPropertyPriority(name)])];
      scrollLock = {x:window.scrollX || 0,y:window.scrollY || 0,styles:[snapshot(html,['overflow','overscroll-behavior']),snapshot(body,['overflow','position','top','left','right','width','overscroll-behavior'])]};
      html.setProperty('overflow','hidden'); html.setProperty('overscroll-behavior','none');
      for (const [name,value] of Object.entries({overflow:'hidden',position:'fixed',top:`${-scrollLock.y}px`,left:`${-scrollLock.x}px`,right:'auto',width:'100%','overscroll-behavior':'none'})) body.setProperty(name,value);
    };
    const size = () => {
      const viewport = window.visualViewport;
      const width = viewport?.width || innerWidth, height = viewport?.height || innerHeight;
      const mobileViewport = innerWidth <= 767;
      frame.hidden = !visible || (!mobile && mobileViewport);
      frame.style.display = frame.hidden ? 'none' : 'block';
      const fullscreen = opened && mobileViewport && !frame.hidden;
      lockPage(fullscreen);
      const position = positions.includes(placement.position) ? placement.position : 'right';
      if (fullscreen) {
        frame.style.left = `${Math.max(0,viewport?.offsetLeft || 0)}px`;
        frame.style.top = `${Math.max(0,viewport?.offsetTop || 0)}px`;
        frame.style.right = frame.style.bottom = 'auto';
        frame.style.width = frame.style.maxWidth = `${width}px`;
        frame.style.height = frame.style.maxHeight = `${height}px`;
        send('placement',{position,fullscreen:true});
        return;
      }
      const x = Math.min(bounded(placement.offset_x,16),Math.max(0,(width - 76) / 2));
      const left = position === 'left' || position.endsWith('-left'), top = position.startsWith('top-');
      const clearance = width < 768 && !top ? (['/checkout','/order','/cart'].includes(location.pathname) ? 132 : 76) : 0;
      const y = Math.min(Math.max(clearance,bounded(placement.offset_y,16)),Math.max(0,(height - 76) / 2));
      const keyboard = Math.max(0,innerHeight - height - (viewport?.offsetTop || 0));
      frame.style.left = left ? `max(${x}px, env(safe-area-inset-left, 0px))` : 'auto';
      frame.style.right = left ? 'auto' : `max(${x}px, env(safe-area-inset-right, 0px))`;
      frame.style.top = top ? `max(${y}px, env(safe-area-inset-top, 0px))` : 'auto';
      frame.style.bottom = top ? 'auto' : `max(${y + keyboard}px, env(safe-area-inset-bottom, 0px))`;
      frame.style.maxWidth = `calc(100vw - ${x * 2}px)`;
      frame.style.maxHeight = `${Math.max(0,height - y * 2)}px`;
      frame.style.width = opened ? `${Math.min(400,width - x * 2)}px` : proactive ? `${Math.min(290,width - x * 2)}px` : '76px';
      frame.style.height = opened ? `${Math.min(680,height - y * 2)}px` : proactive ? '200px' : '76px';
      send('placement',{position,fullscreen:false});
    };
    const identify = () => {
      if (identity) { send('identify',{identity}); return; }
      if (!session?.user?.id || identityPromise) return;
      identityPromise = api('/api/support/identity').then(value => {
        if (!frame.isConnected) return;
        identity = value;
        send('identify',{identity});
      }).catch(() => {
        // Anonymous chat remains usable if signed identification is unconfigured.
      });
    };
    const message = event => {
      if (event.origin !== base || event.source !== frame.contentWindow || event.data?.source !== 'saadat-widget') return;
      const data = event.data;
      if (data.type === 'ready') { size(); page(); identify(); }
      if (data.type === 'resize') { opened = Boolean(data.open); size(); }
      if (data.type === 'proactive') { proactive = Boolean(data.visible); size(); }
      if (data.type === 'settings') {
        placement = {...placement,position:data.position,offset_x:data.offset_x,offset_y:data.offset_y};
        mobile = data.show_mobile !== false;
        size();
      }
      if (data.type === 'visibility') { visible = Boolean(data.visible); size(); }
      if (data.type === 'event') window.dispatchEvent(new CustomEvent('gapchi-chat',{detail:{name:String(data.name || '')}}));
    };
    const widgetApi = Object.freeze({open:() => send('open'),close:() => send('close'),trackPage:page});
    window.GapchiChat = widgetApi;
    window.addEventListener('message',message);
    window.addEventListener('resize',size);
    window.addEventListener('pagehide',unlockPage);
    window.addEventListener('pageshow',size);
    window.visualViewport?.addEventListener('resize',size);
    window.visualViewport?.addEventListener('scroll',size);
    const timer = setInterval(page,30000);
    mounted = {destroy:() => {
      clearInterval(timer);
      window.removeEventListener('message',message);
      window.removeEventListener('resize',size);
      window.removeEventListener('pagehide',unlockPage);
      window.removeEventListener('pageshow',size);
      window.visualViewport?.removeEventListener('resize',size);
      window.visualViewport?.removeEventListener('scroll',size);
      lockPage(false);
      frame.remove();
      if (window.GapchiChat === widgetApi) delete window.GapchiChat;
    }};
    size();
    document.body.appendChild(frame);

    function unlockPage() { lockPage(false); }
  }

  window.StoreGapchi = {mount};
})();
