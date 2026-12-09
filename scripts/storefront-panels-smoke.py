#!/usr/bin/env python3
"""Real HTTP panel QA for the explicitly seeded bmidemo.localhost demo only.

No credential, CSRF token or raw private response is printed. Temporary managed
catalog records are removed where possible; the temporary product is archived
with its category and brand cleared. No original stock or payment is changed.
"""
import copy
import csv
import io
import re
import datetime
import importlib.util
import json
import pathlib
import sys
import time
import urllib.parse
import uuid

ROOT = pathlib.Path(__file__).resolve().parents[1]
REPORT_PATH = ROOT / 'storefront/docs/panel-qa-result.json'
spec = importlib.util.spec_from_file_location('panel_smoke_helpers', ROOT / 'scripts/storefront-banimode-smoke.py')
helpers = importlib.util.module_from_spec(spec)
spec.loader.exec_module(helpers)
require = helpers.require
REPORT = {'host': 'bmidemo.localhost', 'status': 'running', 'checks': [], 'cleanup': [],
          'startedAt': datetime.datetime.now(datetime.timezone.utc).isoformat(),
          'scope': 'Real HTTP through shared nginx; explicitly seeded local demo only; no payments',
          'notCovered': ['Visual and responsive layout: separate browser QA', 'Password submission: not performed in browser']}


class Client(helpers.Client):
    def request(self, *args, **kwargs):
        REPORT['httpRequests'] = REPORT.get('httpRequests', 0) + 1
        return super().request(*args, **kwargs)


def passed(name, **evidence):
    item = {'name': name, 'status': 'passed', **evidence}
    REPORT['checks'].append(item)
    print(json.dumps(item, ensure_ascii=False), flush=True)


def eventually(operation, predicate, message):
    deadline = time.monotonic() + 8
    while True:
        value = operation()
        if predicate(value):
            return value
        require(time.monotonic() < deadline, message)
        time.sleep(0.10)


def query(path, **parameters):
    return path + '?' + urllib.parse.urlencode(parameters)


def normalized(value):
    return ' '.join(value.replace('ي', 'ی').replace('ك', 'ک').replace('\u200c', ' ').split()).lower()


def category(seller, category_id):
    return next(c for c in seller.expect(200, '/api/seller/categories') if c['id'] == category_id)


def brand(seller, brand_id):
    return next(b for b in seller.expect(200, '/api/seller/brands') if b['id'] == brand_id)


def product(seller, product_id):
    return next(p for p in seller.expect(200, '/api/seller/products') if p['id'] == product_id)


def save_product(seller, product_id, **changes):
    updated = product(seller, product_id)
    updated.update(changes)
    for variant in updated['variants']:
        variant['stockChange'] = 0
    seller.expect(200, '/api/seller/products', updated)
    return updated


def collection_save(seller, item):
    revision = seller.expect(200, '/api/seller/collections')['revision']
    return seller.expect(200, '/api/seller/collections', {'revision': revision, 'collection': item})['collection']


def parse_date(value):
    return datetime.datetime.fromisoformat(re.sub(r'(\.[0-9]{6})[0-9]+', r'\1', value.replace('Z', '+00:00')))


def main():
    require(helpers.HOST == 'bmidemo.localhost', 'This smoke test only permits the named Banimode local demo')
    owner_phone, admin_phone, owner_password, admin_password = helpers.identities()
    guest, seller, admin, customer, other, sample = [Client() for _ in range(6)]
    require(guest.expect(200, '/api/session').get('demo') is True, 'Refusing a non-demo target')
    seller.login(owner_phone, 'seller', owner_password)
    admin.login(admin_phone, 'admin', admin_password)
    customer_phone = helpers.random_phone()
    customer.login(customer_phone, 'customer')
    other.login(helpers.random_phone(), 'customer')
    sample.login('+989120000103', 'customer')
    run = uuid.uuid4().hex[:10]
    created_categories, created_brands, created_collection, created_product, created_address = [], [], '', '', ''
    original_analytics = None
    try:
        for path in ('/api/seller/categories', '/api/seller/brands', '/api/seller/dashboard'):
            guest.expect(401, path)
            customer.expect(403, path)
        customer.expect(403, '/api/seller/categories', {})
        seller.expect(403, '/api/seller/categories', {}, csrf=False)
        empty = customer.expect(200, '/api/account/summary')
        require(empty['Total'] == 0 and empty['Pending'] == 0, 'A new customer received invented order statistics')
        require(customer.expect(200, '/api/account/orders')['orders'] == [], 'A new customer received another account history')
        customer.expect(200, '/api/account/profile', {'name': 'مشتری آزمون رابط کاربری'})
        require(customer.expect(200, '/api/session')['user']['name'] == 'مشتری آزمون رابط کاربری', 'Profile name did not persist')
        passed('authentication, CSRF, manager boundaries and useful empty account data')

        parent = seller.expect(200, '/api/seller/categories', {'name': 'دسته مادر آزمون ' + run, 'slug': 'qa-parent-' + run, 'active': True, 'position': 90, 'parentId': None, 'image': '', 'description': 'داده موقت آزمون رابط'})
        created_categories.append(parent['id'])
        child = seller.expect(200, '/api/seller/categories', {'name': 'دسته فرزند آزمون ' + run, 'slug': 'qa-child-' + run, 'active': True, 'position': 91, 'parentId': parent['id'], 'image': '', 'description': ''})
        created_categories.append(child['id'])
        maker = seller.expect(200, '/api/seller/brands', {'name': 'برند آزمون ' + run, 'slug': 'qa-brand-' + run, 'active': True, 'position': 90, 'logo': '', 'description': ''})
        created_brands.append(maker['id'])
        duplicate = copy.deepcopy(parent)
        duplicate.update(id='', slug='qa-duplicate-' + run, revision=0)
        seller.expect(409, '/api/seller/categories', duplicate)
        duplicate_brand = copy.deepcopy(maker)
        duplicate_brand.update(id='', slug='qa-duplicate-brand-' + run, revision=0)
        seller.expect(409, '/api/seller/brands', duplicate_brand)
        cycle = copy.deepcopy(parent)
        cycle['parentId'] = child['id']
        status, _ = seller.request('/api/seller/categories', cycle)
        require(status in (400, 409), 'A category cycle was accepted')
        parent = category(seller, parent['id'])
        stale = copy.deepcopy(parent)
        renamed = copy.deepcopy(parent)
        renamed['description'] = 'ویرایش آزمون'
        parent = seller.expect(200, '/api/seller/categories', renamed)
        seller.expect(409, '/api/seller/categories', stale)
        stale_brand = copy.deepcopy(maker)
        renamed = copy.deepcopy(maker)
        renamed['description'] = 'ویرایش برند آزمون'
        maker = seller.expect(200, '/api/seller/brands', renamed)
        seller.expect(409, '/api/seller/brands', stale_brand)
        passed('managed category hierarchy and brands: create, duplicate rejection, cycles and stale revisions')

        created_product = str(uuid.uuid4())
        product_slug = 'panel-qa-' + run
        fixture = {'id': created_product, 'slug': product_slug, 'name': 'محصول موقت آزمون پنل', 'description': 'کالای موقت برای تست مدیریت دسته‌بندی و برند؛ خرید و پرداخت واقعی ندارد.',
                   'categoryId': child['id'], 'category': 'نام جعلی که باید جایگزین شود', 'brandId': maker['id'], 'brand': 'برند جعلی', 'active': True,
                   'tags': ['آزمون پنل ' + run], 'image': '/assets/images/category-1.png', 'images': [], 'specs': {}, 'badge': '', 'attachments': [],
                   'variants': [{'id': str(uuid.uuid4()), 'name': 'مشکی / M', 'sku': 'PANEL-QA-' + run, 'size': 'M', 'color': '#222222', 'colorName': 'مشکی', 'image': '/assets/images/category-1.png', 'price': 100000, 'stock': 3}]}
        seller.expect(200, '/api/seller/products', fixture)
        public_product = guest.expect(200, '/api/products/' + product_slug)
        require(public_product['category'] == child['name'] and public_product.get('brand') == maker['name'], 'Product labels were not resolved from managed identities')
        require(parent['name'] in public_product.get('categoryPath', []), 'Product hierarchy breadcrumb was not persisted')
        require(category(seller, parent['id'])['productCount'] == 1 and category(seller, child['id'])['productCount'] == 1, 'Ancestor product counts did not include descendants')
        save_product(seller, created_product, brandId=None, brand='obsolete brand')
        no_brand = guest.expect(200, '/api/products/' + product_slug)
        require(no_brand.get('brandId') is None and not no_brand.get('brand'), 'An explicit null brand was replaced by a mandatory brand')
        save_product(seller, created_product, brandId=maker['id'])
        seller.expect(409, '/api/seller/brands/' + maker['id'], {'revision': brand(seller, maker['id'])['revision']}, method='DELETE')
        seller.expect(409, '/api/seller/categories/' + child['id'], {'revision': category(seller, child['id'])['revision']}, method='DELETE')
        passed('products use canonical managed labels, nullable brandId and safe in-use deletion')

        collection = collection_save(seller, {'id': '', 'slug': 'panel-qa-' + run, 'name': 'مجموعه موقت آزمون پنل', 'description': '', 'image': '', 'active': True, 'position': 90, 'mode': 'automatic', 'productIds': [], 'rule': {'categories': [parent['name']], 'tags': ['آزمون پنل ' + run], 'match': 'all'}})
        created_collection = collection['id']
        page = guest.expect(200, '/api/collections/' + collection['slug'])
        require(page['total'] == 1 and page['products'][0]['id'] == created_product, 'Parent category rule did not match an available descendant product')
        filtered = guest.expect(200, query('/api/catalog', category=parent['name'], limit=24))
        require(any(p['id'] == created_product for p in filtered['products']), 'Parent category filter omitted its descendant product')
        parent = category(seller, parent['id'])
        parent['name'] = 'دسته مادر ویرایش‌شده ' + run
        parent = seller.expect(200, '/api/seller/categories', parent)
        child = category(seller, child['id'])
        child['name'] = 'دسته فرزند ویرایش‌شده ' + run
        child = seller.expect(200, '/api/seller/categories', child)
        maker = brand(seller, maker['id'])
        maker['name'] = 'برند ویرایش‌شده ' + run
        maker = seller.expect(200, '/api/seller/brands', maker)
        public_product = guest.expect(200, '/api/products/' + product_slug)
        require(public_product['category'] == child['name'] and public_product.get('brand') == maker['name'] and parent['name'] in public_product.get('categoryPath', []), 'Taxonomy rename left stale product labels or paths')
        page = guest.expect(200, '/api/collections/' + collection['slug'])
        require(page['total'] == 1 and normalized(parent['name']) in page['collection']['rule']['categories'], 'Rename broke an existing automatic collection rule')
        taxonomy = eventually(lambda: guest.expect(200, '/api/catalog/taxonomy'), lambda t: any(c['id'] == child['id'] and c['name'] == child['name'] for c in t['categories']) and any(b['id'] == maker['id'] and b['name'] == maker['name'] for b in t['brands']), 'Public taxonomy cache did not refresh after rename')
        composition = eventually(lambda: guest.expect(200, '/api/storefront'), lambda c: c.get('taxonomy', {}).get('revision', 0) >= taxonomy['revision'] and any(item['id'] == child['id'] and item['name'] == child['name'] for item in c.get('taxonomy', {}).get('categories', [])), 'Storefront navigation composition did not refresh taxonomy')
        require(any(c['id'] == parent['id'] for c in composition['taxonomy']['categories']), 'Managed parent was missing from public composition')
        passed('ancestor filters, automatic rules, rename propagation and versioned public navigation cache')

        parent = category(seller, parent['id'])
        parent['active'] = False
        seller.expect(200, '/api/seller/categories', parent)
        maker = brand(seller, maker['id'])
        maker['active'] = False
        seller.expect(200, '/api/seller/brands', maker)
        eventually(lambda: guest.expect(200, '/api/catalog/taxonomy'), lambda t: not any(c['id'] in (parent['id'], child['id']) for c in t['categories']) and not any(b['id'] == maker['id'] for b in t['brands']), 'Archived category branches or brands remained in public navigation')
        still_published = guest.expect(200, '/api/products/' + product_slug)
        require(still_published['category'] == child['name'] and still_published.get('brand') == maker['name'], 'Archiving navigation silently unpublished an existing product')
        passed('archive hides the entire category branch and brand without corrupting product identities')

        for kind in ('products', 'orders'):
            first = seller.expect(200, f'/api/seller/{kind}/page?limit=1&page=1')
            second = seller.expect(200, f'/api/seller/{kind}/page?limit=1&page=2')
            require(first['page'] == 1 and first['limit'] == 1 and first['total'] > 1 and first['hasMore'] and len(first[kind]) == 1, 'Management pagination metadata is incorrect')
            require(second['page'] == 2 and len(second[kind]) == 1 and first[kind][0]['id'] != second[kind][0]['id'], 'Management next page repeated its first record')
        passed('bounded seller product and order pages expose useful totals and separate next-page records')
        orders = seller.expect(200, '/api/orders')
        for days in (7, 30, 90):
            dashboard = seller.expect(200, query('/api/seller/dashboard', days=days))
            require(dashboard['analyticsEnabled'] and dashboard['days'] == days and dashboard['timezone'] == 'Asia/Tehran', 'Dashboard period or module state is incorrect')
            require(len(dashboard['daily']) == days and len({d['date'] for d in dashboard['daily']}) == days, 'Dashboard omitted zero days or duplicated a bucket')
            require([d['date'] for d in dashboard['daily']] == sorted(d['date'] for d in dashboard['daily']), 'Daily chart buckets are not sorted')
            current = dashboard['current']
            if days == 30:
                csv_text = seller.expect(200, '/api/seller/analytics.csv?days=30')
                rows = list(csv.reader(io.StringIO(csv_text.lstrip('\ufeff'))))
                paid_row = next(row for row in rows if row[0] == 'فروش پرداخت‌شده')
                daily_rows = [row for row in rows if re.fullmatch(r'فروش [0-9]{4}-[0-9]{2}-[0-9]{2}', row[0])]
                require(int(paid_row[1]) == current['revenue'] and paid_row[2] == 'ریال' and len(daily_rows) == 30 and sum(int(row[1]) for row in daily_rows) == current['revenue'], 'CSV revenue, currency or zero-filled rows differ from the dashboard')
            require(sum(d['revenue'] for d in dashboard['daily']) == current['revenue'], 'Chart revenue disagrees with its KPI')
            require(current['paid'] <= current['orders'] and current['aov'] == (current['revenue'] // current['paid'] if current['paid'] else 0), 'Average order value or paid order count is incorrect')
            expected_conversion = round(current['paid'] * 100 / current['orders'], 2) if current['orders'] else 0
            require(abs(current['conversion'] - expected_conversion) < 0.011, 'Payment completion rate is not based on placed orders')
            lower, upper = parse_date(dashboard['period']['from']), parse_date(dashboard['period']['to'])
            paid = [o for o in orders if lower <= parse_date(o['createdAt']) < upper and o['paymentStatus'] == 'paid' and o['status'] not in ('canceled', 'cancel_pending')]
            require(current['paid'] == len(paid) and current['revenue'] == sum(o['quote']['total'] for o in paid), 'Revenue contains unpaid/canceled orders or differs from stored order totals')
        seller.expect(400, '/api/seller/dashboard?days=10000')
        seller.expect(400, '/api/seller/dashboard?days=invalid')
        original = admin.expect(200, '/api/admin/settings')
        original_analytics = original['modules']['analytics']
        disabled = copy.deepcopy(original)
        disabled['modules']['analytics'] = False
        admin.expect(200, '/api/admin/settings', disabled)
        disabled_dashboard = seller.expect(200, '/api/seller/dashboard?days=7')
        seller.expect(403, '/api/seller/analytics.csv?days=7')
        require(disabled_dashboard['analyticsEnabled'] is False and disabled_dashboard['current'] is None and disabled_dashboard['previous'] is None and not disabled_dashboard['daily'] and 'operations' in disabled_dashboard, 'Disabled analytics leaked reports or removed operational counts')
        latest = admin.expect(200, '/api/admin/settings')
        latest['modules']['analytics'] = original_analytics
        admin.expect(200, '/api/admin/settings', latest)
        original_analytics = None
        passed('accurate 7/30/90-day dashboard, zero-filled Tehran buckets, revenue arithmetic and disabled analytics')

        address = {'name': 'مشتری آزمون رابط کاربری', 'phone': customer_phone, 'province': 'تهران', 'city': 'تهران', 'street': 'نشانی آزمایشی پنل، خیابان نمونه، پلاک ۱، واحد ۲', 'postal': '1234567890'}
        saved = customer.expect(200, '/api/account/addresses', {'label': 'خانه آزمون پنل', 'default': True, 'address': address})
        created_address = saved['id']
        require(any(a['id'] == saved['id'] for a in customer.expect(200, '/api/account/addresses')), 'Saved address was not visible to its owner')
        require(not any(a['id'] == saved['id'] for a in other.expect(200, '/api/account/addresses')), 'Saved address crossed account ownership')
        foreign = copy.deepcopy(saved)
        foreign['label'] = 'ویرایش غیرمجاز'
        other.expect(404, '/api/account/addresses', foreign)
        sample_session = sample.expect(200, '/api/session')
        sample_summary = sample.expect(200, '/api/account/summary')
        require(sample_summary['Total'] > 25 and sample_summary['Delivered'] > 0, 'The review account is missing seeded history')
        page_one = sample.expect(200, '/api/account/orders?page=1')
        page_two = sample.expect(200, '/api/account/orders?page=2')
        require(page_one['hasMore'] and page_two['orders'] and not ({o['id'] for o in page_one['orders']} & {o['id'] for o in page_two['orders']}), 'Order pagination duplicates or drops the next page')
        for status in ('completed', 'canceled', 'processing'):
            result = sample.expect(200, query('/api/account/orders', page=1, status=status))
            accepted = {'processing', 'ready_for_pickup', 'shipped', 'payment_review'} if status == 'processing' else {'canceled', 'cancel_pending'} if status == 'canceled' else {status}
            require(all(o['status'] in accepted and o['userId'] == sample_session['user']['id'] for o in result['orders']), 'Order status filter was applied after pagination or crossed an owner boundary')
        require(sample.expect(200, '/api/account/addresses') and sample.expect(200, '/api/account/wishlist'), 'Seeded account did not include useful address and wishlist data')
        customer.expect(400, '/api/account/orders?status=unknown')
        passed('customer profile persistence, address ownership and real server-side filtered order pagination')

        for route in ('/seller', '/admin', '/account', '/account?tab=profile', '/account?tab=addresses'):
            html = guest.expect(200, route)
            require('/assets/controls.css?v=' in html and '/assets/controls.js?v=' in html and html.index('/assets/controls.js?v=') < html.index('/assets/customer.js?v='), 'Shared form controls are missing or loaded after the account module')
        for asset in ('controls.js', 'controls.css', 'customer.js', 'customer.css', 'panel.js', 'panel.css'):
            require(bool(guest.expect(200, '/assets/' + asset)), 'A panel asset was empty')
        passed('account, seller and admin HTML load the shared controls and current assets')
        REPORT['status'] = 'passed'
    finally:
        def cleanup(name, operation):
            try:
                operation()
                REPORT['cleanup'].append({'name': name, 'status': 'restored'})
            except Exception as error:
                REPORT['cleanup'].append({'name': name, 'status': 'failed', 'reason': type(error).__name__})
                REPORT['status'] = 'failed'
        if original_analytics is not None:
            def restore_module():
                latest = admin.expect(200, '/api/admin/settings')
                latest['modules']['analytics'] = original_analytics
                admin.expect(200, '/api/admin/settings', latest)
            cleanup('analytics module restored with latest settings', restore_module)
        if created_address:
            cleanup('temporary customer address removed', lambda: customer.expect(200, '/api/account/addresses/' + created_address, {}, method='DELETE'))
        if created_collection:
            def remove_collection():
                revision = seller.expect(200, '/api/seller/collections')['revision']
                seller.expect(200, '/api/seller/collections/' + created_collection, {'revision': revision}, method='DELETE')
            cleanup('temporary collection removed', remove_collection)
        if created_product:
            cleanup('temporary product archived and taxonomy detached', lambda: save_product(seller, created_product, active=False, categoryId='', category='', brandId=None, brand=''))
        for brand_id in reversed(created_brands):
            cleanup('temporary brand removed', lambda brand_id=brand_id: seller.expect(200, '/api/seller/brands/' + brand_id, {'revision': brand(seller, brand_id)['revision']}, method='DELETE'))
        for category_id in reversed(created_categories):
            cleanup('temporary category removed', lambda category_id=category_id: seller.expect(200, '/api/seller/categories/' + category_id, {'revision': category(seller, category_id)['revision']}, method='DELETE'))
        REPORT['finishedAt'] = datetime.datetime.now(datetime.timezone.utc).isoformat()
        REPORT_PATH.write_text(json.dumps(REPORT, ensure_ascii=False, indent=2) + '\n')
    require(REPORT['status'] == 'passed', 'One or more cleanup actions failed; inspect the private-free report')


if __name__ == '__main__':
    try:
        main()
    except Exception as error:
        REPORT['status'] = 'failed'
        REPORT['error'] = {'kind': type(error).__name__, 'message': str(error)}
        REPORT['finishedAt'] = datetime.datetime.now(datetime.timezone.utc).isoformat()
        REPORT_PATH.write_text(json.dumps(REPORT, ensure_ascii=False, indent=2) + '\n')
        print(json.dumps({'status': 'failed', 'kind': type(error).__name__, 'message': str(error)}, ensure_ascii=False), flush=True)
        sys.exit(1)
    print(json.dumps({'status': 'passed', 'groups': len(REPORT['checks']), 'httpRequests': REPORT.get('httpRequests', 0), 'report': str(REPORT_PATH)}, ensure_ascii=False))
