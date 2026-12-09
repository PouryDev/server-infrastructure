#!/usr/bin/env python3
"""Opt-in API QA for a disposable, explicitly seeded .localhost demo.

Runs against nginx, creates labeled customers/orders, and restores temporary
branding/modules/collections. Never runs a live gateway payment or synthesizes
provider verification. Set STOREFRONT_SMOKE_ZIBAL_REQUEST=1 to exercise only the
real Zibal sandbox request and reject an unbound callback; it leaves an unpaid
sandbox order reserved until its normal expiry.
"""
import copy
import datetime
import http.cookiejar
import json
import os
import pathlib
import re
import shlex
import sys
import time
import urllib.error
import urllib.parse
import urllib.request
import uuid

ROOT = pathlib.Path(__file__).resolve().parents[1]
HOST = os.environ.get('STOREFRONT_SMOKE_HOST', 'bmidemo.localhost')
ORIGIN = 'http://' + HOST
REPORT = {'host': HOST, 'startedAt': datetime.datetime.now(datetime.timezone.utc).isoformat(),
          'status': 'running', 'checks': [], 'zibal': {'state': 'not_requested'}}


def require(condition, message):
    if not condition:
        raise AssertionError(message)


def passed(name):
    REPORT['checks'].append(name)
    print(json.dumps({'check': name, 'status': 'passed'}, ensure_ascii=False), flush=True)


def safe_env(path, keys):
    values = {}
    if path.is_file():
        for line in path.read_text().splitlines():
            line = line.strip()
            if not line or line.startswith('#') or '=' not in line:
                continue
            key, raw = line.removeprefix('export ').split('=', 1)
            if key.strip() in keys:
                parts = shlex.split(raw, comments=True)
                values[key.strip()] = parts[0] if len(parts) == 1 else raw
    return values


def identities():
    apps = os.environ.get('APPS_DIR') or safe_env(ROOT / '.env', {'APPS_DIR'}).get('APPS_DIR', '/srv/apps')
    private = pathlib.Path(os.environ.get('STOREFRONT_SMOKE_INSTANCE_ENV', str(pathlib.Path(apps) / HOST.split('.')[0] / 'storefront.env')))
    values = safe_env(private, {'STORE_DEMO', 'STORE_DEMO_CATALOG', 'STORE_ORIGIN', 'STORE_OWNER_PHONE', 'STORE_ADMIN_PHONE', 'STORE_OWNER_PASSWORD', 'STORE_ADMIN_PASSWORD'})
    if values:
        require(values.get('STORE_DEMO') == 'true', 'Instance environment does not identify a demo')
        require(values.get('STORE_ORIGIN') == ORIGIN, 'Instance origin does not match requested host')
        require(values.get('STORE_DEMO_CATALOG') == 'banimode', 'Instance is not the Banimode fixture')
    seller = os.environ.get('STOREFRONT_SMOKE_OWNER_PHONE') or values.get('STORE_OWNER_PHONE')
    admin = os.environ.get('STOREFRONT_SMOKE_ADMIN_PHONE') or values.get('STORE_ADMIN_PHONE')
    require(seller and admin and seller != admin, 'Provide the named demo instance environment or owner/admin phone overrides')
    require(all(re.fullmatch(r'\+989[0-9]{9}', x) for x in (seller, admin)), 'Demo identities are invalid')
    return seller, admin, values.get('STORE_OWNER_PASSWORD', ''), values.get('STORE_ADMIN_PASSWORD', '')


class Client:
    def __init__(self):
        self.csrf = ''
        self.http = urllib.request.build_opener(urllib.request.ProxyHandler({}), urllib.request.HTTPCookieProcessor(http.cookiejar.CookieJar()))

    def request(self, path, data=None, method=None, csrf=True, headers=None):
        # Pace requests under the shared edge's 30 requests/second budget.
        time.sleep(0.05)
        h = {'Host': HOST, 'Origin': ORIGIN, 'Content-Type': 'application/json'}
        if self.csrf and csrf:
            h['X-CSRF-Token'] = self.csrf
        if headers:
            h.update(headers)
        body = None if data is None else json.dumps(data, ensure_ascii=False).encode()
        req = urllib.request.Request('http://127.0.0.1' + path, data=body, headers=h, method=method)
        try:
            response = self.http.open(req, timeout=45)
        except urllib.error.HTTPError as error:
            response = error
        with response:
            raw = response.read()
            kind = response.headers.get('Content-Type', '')
            result = json.loads(raw) if raw and 'application/json' in kind else raw.decode('utf-8', errors='replace')
            return response.status, result

    def expect(self, status, path, data=None, method=None, **kwargs):
        actual, out = self.request(path, data, method, **kwargs)
        require(actual == status, f'{method or ("POST" if data is not None else "GET")} {path}: expected {status}, received {actual}')
        return out

    def login(self, phone, role, password=''):
        session = self.expect(200, '/api/session')
        require(session.get('demo') is True, 'Refusing non-demo authentication or payment')
        code = ''
        if not password:
            otp = self.expect(200, '/api/auth/otp', {'phone': phone})
            require(bool(otp.get('demoCode')), 'Demo OTP unavailable; refusing live authentication')
            code = otp['demoCode']
        session = self.expect(200, '/api/auth/login', {'phone': phone, 'code': code, 'password': password})
        require(session['user']['role'] == role, 'Unexpected test identity role')
        self.csrf = session['csrf']


def random_phone():
    return '+989' + str(100000000 + uuid.uuid4().int % 899999999)


def assert_no_credentials(settings):
    require(all(not g.get('credential') for g in settings.get('gateways') or []), 'A public response exposed payment credentials')
    require(not settings.get('torob', {}).get('webhookToken'), 'A public response exposed a Torob token')
    require(not settings.get('snappshop', {}).get('token'), 'A public response exposed a marketplace token')


def stock(client, slug, variant_id):
    product = client.expect(200, '/api/products/' + slug)
    return next(v['stock'] for v in product['variants'] if v['id'] == variant_id)


def main():
    require(bool(re.fullmatch(r'[a-z][a-z0-9-]*\.localhost', HOST)), 'A named .localhost demo is required')
    owner_phone, admin_phone, owner_password, admin_password = identities()
    guest, customer, other, seller, admin = [Client() for _ in range(5)]
    require(guest.expect(200, '/api/session').get('demo') is True, 'Refusing non-demo target')
    public = guest.expect(200, '/api/storefront')
    assert_no_credentials(public['settings'])
    products = guest.expect(200, '/api/products')
    fixture = [p for p in products if p['id'].startswith('bm-')]
    require(len(fixture) >= 25, 'Banimode fixture missing')
    require(any(c['collection']['slug'] == 'amazing' for c in public.get('collections') or []), 'Expected reference collection unavailable')
    for path in ('/', '/shop', '/cart', '/checkout', '/account', '/seller', '/admin', '/brands', '/collections/amazing'):
        html = guest.expect(200, path)
        require(isinstance(html, str) and '<html' in html, 'Expected an HTML frontend response')
    for path in ('/assets/images/hero-1.jpg', '/assets/images/yekanbakh-regular.woff2'):
        guest.expect(200, path)
    passed('seeded public catalog, local artwork, font, and frontend routes')

    phone = random_phone()
    customer.login(phone, 'customer')
    other.login(random_phone(), 'customer')
    seller.login(owner_phone, 'seller', owner_password)
    admin.login(admin_phone, 'admin', admin_password)
    customer.expect(403, '/api/account/profile', {'name': 'آزمایش بدون CSRF'}, csrf=False)
    for actor in (customer, seller):
        actor.expect(403, '/api/admin/settings')
        actor.expect(403, '/api/admin/integrations')
        actor.expect(403, '/api/admin/settings', {})
    customer.expect(403, '/api/seller/products')
    seller_settings = seller.expect(200, '/api/seller/settings')
    assert_no_credentials(seller_settings)
    require(not seller_settings.get('gateways'), 'Technical gateway configuration was visible to seller')
    require(not seller_settings.get('gapchiUrl') and not seller_settings.get('gapchiChannel'), 'Gapchi configuration was visible to seller')
    attempted_config = copy.deepcopy(seller_settings)
    attempted_config['modules'] = {key: False for key in seller_settings['modules']}
    attempted_config['gapchiUrl'] = 'https://example.com'
    attempted_config['gapchiChannel'] = 'unauthorized-qa-channel'
    seller.expect(200, '/api/seller/settings', attempted_config)
    after_attempt = admin.expect(200, '/api/admin/settings')
    require(after_attempt['modules'] == public['settings']['modules'], 'Seller altered administrator-only module configuration')
    require(after_attempt['gapchiChannel'] != 'unauthorized-qa-channel', 'Seller altered administrator-only Gapchi configuration')
    passed('demo OTP authentication, CSRF, customer/seller/admin authorization and secret masking')

    address = {'name': 'خریدار آزمایش بانی‌مد', 'phone': phone, 'province': 'تهران', 'city': 'تهران',
               'street': 'نشانی آزمایشی تست بانی‌مد، خیابان نمونه، پلاک ۱، واحد ۲', 'postal': '1234567890'}
    saved = customer.expect(200, '/api/account/addresses', {'label': 'نشانی تست خودکار', 'default': True, 'address': address})
    require(any(a['id'] == saved['id'] for a in customer.expect(200, '/api/account/addresses')), 'Saved address was not listed')
    require(not any(a['id'] == saved['id'] for a in other.expect(200, '/api/account/addresses')), 'Address crossed customer ownership')
    customer.expect(200, '/api/account/profile', {'name': 'خریدار آزمایش بانی‌مد'})
    passed('customer profile and saved-address persistence with ownership separation')

    wishlist_ids = [p['id'] for p in fixture[:2]]
    require(customer.expect(200, '/api/account/wishlist') == [], 'New customer wishlist was not empty')
    require(customer.expect(200, '/api/account/wishlist', {'productIds': wishlist_ids + wishlist_ids}) == wishlist_ids, 'Wishlist replacement/deduplication failed')
    require(other.expect(200, '/api/account/wishlist') == [], 'Wishlist crossed customer ownership')
    customer.expect(400, '/api/account/wishlist', {'productIds': ['unknown-smoke-product']})
    customer.expect(400, '/api/account/wishlist', {'productIds': wishlist_ids, 'userId': 'another-user'})
    require(customer.expect(200, '/api/account/wishlist') == wishlist_ids, 'Invalid replacement changed persisted wishlist')
    device_password = 'Bani-QA-' + uuid.uuid4().hex
    customer.expect(200, '/api/auth/password', {'password': device_password})
    second_device = Client()
    second_device.login(phone, 'customer', device_password)
    require(second_device.expect(200, '/api/account/wishlist') == wishlist_ids, 'Wishlist unavailable in a separate signed-in session')
    second_device.expect(200, '/api/account/wishlist', {'productIds': wishlist_ids[:1]})
    require(customer.expect(200, '/api/account/wishlist') == wishlist_ids[:1], 'Second-device wishlist change did not persist')
    customer.expect(200, '/api/account/wishlist', {'productIds': []})
    passed('wishlist persists across signed-in sessions with ownership, validation, deduplication and clear')

    product = next(p for p in fixture if p['id'] == 'bm-510065')
    variant = next(v for v in product['variants'] if v['stock'] > 0)
    before = variant['stock']
    line = {'productId': product['id'], 'variantId': variant['id'], 'quantity': 1, 'attachments': []}
    quote = customer.expect(200, '/api/quote', {'lines': [line], 'code': 'BANI10'})
    expected_discount = min(variant['price'] // 10, 2_000_000)
    require(quote['subtotal'] == variant['price'] and quote['discount'] == expected_discount, 'Authoritative price/discount mismatch')
    require(quote['total'] == quote['subtotal'] + quote['shipping'] - quote['discount'], 'Quote arithmetic mismatch')
    require(any(g['id'] == 'demo' for g in quote['gateways']), 'Demo gateway unavailable')
    require(any(g['id'] == 'zibal' and g.get('sandbox') for g in quote['gateways']), 'Zibal sandbox unavailable')
    checkout = {'lines': [line], 'code': 'BANI10', 'gateway': 'demo', 'key': str(uuid.uuid4()), 'address': address,
                'customerNote': 'سفارش تست خودکار بانی‌مد؛ پرداخت، ارسال و خرید واقعی انجام نشده است.'}
    out = customer.expect(201, '/api/checkout', checkout)
    order = out['order']
    REPORT['order'] = order['id']
    require(order['gateway'] == 'demo' and order['quote']['total'] == quote['total'], 'Order snapshot differs from quote')
    replay = customer.expect(201, '/api/checkout', checkout)
    require(replay['order']['id'] == order['id'], 'Checkout replay created a duplicate order')
    require(stock(customer, product['slug'], variant['id']) == before - 1, 'Reservation moved stock more than once')
    other.expect(404, '/api/orders/' + order['id'])
    other.expect(404, '/api/payment/demo/' + order['id'], {})
    customer.expect(200, '/api/payment/demo/' + order['id'], {})
    customer.expect(200, '/api/payment/demo/' + order['id'], {})
    paid = customer.expect(200, '/api/orders/' + order['id'])
    require(paid['paymentStatus'] == 'paid', 'Demo payment did not settle')
    require(stock(customer, product['slug'], variant['id']) == before - 1, 'Verification replay moved stock')
    customer.expect(400, '/api/quote', {'lines': [line], 'code': 'BANI10'})
    passed('BANI10 eligibility, authoritative quote, checkout idempotency, order ownership, payment replay and exact stock reservation')

    seller.expect(200, '/api/seller/orders/' + order['id'] + '/shipment', {'carrier': 'پیک آزمایشی', 'trackingCode': 'BANI-QA-' + order['id'][:8], 'note': 'رهگیری نمونه؛ ارسال واقعی انجام نشده است.'})
    seller.expect(200, '/api/seller/orders/' + order['id'], {'status': 'completed'})
    require(customer.expect(200, '/api/orders/' + order['id'])['status'] == 'completed', 'Seller fulfillment not reflected to customer')
    customer.expect(201, '/api/reviews', {'productId': product['id'], 'rating': 5, 'title': 'آزمون خرید تأییدشده بانی‌مد', 'body': 'نظر آزمایشی برای بررسی چرخه مدیریت سفارش و بازخورد خریدار.'})
    reviews = seller.expect(200, '/api/seller/reviews')
    review = next(r for r in reviews if r.get('title') == 'آزمون خرید تأییدشده بانی‌مد' and r.get('status') == 'pending' and r.get('productId') == product['id'])
    seller.expect(200, '/api/seller/reviews/' + review['id'], {'status': 'published'})
    customer.expect(201, '/api/customer/returns', {'orderId': order['id'], 'reason': 'درخواست آزمایشی بررسی گردش کار مرجوعی، بدون جابه‌جایی کالا یا بازپرداخت بانکی.'})
    for state in ('approved', 'received', 'closed'):
        seller.expect(200, '/api/seller/returns/' + order['id'], {'status': state, 'note': 'رسیدگی آزمایشی بدون بازپرداخت بانکی.'})
    require(stock(customer, product['slug'], variant['id']) == before - 1, 'Return workflow silently restocked goods')
    seller.expect(200, '/api/seller/analytics?days=30')
    csv = seller.expect(200, '/api/seller/analytics.csv?days=30')
    require('شاخص' in csv, 'Analytics CSV missing Persian headings')
    passed('seller fulfillment, verified-purchase review moderation, return workflow and analytics export')

    original_modules = None
    original_branding = None
    temporary_collection = None
    try:
        original_branding = seller.expect(200, '/api/seller/branding')
        changed = copy.deepcopy(original_branding)
        changed['name'] = 'بانی‌مد — آزمون برندینگ'
        changed['theme'] = {'primary': '#14805e', 'accent': '#e65146'}
        seller.expect(200, '/api/seller/branding', changed)
        branded = guest.expect(200, '/api/storefront')['settings']
        require(branded['name'] == changed['name'] and branded['theme'] == changed['theme'], 'Branding did not reach public settings')
        seller.expect(409, '/api/seller/branding', changed)
        passed('seller branding persists and stale revision is rejected')

        collections = seller.expect(200, '/api/seller/collections')
        slug = 'qa-' + uuid.uuid4().hex[:12]
        c = {'id': '', 'slug': slug, 'name': 'کالکشن آزمایشی خودکار', 'description': 'کالکشن موقت تست که در پایان پاک می‌شود.',
             'image': product['image'], 'productIds': [product['id']], 'active': True, 'position': 99}
        created = seller.expect(200, '/api/seller/collections', {'revision': collections['revision'], 'collection': c})
        temporary_collection = created['collection']['id']
        detail = guest.expect(200, '/api/collections/' + slug)
        require([p['id'] for p in detail['products']] == [product['id']], 'Collection did not resolve selected product')
        c = created['collection']
        c['name'] += ' — ویرایش شده'
        updated = seller.expect(200, '/api/seller/collections', {'revision': created['revision'], 'collection': c})
        require(guest.expect(200, '/api/collections/' + slug)['collection']['name'] == c['name'], 'Collection edit was not public')
        seller.expect(409, '/api/seller/collections', {'revision': created['revision'], 'collection': c})
        seller.expect(200, '/api/seller/collections/' + temporary_collection, {'revision': updated['revision']}, method='DELETE')
        temporary_collection = None
        guest.expect(404, '/api/collections/' + slug)
        passed('seller collection create, update, public product resolution, revision conflict and delete')

        settings = admin.expect(200, '/api/admin/settings')
        original_modules = copy.deepcopy(settings['modules'])
        settings['modules'] = {name: False for name in original_modules}
        admin.expect(200, '/api/admin/settings', settings)
        empty = guest.expect(200, '/api/storefront')
        require(not any(empty['settings']['modules'].values()) and not empty.get('collections'), 'Disabled modules leaked into public composition')
        require(guest.expect(200, '/api/collections') == [], 'Disabled collections were exposed')
        seller.expect(403, '/api/seller/collections')
        customer.expect(403, '/api/account/wishlist')
        customer.expect(403, '/api/account/wishlist', {'productIds': []})
        guest.expect(404, '/api/events', {'kind': 'page_view', 'session': 'bani-qa'})
        require(customer.expect(200, '/api/quote', {'lines': [line], 'code': ''})['discount'] == 0, 'Disabled discount module affected quote')
        require('<html' in guest.expect(200, '/'), 'Core storefront did not serve with every optional module disabled')
        require('<html' in guest.expect(200, '/products/' + product['slug'], headers={'Accept': 'text/html'}), 'Product page did not serve without optional modules')
        passed('all optional modules disabled: clean public data, core pages and quote remain available')
    finally:
        if original_modules is not None:
            latest = admin.expect(200, '/api/admin/settings')
            latest['modules'] = original_modules
            admin.expect(200, '/api/admin/settings', latest)
        if temporary_collection is not None:
            latest = seller.expect(200, '/api/seller/collections')
            seller.expect(200, '/api/seller/collections/' + temporary_collection, {'revision': latest['revision']}, method='DELETE')
        if original_branding is not None:
            latest = seller.expect(200, '/api/seller/branding')
            original_branding['revision'] = latest['revision']
            seller.expect(200, '/api/seller/branding', original_branding)
    passed('temporary modules, collection and branding restored')

    integrations = admin.expect(200, '/api/admin/integrations')
    by_id = {i['id']: i for i in integrations}
    require({'zibal', 'snappay', 'digipay', 'azkivam', 'torob', 'snappshop', 'gapchi'} <= by_id.keys(), 'Required integration capability missing')
    require(by_id['zibal']['state'] == 'sandbox', 'Zibal capability does not report sandbox')
    require(by_id['snappshop']['state'] in ('catalog_ready', 'export_enabled'), 'SnappShop state incorrectly claims a full official sync')
    guest.expect(401, '/torob_api/v3/products', {'page': 1, 'sort': 'date_added_desc'})
    guest.expect(401, '/api/integrations/snappshop/catalog')
    customer.expect(401, '/api/integrations/snappshop/catalog', headers={'Authorization': 'Bearer invalid-test-token'})
    assert_no_credentials(admin.expect(200, '/api/admin/settings'))
    passed('Torob, SnappShop, Gapchi and installment capabilities with protected feeds and masked admin reads')

    if os.environ.get('STOREFRONT_SMOKE_ZIBAL_REQUEST') == '1':
        request = copy.deepcopy(checkout)
        request.update(code='', gateway='zibal', key=str(uuid.uuid4()), customerNote='درخواست واقعی سندباکس زیبال برای تست؛ پرداخت تکمیل نشده است.')
        status, out = customer.request('/api/checkout', request)
        REPORT['zibal'] = {'state': 'request_failed', 'httpStatus': status, 'paymentCompleted': False}
        require(status == 201, 'Zibal sandbox request failed; see report HTTP status and instance logs')
        z_order = out['order']
        target = urllib.parse.urlparse(out['redirect'])
        require(z_order['gateway'] == 'zibal' and bool(z_order['authority']), 'Zibal authority was not returned by provider')
        require(target.scheme == 'https' and target.hostname == 'gateway.zibal.ir' and target.path.startswith('/start/'), 'Unexpected Zibal destination')
        customer.expect(400, '/payment/callback/' + z_order['id'] + '?trackId=unbound-test-authority&success=1')
        require(customer.expect(200, '/api/orders/' + z_order['id'])['paymentStatus'] != 'paid', 'Unbound callback marked order paid')
        REPORT['zibal'] = {'state': 'request_passed', 'httpStatus': status, 'order': z_order['id'], 'paymentCompleted': False,
                           'verification': 'not attempted; sandbox payment requires browser completion'}
        passed('real Zibal sandbox request, provider redirect and unbound callback rejection')
    customer.expect(200, '/api/account/addresses/' + saved['id'], method='DELETE')
    REPORT['status'] = 'passed'


if __name__ == '__main__':
    try:
        main()
    except Exception as error:
        REPORT['status'] = 'failed'
        REPORT['error'] = str(error)
    REPORT['finishedAt'] = datetime.datetime.now(datetime.timezone.utc).isoformat()
    output = os.environ.get('STOREFRONT_SMOKE_REPORT')
    if output:
        pathlib.Path(output).write_text(json.dumps(REPORT, ensure_ascii=False, indent=2) + '\n')
    print(json.dumps(REPORT, ensure_ascii=False, indent=2))
    sys.exit(0 if REPORT['status'] == 'passed' else 1)
