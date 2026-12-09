(() => {
  'use strict';
  const base = '/assets/images/lenz/';
  const vision = base+'vision/';
  const rgba = /^#[0-9a-f]{6}$/i;
  const $ = (root, selector) => root.querySelector(selector);
  let runtime, modelPromise, activeDialog;
  const eyeMark = '<svg width="23" height="23" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.5" aria-hidden="true"><path d="M2 12s4-6 10-6 10 6 10 6-4 6-10 6-10-6-10-6Z"/><circle cx="12" cy="12" r="3"/></svg>';
  const escape = value => String(value??'').replace(/[&<>"']/g,c=>({'&':'&amp;','<':'&lt;','>':'&gt;','"':'&quot;',"'":'&#39;'}[c]));
  const sizeFor = (w,h,edge) => [Math.max(1,Math.round(w*edge/Math.max(w,h))), Math.max(1,Math.round(h*edge/Math.max(w,h)))];
  const sampleURL = base+'sample.jpg';
  const imageFrom = src => new Promise((resolve,reject) => {
    const img = new Image();
    img.onload=()=>resolve(img);
    img.onerror=()=>reject(new Error('عکس قابل خواندن نیست.'));
    img.src=src;
  });
  const imageForFile = file => new Promise((resolve,reject) => {
    const reader=new FileReader();
    reader.onerror=()=>reject(new Error('عکس قابل خواندن نیست.'));
    reader.onload=()=>imageFrom(reader.result).then(resolve,reject);
    reader.readAsDataURL(file);
  });
  function faceEngine() {
    if (!modelPromise) modelPromise = (async()=>{
      runtime ??= import(vision+'vision_bundle.mjs');
      const {FaceLandmarker,FilesetResolver}=await runtime;
      const files=await FilesetResolver.forVisionTasks(vision+'wasm');
      return FaceLandmarker.createFromOptions(files,{
        baseOptions:{modelAssetPath:vision+'face_landmarker.task',delegate:'CPU'},
        runningMode:'IMAGE',numFaces:1,minFaceDetectionConfidence:.45,
        minFacePresenceConfidence:.45,minTrackingConfidence:.55
      });
    })().catch(error=>{ runtime=null;modelPromise=null;throw error;});
    return modelPromise;
  }
  // Polygon follows upper and lower lids. Use iris mesh indices rather than
  // anchoring the effect to the midpoint of the eye socket.
  const eyes=[
    {center:468,rim:[469,470,471,472],lid:[33,246,161,160,159,158,157,173,133,155,154,153,145,144,163,7],ends:[33,133],opening:[159,145]},
    {center:473,rim:[474,475,476,477],lid:[362,398,384,385,386,387,388,466,263,249,390,373,374,380,381,382],ends:[362,263],opening:[386,374]}
  ];
  const distance=(a,b)=>Math.hypot(a.x-b.x,a.y-b.y);
  function geometries(landmarks, w, h) {
    if (!landmarks || landmarks.length < 478) return [null,null];
    const pt=i=>({x:landmarks[i].x*w,y:landmarks[i].y*h});
    return eyes.map(eye=>{
      const center=pt(eye.center),rim=eye.rim.map(pt),lid=eye.lid.map(pt);
      const width=distance(...eye.ends.map(pt)),opening=distance(...eye.opening.map(pt));
      const radius=rim.reduce((sum,p)=>sum+distance(center,p),0)/4;
      if (!Number.isFinite(radius)||width<14||opening/width<.125||radius<2.6||radius>width*.42) return null;
      const turnX=Math.max(-.55,Math.min(.55,(center.x-(pt(eye.ends[0]).x+pt(eye.ends[1]).x)/2)/width*2));
      return {...center,r:radius*1.04,sx:1-Math.abs(turnX)*.27,lid};
    });
  }
  function paint(ctx, geometry, texture, tone, blend) {
    for (const g of geometry) {
      if (!g) continue;
      ctx.save();
      ctx.beginPath();
      g.lid.forEach(({x,y},i)=>i ? ctx.lineTo(x,y) : ctx.moveTo(x,y));
      ctx.closePath();
      ctx.clip();
      ctx.translate(g.x,g.y);
      ctx.scale(g.sx,1);
      const r=g.r;
      ctx.globalAlpha=blend;
      if (texture) {
        const d=r/.944;
        ctx.drawImage(texture,-d,-d,2*d,2*d);
      } else {
        const gradient=ctx.createRadialGradient(0,0,r*.30,0,0,r);
        gradient.addColorStop(0,tone+'00'); gradient.addColorStop(.28,tone+'ad');
        gradient.addColorStop(.86,tone+'ca'); gradient.addColorStop(1,tone+'00');
        ctx.fillStyle=gradient;
        ctx.fillRect(-r,-r,r*2,r*2);
      }
      ctx.restore();
    }
  }
  function assetFor(product,variant) {
    const key=/^lenz-([a-z]+)$/.exec(product.slug)?.[1];
    return key&&variant.image===base+key+'.jpg' ? base+key+'-texture.png' : '';
  }
  const eligible = p => p.category==='لنز رنگی'&&p.variants.some(v=>rgba.test(v.color||''));
  function bind(p,getVariant) {
    if (!eligible(p)) return;
    const target=document.querySelector('.product-detail .buy-row');
    if (!target) return;
    const area=document.createElement('section');
    area.className='lz-product-try';
    area.innerHTML=`<div class="lz-try-glyph">${eyeMark}</div><div><span class="lz-try-label" dir="ltr">VIRTUAL FITTING</span><strong>این رنگ روی چشم تو چطوره؟</strong><small>پرو با دوربین یا عکس</small></div><button type="button" class="lz-btn lz-filled">امتحان کن <span aria-hidden="true">↖</span></button>`;
    target.before(area);
    const button=$(area,'button');
    const open=mode=>{const current=getVariant();const variant=current&&rgba.test(current.color||'')?current:p.variants.find(v=>rgba.test(v.color||''));if(variant) fitting(p,variant,mode,button);};
    button.addEventListener('click',()=>open('live'));
    const mode=new URL(location.href).searchParams.get('try');
    if (mode==='live'||mode==='photo') open(mode);
  }
  function fitting(p,v,initial,trigger) {
    activeDialog?.close();
    const d=document.createElement('dialog');
    d.className='lz-fitting';
    d.setAttribute('aria-labelledby','lz-fitting-title');
    d.innerHTML=`<div class="lz-dialog-inner">
      <header class="lz-dialog-head"><div><span class="lz-kicker" dir="ltr"><i></i> VIRTUAL FITTING</span><h2 id="lz-fitting-title">پرو روی چشم من</h2></div><button class="lz-close" type="button" data-close aria-label="بستن" autofocus>×</button></header>
      <div class="lz-tone"><i style="background:${v.color}"></i><strong>${escape(v.colorName||v.name)}</strong><span>·</span><a href="/shop" data-other>رنگ‌های دیگر</a></div>
      <div class="lz-mode-picker" aria-label="روش پرو"><button type="button" data-mode="live">◉ &nbsp; دوربین زنده</button><button type="button" data-mode="photo">▧ &nbsp; پرو با عکس</button></div>
      <div class="lz-stage">
        <video playsinline muted hidden></video><canvas aria-label="پیش‌نمایش پرو" hidden></canvas><img alt="نتیجهٔ پرو با عکس" hidden>
        <div class="lz-stage-placeholder">${eyeMark}<strong>لنز رو روی چشم خودت ببین</strong><small>برای نتیجه، روبه‌رو و در نور یکنواخت باش.</small></div>
      </div>
      <div class="lz-stage-actions" data-live hidden><button type="button" class="lz-btn lz-filled" data-start>روشن کردن دوربین</button><button type="button" class="lz-btn lz-line" data-stop hidden>خاموش کردن دوربین</button><small>ویدئو روی دستگاهت می‌مونه.</small></div>
      <div class="lz-photo-actions" data-photo hidden>
        <div class="lz-file-row"><label>عکس روبه‌رو <input type="file" accept="image/*" aria-label="انتخاب عکس روبه‌رو"></label><button class="lz-btn lz-line" type="button" data-sample>استفاده از عکس نمونه</button></div>
        <label data-consent-row hidden><input type="checkbox" data-consent> اجازه می‌دم همین عکس برای این پرو به GapGPT فرستاده بشه.</label>
        <div class="lz-stage-actions"><button type="button" class="lz-btn lz-filled" data-generate disabled>ساخت پیش‌نمایش ۴۸۰</button><button class="lz-btn lz-line" type="button" data-compare hidden aria-pressed="false">نمایش عکس اصلی</button></div>
      </div>
      <p class="lz-status" role="status" aria-live="polite"></p>
      <small class="lz-fineprint">پیش‌نمایش تقریبی رنگه و با نور و رنگ پایهٔ چشم فرق می‌کنه.</small>
    </div>`;
    document.body.append(d);
    activeDialog=d;
    const video=$(d,'video'),canvas=$(d,'canvas'),result=$(d,'.lz-stage img'),placeholder=$(d,'.lz-stage-placeholder'),ctx=canvas.getContext('2d');
    const start=$(d,'[data-start]'),stop=$(d,'[data-stop]'),generate=$(d,'[data-generate]'),status=$(d,'.lz-status');
    const compare=$(d,'[data-compare]'), consent=$(d,'[data-consent]'), file=$(d,'input[type=file]');
    let mode,engine,stream,frame=0,lastPaint=0,lastVideo=-1,smooth=[null,null],ticket=0;
    let photo=null,photoMode=null,busy=false,edited='',original='',texture=null,life=new AbortController();
    const textureURL=assetFor(p,v);
    if(textureURL) imageFrom(textureURL).then(image=>{texture=image;},()=>{});
    const note=(text,tone='')=>{status.textContent=text;status.dataset.tone=tone;};
    const show=el=>{for(const element of [canvas,result,placeholder])element.hidden=el!==element;};
    const updateGenerate=()=>{generate.disabled=!photo||!photoMode||busy||(photoMode==='gapgpt'&&!consent.checked);
      file.disabled=busy;$(d,'[data-sample]').disabled=busy;};
    const stopCamera=()=>{
      ++ticket;
      cancelAnimationFrame(frame);frame=0;
      if(stream)stream.getTracks().forEach(track=>track.stop());
      stream=null;video.srcObject=null;video.hidden=true;smooth=[null,null];lastVideo=-1;lastPaint=0;
      start.disabled=false;start.hidden=false;stop.hidden=true;
    };
    function tick(now) {
      if(!stream||!d.open||mode!=='live')return;
      frame=requestAnimationFrame(tick);
      if (now-lastPaint<55||video.readyState<2||video.currentTime===lastVideo) return;
      lastPaint=now;lastVideo=video.currentTime;
      const [w,h]=sizeFor(video.videoWidth,video.videoHeight,640);
      if(canvas.width!==w||canvas.height!==h){canvas.width=w;canvas.height=h;}
      ctx.drawImage(video,0,0,w,h);
      try {
        const g=geometries(engine.detectForVideo(video,now).faceLandmarks[0],w,h);
        const stabilized=g.map((v,i)=>{const a=smooth[i];if(!v||!a||distance(v,a)>v.r*1.1)return v;return {...v,x:a.x*.32+v.x*.68,y:a.y*.32+v.y*.68,r:a.r*.36+v.r*.64};});
        smooth=stabilized;
        paint(ctx,stabilized,texture,v.color,.70);
        const message=g.some(Boolean)?'رنگ لنز روی تصویر زنده‌ست.':'چشم‌ها رو روبه‌روی دوربین و در نور قرار بده.';
        if(status.textContent!==message)note(message);
        canvas.dataset.tracked=String(g.some(Boolean));
      } catch(_) {
        stopCamera();show(placeholder);note('رهگیری دوربین متوقف شد. می‌تونی حالت عکس رو امتحان کنی.','error');
      }
    }
    start.addEventListener('click',async()=>{
      if(!window.isSecureContext||!navigator.mediaDevices?.getUserMedia){
        note('مرورگر اجازهٔ دوربین نمی‌ده. سایت را مستقیم در localhost یا با HTTPS باز کن.','error');return;
      }
      const id=++ticket;
      start.disabled=true;note('در حال راه‌اندازی دوربین و رهگیری چشم…');
      try{
        const camera=await navigator.mediaDevices.getUserMedia({video:{facingMode:'user',width:{ideal:640},height:{ideal:480}},audio:false});
        if(ticket!==id||!d.open){camera.getTracks().forEach(t=>t.stop());return;}
        stream=camera;
        video.hidden=false;video.srcObject=camera;
        engine=await faceEngine();
        if(ticket!==id||!d.open)return;
        await engine.setOptions({runningMode:'VIDEO'});
        if(ticket!==id||!d.open)return;
        await video.play();
        if(ticket!==id||!d.open)return;
        for(const track of camera.getVideoTracks())track.addEventListener('ended',()=>{if(stream===camera){stopCamera();show(placeholder);note('دسترسی به دوربین قطع شد.');}},{once:true});
        canvas.classList.add('is-mirrored');show(canvas);start.hidden=true;stop.hidden=false;frame=requestAnimationFrame(tick);
      }catch(error){
        if(ticket!==id)return;
        stopCamera();show(placeholder);
        note(error?.name==='NotAllowedError'?'دسترسی دوربین داده نشد. می‌تونی از حالت عکس استفاده کنی.':'دوربین یا رهگیری چشم در دسترس نیست. حالت عکس رو امتحان کن.','error');
      }
    });
    stop.addEventListener('click',()=>{stopCamera();show(placeholder);note('دوربین خاموشه.');});
    function setMode(next) {
      if (mode===next) return;
      stopCamera();
      mode=next;
      for(const button of d.querySelectorAll('[data-mode]'))button.setAttribute('aria-pressed',String(button.dataset.mode===next));
      $(d,'[data-live]').hidden=next!=='live';$(d,'[data-photo]').hidden=next!=='photo';
      canvas.classList.remove('is-mirrored');
      if(next==='live'){show(placeholder);note('برای پرو زنده، دوربین رو روشن کن.');}
      else {
        show(edited?result:placeholder);
        if(edited){result.src=edited;compare.hidden=false;compare.setAttribute('aria-pressed','false');compare.textContent='نمایش عکس اصلی';}
        note(photoMode==='gapgpt'?'پرو با GapGPT فقط یک بار در این فروشگاه قابل اجراست.':photoMode==='limit'?'سهمیهٔ GapGPT تمام شده. پیش‌نمایش محلی همچنان فعاله.':'پیش‌نمایش آزمایشی روی دستگاهت و بدون مصرف اعتبار انجام می‌شه.');
      }
    }
    for(const button of d.querySelectorAll('[data-mode]'))button.addEventListener('click',()=>setMode(button.dataset.mode));
    async function selectPhoto(source) {
      const current=++ticket;busy=true;updateGenerate();
      try{
        const img=await source;
        if(current!==ticket)return;
        if(img.naturalWidth<96||img.naturalHeight<96||img.naturalWidth*img.naturalHeight>24e6)throw new Error('عکس باید واضح و بین ۹۶ پیکسل و ۲۴ مگاپیکسل باشه.');
        photo=img;edited='';original='';compare.hidden=true;result.src=img.src;show(result);
        note('عکس آماده‌ست. برای دیدن نتیجه، پیش‌نمایش رو بساز.');
      }catch(error){if(current===ticket)note(error.message,'error');}
      finally{busy=false;updateGenerate();}
    }
    file.addEventListener('change',()=>{
      const f=file.files[0];if(!f)return;
      if(!f.type.startsWith('image/')||f.size>12e6){note('یک عکس با حجم کمتر از ۱۲ مگابایت انتخاب کن.','error');return;}
      selectPhoto(imageForFile(f));
    });
    $(d,'[data-sample]').addEventListener('click',()=>selectPhoto(imageFrom(sampleURL)));
    consent.addEventListener('change',updateGenerate);
    compare.addEventListener('click',()=>{
      const previous=compare.getAttribute('aria-pressed')==='true';
      compare.setAttribute('aria-pressed',String(!previous));
      compare.textContent=previous?'نمایش عکس اصلی':'نمایش نتیجه';
      result.src=previous?edited:original;
    });
    generate.addEventListener('click',async()=>{
      if(generate.disabled||mode!=='photo')return;
      busy=true;updateGenerate();
      const id=++ticket,source=photo;
      note(photoMode==='gapgpt'?'در حال بررسی عکس قبل از ارسال…':'در حال ساخت پیش‌نمایش آزمایشی…');
      try {
        const model=await faceEngine();
        if(ticket!==id||!d.open)return;
        await model.setOptions({runningMode:'IMAGE'});
        if(ticket!==id||!d.open)return;
        const scaled=document.createElement('canvas'),out=document.createElement('canvas');
        [scaled.width,scaled.height]=sizeFor(source.naturalWidth,source.naturalHeight,Math.min(768,Math.max(source.naturalWidth,source.naturalHeight)));
        scaled.getContext('2d').drawImage(source,0,0,scaled.width,scaled.height);
        const marks=model.detect(scaled).faceLandmarks[0];
        [out.width,out.height]=sizeFor(source.naturalWidth,source.naturalHeight,480);
        const geos=geometries(marks,out.width,out.height);
        if(!geos.every(Boolean))throw new Error('هر دو چشم پیدا نشدن. یک عکس واضح از روبه‌رو، با چشم‌های باز انتخاب کن.');
        const g=out.getContext('2d');
        g.drawImage(source,0,0,out.width,out.height);original=out.toDataURL('image/jpeg',.87);
        if(photoMode==='gapgpt'){
          const upload=await new Promise(resolve=>scaled.toBlob(resolve,'image/jpeg',.78));
          if(ticket!==id||!d.open)return;
          if(!upload)throw new Error('آماده‌سازی عکس انجام نشد.');
          note('در حال ساخت با GapGPT. درخواست دوباره ارسال نمی‌شه.');
          const res=await fetch('/api/try-it-on/photo/'+encodeURIComponent(p.slug)+'/'+encodeURIComponent(v.id),{
            method:'POST',headers:{'Content-Type':'image/jpeg','X-Try-On-Consent':'yes'},body:upload,signal:life.signal
          });
          const body=await res.json();
          if(!res.ok){
            if(res.status===409||res.status===502){photoMode='limit';$(d,'[data-consent-row]').hidden=true;}
            throw new Error(body.error||'ساخت تصویر ممکن نبود.');
          }
          if(ticket!==id||!d.open)return;
          edited=body.image;
          if(!/^data:image\/jpeg;base64,[A-Za-z0-9+/=]+$/.test(edited))throw new Error('فایل خروجی نامعتبره.');
          photoMode='limit';$(d,'[data-consent-row]').hidden=true;
          note('نتیجهٔ GapGPT · ضلع بلند ۴۸۰ پیکسل');
        }else{
          paint(g,geos,texture,v.color,.77);
          edited=out.toDataURL('image/jpeg',.88);
          note('پیش‌نمایش آزمایشی محلی · ضلع بلند ۴۸۰ پیکسل · بدون هزینه');
        }
        result.src=edited;show(result);compare.hidden=false;compare.setAttribute('aria-pressed','false');compare.textContent='نمایش عکس اصلی';
      }catch(error){if(ticket===id&&error.name!=='AbortError')note(error.message==='Failed to fetch'?'ارتباط برقرار نشد. درخواست خودکار تکرار نمی‌شه.':error.message,'error');}
      finally{busy=false;updateGenerate();}
    });
    fetch('/api/try-it-on/photo',{signal:life.signal}).then(response=>{if(!response.ok)throw Error();return response.json();}).then(info=>{
      photoMode=info.mode;
      $(d,'[data-consent-row]').hidden=photoMode!=='gapgpt';
      if(mode==='photo'&&!photo)note(photoMode==='gapgpt'?'GapGPT آماده‌ست. برای این فروشگاه فقط یک درخواست واقعی داریم.':photoMode==='limit'?'سهمیهٔ GapGPT تمام شده. پیش‌نمایش محلی فعاله.':'پیش‌نمایش آزمایشی روی دستگاهت و بدون مصرف اعتبار انجام می‌شه.');
      updateGenerate();
    }).catch(error=>{if(error.name==='AbortError')return;photoMode='mock';updateGenerate();});
    $(d,'[data-close]').addEventListener('click',()=>d.close());
    $(d,'[data-other]').addEventListener('click',()=>d.close());
    const pauseOnHide=()=>{if(document.hidden&&(stream||start.disabled)){stopCamera();show(placeholder);note('برای ادامه دوباره دوربین رو روشن کن.');}};
    const cleanup=()=>{stopCamera();life.abort();document.removeEventListener('visibilitychange',pauseOnHide);window.removeEventListener('pagehide',cleanup);d.remove();if(activeDialog===d)activeDialog=null;trigger.focus({preventScroll:true});};
    document.addEventListener('visibilitychange',pauseOnHide);
    window.addEventListener('pagehide',cleanup,{once:true});
    d.addEventListener('close',cleanup,{once:true});
    d.showModal();setMode(initial);
  }

  async function home({state,queryCatalog,card,bindCards,homeCatalog}) {
    const enabled=state.settings.modules?.['try-it-on'];
    const app=document.querySelector('#app');
    const result=homeCatalog?.newest||await queryCatalog({sort:'newest',limit:8});
    const products=result.products||[];
    const first=products.find(item=>item.slug==='lenz-olive')||products[0];
    const target=first?'/products/'+encodeURIComponent(first.slug):'/shop';
    app.innerHTML=`<div class="lz-home container">
      <section class="lz-hero">
        <div class="lz-hero-copy">
          <span class="lz-kicker" dir="ltr"><i></i> LENZ STUDIO / THE IRIS EDIT</span>
          <h1>رنگی که به<br><em>چشم میاد.</em></h1>
          <p>لنز رنگی رو روی چشم خودت ببین. دو راه برای پرو و یک کالکشن از رنگ‌هایی که زیر نور جان می‌گیرن.</p>
          <div class="lz-hero-actions">${enabled?`<a class="lz-btn lz-filled" href="${target}?try=live">پرو روی چشم من <span aria-hidden="true">↖</span></a>`:''}<a class="lz-btn lz-line" href="/shop">دیدن رنگ‌ها</a></div>
          <div class="lz-hero-index" dir="ltr"><span>01</span> <b></b> <span>06</span></div>
        </div>
        <div class="lz-hero-art"><img src="${base}hero.jpg" alt="نمای نزدیک چشم با لنز زیتونی" fetchpriority="high"><span class="lz-film-mark lz-film-top" aria-hidden="true"></span><span class="lz-film-mark lz-film-bottom" aria-hidden="true"></span><div class="lz-hero-tag"><span dir="ltr">01 / MIST OLIVE</span><strong>زیتونی مه‌آلود</strong></div></div>
      </section>
      ${enabled?`<div class="lz-mode-bar"><div><strong>پرو مجازی</strong><small>پیش از انتخاب، روی چشم خودت ببین.</small></div><a href="${target}?try=live"><i>◉</i> دوربین زنده <span>←</span></a><a href="${target}?try=photo"><i>▧</i> پرو با عکس <span>←</span></a></div>`:''}
      <section class="lz-collection"><header><div><span class="lz-kicker" dir="ltr"><i></i> THE SHADE LIBRARY</span><h2>کتابخانهٔ رنگ‌ها</h2><p>شش رنگ آزمایشی، از تناژ گرم تا سرد.</p></div><a href="/shop">همهٔ لنزها ←</a></header>
        <div class="product-grid lz-grid">${products.slice(0,6).map(card).join('')}</div>
      </section>
      <section class="lz-note"><span class="lz-kicker" dir="ltr">A CLOSER LOOK</span><h2>یک رنگ، روی هر چشم کمی متفاوت.</h2><p>در نور یکنواخت دو رنگ رو روی چشم خودت مقایسه کن. این نسخه فقط برای تست طراحی شده و محصولی ارسال نمی‌شه.</p><a href="/pages/shopping-guide">راهنمای انتخاب ←</a></section>
    </div>`;
    bindCards();
  }

  window.StoreLenz={home,bind};
})();
