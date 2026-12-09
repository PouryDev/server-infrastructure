# Payment provider images

All seven supported real payment providers use images bundled under
`internal/adapter/web/assets/payments/`. The checkout and administrator cards share
`assets/payments.js`. Unknown methods and the local demo use a generic card icon,
not the first letter of the provider name. Image boxes have a neutral white surface
so the original brand colors remain readable in the dark storefront.

The public official sites supplied the downloaded files:

- [Zibal](https://zibal.ir/_next/static/media/logo-zibal.a6e7a0b1.svg)
- [ZarinPal](https://www.zarinpal.com/icons/apple-touch-icon.png)
- [SnappPay](https://snapppay.ir/wp-content/uploads/2025/10/snapppay-logo.svg)
- [DigiPay](https://www.mydigipay.com/bck-assets/images/logos/logo.svg)
- [AzkiVam](https://azkivam.com/img/logo/azkivam-logo.svg)
- [TorobPay](https://torobpay.com/apple-touch-icon.png)
- [Tara](https://tara360.ir/wp-content/uploads/2023/08/Logo-Tara-2th-1.svg)

The files are kept as downloaded. `assets/payments/sources.json` records their
source URLs, capture date and SHA-256 digests. SVGs were checked for scripts,
foreign objects, event handlers and external references. Browsers load the bundled
copies from the store, without contacting the payment provider for its logo. This
change does not enable or configure any gateway and makes no payment requests.
