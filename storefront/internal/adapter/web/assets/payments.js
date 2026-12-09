(() => {
  'use strict';
  const logos={zibal:'zibal.svg',zarinpal:'zarinpal.png',snappay:'snappay.svg',digipay:'digipay.svg',azkivam:'azkivam.svg',torobpay:'torobpay.png',tara:'tara.svg'};
  const logo=id=>Object.hasOwn(logos,id)?`<img class="gateway-logo" src="/assets/payments/${logos[id]}" alt="" aria-hidden="true" width="64" height="36" decoding="async">`:'<svg class="gateway-generic-icon" viewBox="0 0 24 24" aria-hidden="true" fill="none" stroke="currentColor" stroke-width="1.7"><rect x="2" y="5" width="20" height="14" rx="3"/><path d="M2 10h20M6 15h4"/></svg>';
  window.StorePayments={logo};
})();
