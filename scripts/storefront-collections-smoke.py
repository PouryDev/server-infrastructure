#!/usr/bin/env python3
"""Real HTTP catalog QA, strictly limited to the seeded bmidemo.localhost demo.

Reuses the existing demo-only authentication client. No credential or response
body is printed. Temporary products are deactivated and temporary collections
are deleted in finally. A successful run leaves two existing demo products tagged
«منتخب دمو» and the useful smart-selection automatic collection. Existing product
stock is never changed. Read storefront/docs/catalog-qa-result.json for run evidence.
"""
import copy
import datetime
import importlib.util
import json
import os
import pathlib
import sys
import time
import urllib.parse
import uuid

ROOT = pathlib.Path(__file__).resolve().parents[1]
HOST = 'bmidemo.localhost'
ORIGIN = 'http://' + HOST
REPORT_PATH = ROOT / 'storefront/docs/catalog-qa-result.json'
DIAGNOSTIC = os.environ.get('STOREFRONT_COLLECTIONS_DIAGNOSTIC_WITHOUT_COLOR') == '1'
REPORT = {'host': HOST, 'status': 'ready', 'checks': [], 'cleanup': [],
          'scope': 'real HTTP through shared nginx; seeded demo only',
          'notCovered': ['Visual parity: separate desktop/mobile browser verification',
                         'Redis hit-rate and idle database traffic: separate cache/worker tests',
                         'More than 500 products: PostgreSQL projection integration test']}

spec = importlib.util.spec_from_file_location('storefront_demo_smoke', ROOT / 'scripts/storefront-banimode-smoke.py')
helpers = importlib.util.module_from_spec(spec)
spec.loader.exec_module(helpers)
require = helpers.require


def passed(name, **evidence):
    item = {'name': name, 'status': 'passed', **evidence}
    REPORT['checks'].append(item)
    print(json.dumps(item, ensure_ascii=False), flush=True)


def query(path, **params):
    values = {key: str(value) for key, value in params.items() if value is not None and value != ''}
    return path + ('?' + urllib.parse.urlencode(values) if values else '')


def ids(page):
    return {p['id'] for p in page.get('products') or []}


def summary_items(items):
    return [dict(item.get('collection') or item, count=item.get('count'), preview=item.get('preview') or []) for item in items]


def eventually(operation, predicate, message, timeout=10):
    deadline = time.monotonic() + timeout
    while True:
        result = operation()
        if predicate(result):
            return result
        if time.monotonic() >= deadline:
            raise AssertionError(message)
        time.sleep(0.12)


class Client(helpers.Client):
    def request(self, path, *args, **kwargs):
        REPORT['httpRequests'] = REPORT.get('httpRequests', 0) + 1
        return super().request(path, *args, **kwargs)


def private_product(seller, product_id):
    return next(p for p in seller.expect(200, '/api/seller/products') if p['id'] == product_id)


def save_patch(seller, product_id, transform=None, deltas=None):
    current = private_product(seller, product_id)
    changed = copy.deepcopy(current)
    if transform:
        transform(changed)
    for variant in changed['variants']:
        delta = (deltas or {}).get(variant['id'], 0)
        variant['stockChange'] = delta
        variant['stock'] = max(0, variant['stock'] + delta)
    seller.expect(200, '/api/seller/products', changed)
    return current


def save_collection(seller, collection):
    for _ in range(3):
        current = seller.expect(200, '/api/seller/collections')
        status, result = seller.request('/api/seller/collections', {'revision': current['revision'], 'collection': collection})
        if status == 200:
            return result['collection']
        require(status == 409, 'Collection write failed unexpectedly')
    raise AssertionError('Collection revision changed repeatedly during demo QA')


def set_collection_module(admin, enabled):
    for _ in range(3):
        current = admin.expect(200, '/api/admin/settings')
        current['modules']['collections'] = enabled
        status, _ = admin.request('/api/admin/settings', current)
        if status == 200:
            return
        require(status == 409, 'Module configuration update failed')
    raise AssertionError('Module revision changed repeatedly during demo QA')


def temporary_product(run, index, category, tags, stock=3):
    product_id = str(uuid.uuid4())
    return {'id': product_id, 'slug': f'catalog-qa-{run}-{index}', 'name': f'محصول موقت آزمون کالکشن {index}',
            'category': category, 'brand': 'آزمون کالکشن', 'tags': tags, 'active': True,
            'description': 'محصول موقت آزمون HTTP؛ در پایان غیرفعال می‌شود.',
            'image': '/assets/images/category-1.png', 'images': [], 'specs': {}, 'attachments': [],
            'variants': [{'id': str(uuid.uuid4()), 'name': 'سایز M', 'sku': f'QA-{run}-{index}-M',
                          'size': 'M', 'colorName': 'مشکی', 'color': '#222222', 'price': (10 + index) * 100000,
                          'oldPrice': (12 + index) * 100000, 'stock': stock},
                         {'id': str(uuid.uuid4()), 'name': 'سایز L', 'sku': f'QA-{run}-{index}-L',
                          'size': 'L', 'colorName': 'سفید', 'color': '#ffffff', 'price': (10 + index) * 100000,
                          'oldPrice': (12 + index) * 100000, 'stock': 1}]}


def main():
    require(os.environ.get('STOREFRONT_SMOKE_HOST', HOST) == HOST, 'Only bmidemo.localhost is authorized')
    helpers.HOST, helpers.ORIGIN = HOST, ORIGIN
    if DIAGNOSTIC:
        REPORT['diagnosticOmittedCheck'] = 'Named-color filter is omitted for defect isolation; this is not a release pass'
    REPORT.update(status='running', startedAt=datetime.datetime.now(datetime.timezone.utc).isoformat())
    owner, admin_phone, owner_password, admin_password = helpers.identities()
    guest, seller, admin, customer = [Client() for _ in range(4)]
    require(guest.expect(200, '/api/session').get('demo') is True, 'Refusing non-demo target')
    seller.login(owner, 'seller', owner_password)
    admin.login(admin_phone, 'admin', admin_password)
    customer.login(helpers.random_phone(), 'customer')
    customer.expect(403, '/api/seller/collections')
    customer.expect(403, '/api/seller/catalog/facets')
    customer.expect(403, '/api/seller/collections/preview', {'collection': {'mode': 'automatic'}})
    customer.expect(403, '/api/seller/products', {})
    seller.expect(403, '/api/seller/collections/preview', {'collection': {}}, csrf=False)
    passed('demo authentication, seller authorization and preview CSRF')

    run = uuid.uuid4().hex[:12]
    category, other_category = 'دسته تست کالکشن ' + run, 'دسته دیگر تست ' + run
    tag_a, tag_b, other_tag = 'qa-a-' + run, 'qa-b-' + run, 'qa-other-' + run
    products = [temporary_product(run, 1, category, [tag_a, tag_b, '  محصول آزمايشي  ']),
                temporary_product(run, 2, other_category, [tag_a]),
                temporary_product(run, 3, category, [other_tag])]
    temp_ids, temp_collections, added_seed_tags = [], [], []
    seed_before, seed_after, seed_complete = None, None, False
    original_module = admin.expect(200, '/api/admin/settings')['modules']['collections']
    require(original_module is True, 'Collections module must already be enabled on this demo')
    module_changed = False
    try:
        for product in products:
            seller.expect(200, '/api/seller/products', product)
            temp_ids.append(product['id'])
        a, b, c = [p['id'] for p in products]
        persisted = private_product(seller, a)
        require('محصول آزمایشی' in persisted['tags'], 'Product tags were not normalized and persisted')
        facets = seller.expect(200, '/api/seller/catalog/facets')
        require(category in facets['categories'] and tag_a in facets['tags'], 'Seller facets omit persisted labels')
        passed('product tags persist and Persian keyboard normalization reaches seller facets')

        collection = {'id': '', 'slug': 'qa-auto-' + run, 'name': 'کالکشن خودکار موقت',
                      'description': 'آزمون موقت HTTP؛ در پایان حذف می‌شود.', 'image': products[0]['image'],
                      'mode': 'automatic', 'active': True, 'position': 99, 'productIds': [],
                      'rule': {'categories': [category], 'tags': [tag_a, tag_b], 'match': 'all'}}
        preview = lambda candidate: seller.expect(200, '/api/seller/collections/preview', {'collection': candidate})
        all_preview = preview(collection)
        require(all_preview['total'] == 1 and ids(all_preview) == {a}, 'All rule did not AND category group with every tag')
        any_rule = copy.deepcopy(collection)
        any_rule['rule'] = {'categories': [category], 'tags': [tag_a], 'match': 'any'}
        any_preview = preview(any_rule)
        require(any_preview['total'] == 3 and ids(any_preview) == {a, b, c}, 'Any rule did not OR category and tag groups')
        category_only, tag_only = copy.deepcopy(collection), copy.deepcopy(collection)
        category_only['rule'] = {'categories': [category], 'tags': [], 'match': 'all'}
        tag_only['rule'] = {'categories': [], 'tags': [tag_a], 'match': 'all'}
        require(ids(preview(category_only)) == {a, c}, 'Category-only rule failed')
        require(ids(preview(tag_only)) == {a, b}, 'Tag-only rule failed')
        invalid = copy.deepcopy(collection)
        invalid['rule'] = {'categories': [], 'tags': [], 'match': 'all'}
        seller.expect(400, '/api/seller/collections/preview', {'collection': invalid})
        revision = seller.expect(200, '/api/seller/collections')['revision']
        seller.expect(400, '/api/seller/collections', {'revision': revision, 'collection': invalid})
        passed('automatic all/any, category-only, tag-only and empty-rule rejection', fixtureProducts=3)

        collection = save_collection(seller, collection)
        temp_collections.append(collection['id'])
        route = '/api/collections/' + collection['slug']
        detail = guest.expect(200, query(route, limit=1))
        require(detail['total'] == 1 and ids(detail) == {a} and 'facets' in detail, 'Saved collection read model missing metadata, facets or membership')
        collection['rule'] = any_rule['rule']
        collection = save_collection(seller, collection)
        eventually(lambda: guest.expect(200, query(route, limit=1)), lambda value: value['total'] == 3,
                   'Rule edit did not update the public collection')
        seen, cursor, totals = set(), '', set()
        for _ in range(5):
            page = guest.expect(200, query(route, limit=1, cursor=cursor, sort='price-asc'))
            require(not (seen & ids(page)), 'Cursor pagination repeated a product')
            seen |= ids(page)
            totals.add(page['total'])
            cursor = page.get('nextCursor') or ''
            if not cursor:
                break
        require(seen == {a, b, c} and totals == {3} and not cursor, 'Cursor paging dropped members or changed total')
        filtered = guest.expect(200, query(route, limit=2, category=other_category, size='M', color=None if DIAGNOSTIC else 'مشکی', available=1, min=10000, max=100000000))
        if filtered['total'] != 1 or ids(filtered) != {b}:
            REPORT['failureContext'] = {'operation': 'combined collection filters', 'expectedTotal': 1, 'expectedIds': [b],
                                        'actualTotal': filtered.get('total'), 'actualIds': sorted(ids(filtered)),
                                        'color': None if DIAGNOSTIC else 'مشکی', 'size': 'M', 'category': other_category,
                                        'facetColors': filtered.get('facets', {}).get('colors'),
                                        'facetSizes': filtered.get('facets', {}).get('sizes')}
        require(filtered['total'] == 1 and ids(filtered) == {b}, 'Collection filters were not applied by the backend')
        guest.expect(400, query(route, limit=1000))
        guest.expect(400, query(route, limit=2, cursor='not-a-valid-cursor'))
        passed('saved public collection metadata, facets, server filters and nonrepeating cursor pages')

        collection['rule'] = {'categories': [category], 'tags': [tag_a, tag_b], 'match': 'all'}
        collection = save_collection(seller, collection)
        eventually(lambda: guest.expect(200, route), lambda value: value['total'] == 1, 'All rule was not restored')
        # Warm the exact page and summary keys before stock removal.
        for _ in range(2):
            guest.expect(200, route)
            guest.expect(200, '/api/collections')
            guest.expect(200, '/api/storefront')
            guest.expect(200, query('/api/catalog', limit=2, tag=tag_a, available=1, sort='newest'))
        before = private_product(seller, a)
        deltas = {variant['id']: -variant['stock'] for variant in before['variants']}
        save_patch(seller, a, deltas=deltas)
        after_zero = guest.expect(200, route)
        require(after_zero['total'] == 0 and not after_zero['products'], 'Warmed automatic page/total retained a sold-out product')
        summary = next(value for value in summary_items(guest.expect(200, '/api/collections')) if value['id'] == collection['id'])
        require(summary['count'] == 0 and not summary['preview'], 'Warmed summary retained sold-out membership')
        stock_filtered = guest.expect(200, query('/api/catalog', limit=2, tag=tag_a, available=1, sort='newest'))
        require(stock_filtered['total'] == 1 and ids(stock_filtered) == {b}, 'Warmed available catalog retained sold-out stock')
        save_patch(seller, a, deltas={key: -value for key, value in deltas.items()})
        restored_page = guest.expect(200, route)
        require(restored_page['total'] == 1 and ids(restored_page) == {a}, 'Immediate stock refill did not restore membership')
        require([v['stock'] for v in private_product(seller, a)['variants']] == [v['stock'] for v in before['variants']], 'Delta stock restoration changed quantities')
        passed('warmed page, summary and available catalog remove every-variant-zero immediately; delta restore succeeds')

        save_patch(seller, a, lambda value: value.update(tags=[t for t in value['tags'] if t != tag_b]))
        eventually(lambda: guest.expect(200, route), lambda value: value['total'] == 0, 'Removing a required tag did not remove membership')
        save_patch(seller, a, lambda value: value.update(tags=[*value['tags'], tag_b]))
        eventually(lambda: guest.expect(200, route), lambda value: value['total'] == 1, 'Restoring a required tag did not restore membership')
        save_patch(seller, a, lambda value: value.update(active=False))
        require(guest.expect(200, route)['total'] == 0, 'Inactive product remained in automatic membership')
        save_patch(seller, a, lambda value: value.update(active=True))
        eventually(lambda: guest.expect(200, route), lambda value: value['total'] == 1, 'Reactivated product did not rejoin')
        passed('tag changes and product activation update automatic membership')

        module_changed = True
        set_collection_module(admin, False)
        eventually(lambda: guest.expect(200, '/api/collections'), lambda value: value == [],
                   'Disabled collection module leaked public metadata', timeout=2)
        eventually(lambda: guest.expect(200, '/api/storefront'), lambda value: not value['collections'],
                   'Disabled module leaked homepage collections', timeout=2)
        eventually(lambda: guest.request(route), lambda value: value[0] == 404,
                   'Disabled collection detail did not become unavailable', timeout=2)
        seller.expect(403, '/api/seller/collections')
        seller.expect(403, '/api/seller/collections/preview', {'collection': collection})
        for page_route in ('/', '/shop', '/collections/all'):
            require('<html' in guest.expect(200, page_route, headers={'Accept': 'text/html'}), 'Disabled collection module broke a frontend route')
        require('products' in guest.expect(200, query('/api/catalog', limit=2)), 'Disabling collections broke the generic catalog')
        set_collection_module(admin, original_module)
        module_changed = False
        eventually(lambda: guest.expect(200, '/api/collections'),
                   lambda value: any(item['id'] == collection['id'] for item in summary_items(value)),
                   'Restored collection module did not become visible', timeout=2)
        passed('collections disabled: metadata hidden, seller mutation forbidden, core pages/catalog remain available')

        if not DIAGNOSTIC:
            # A small useful, authorized demo fixture remains after successful QA.
            seeded = [p for p in seller.expect(200, '/api/seller/products')
                      if p['id'].startswith('bm-') and p.get('active') and p.get('category') == 'لباس مردانه'
                      and any(v['stock'] > 0 for v in p['variants'])][:2]
            require(len(seeded) == 2, 'Two in-stock seeded menswear products are required')
            for product in seeded:
                if 'منتخب دمو' not in product.get('tags', []):
                    added_seed_tags.append(product['id'])
                    save_patch(seller, product['id'], lambda value: value.update(tags=[*value.get('tags', []), 'منتخب دمو']))
            current_collections = seller.expect(200, '/api/seller/collections')['collections']
            seed_before = copy.deepcopy(next((c for c in current_collections if c['slug'] == 'smart-selection'), None))
            seeded_collection = {**(seed_before or {}), 'id': (seed_before or {}).get('id', ''), 'slug': 'smart-selection',
                                 'name': 'منتخب هوشمند', 'description': 'محصولات فعال و موجود مردانه با تگ منتخب دمو؛ عضویت با تغییر موجودی و تگ به‌روز می‌شود.',
                                 'image': seeded[0]['image'], 'active': True, 'position': 4, 'mode': 'automatic', 'productIds': [],
                                 'rule': {'categories': ['لباس مردانه'], 'tags': ['منتخب دمو'], 'match': 'all'}}
            seed_after = save_collection(seller, seeded_collection)
            seeded_page = eventually(lambda: guest.expect(200, '/api/collections/smart-selection'),
                                     lambda value: {p['id'] for p in seeded} <= ids(value), 'Useful seeded automatic collection did not appear')
            seed_complete = True
            REPORT['demoFixture'] = {'url': ORIGIN + '/collections/smart-selection', 'slug': 'smart-selection',
                                     'tag': 'منتخب دمو', 'category': 'لباس مردانه', 'productIds': [p['id'] for p in seeded],
                                     'total': seeded_page['total'], 'originalProductStockChanged': False}
            passed('useful smart-selection automatic demo seeded without changing existing product stock')
    finally:
        cleanup_errors = []
        def cleanup(name, operation):
            try:
                operation()
                REPORT['cleanup'].append({'name': name, 'status': 'restored'})
            except Exception as error:
                cleanup_errors.append(name + ': ' + str(error))
                REPORT['cleanup'].append({'name': name, 'status': 'failed', 'error': str(error)})
        if module_changed:
            cleanup('collections module', lambda: set_collection_module(admin, original_module))
        for collection_id in temp_collections:
            def delete_collection(collection_id=collection_id):
                revision = seller.expect(200, '/api/seller/collections')['revision']
                seller.expect(200, '/api/seller/collections/' + collection_id, {'revision': revision}, method='DELETE')
            cleanup('temporary collection ' + collection_id, delete_collection)
        for product_id in temp_ids:
            cleanup('temporary product deactivation ' + product_id,
                    lambda product_id=product_id: save_patch(seller, product_id, lambda value: value.update(active=False)))
        if not seed_complete:
            if seed_after:
                if seed_before:
                    cleanup('restore previous smart-selection', lambda: save_collection(seller, seed_before))
                else:
                    cleanup('remove incomplete smart-selection', lambda: seller.expect(200, '/api/seller/collections/' + seed_after['id'],
                            {'revision': seller.expect(200, '/api/seller/collections')['revision']}, method='DELETE'))
            for product_id in added_seed_tags:
                cleanup('remove incomplete demo tag ' + product_id,
                        lambda product_id=product_id: save_patch(seller, product_id,
                            lambda value: value.update(tags=[tag for tag in value.get('tags', []) if tag != 'منتخب دمو'])))
        require(not cleanup_errors, 'Temporary cleanup failed; see report cleanup entries')
    passed('all temporary collections removed, temporary products hidden and module configuration restored')
    REPORT['status'] = 'diagnostic_passed' if DIAGNOSTIC else 'passed'


if __name__ == '__main__':
    try:
        main()
    except Exception as error:
        REPORT['status'] = 'failed'
        REPORT['error'] = str(error)
    REPORT['finishedAt'] = datetime.datetime.now(datetime.timezone.utc).isoformat()
    REPORT_PATH.write_text(json.dumps(REPORT, ensure_ascii=False, indent=2) + '\n')
    print(json.dumps(REPORT, ensure_ascii=False, indent=2))
    sys.exit(0 if REPORT['status'] in ('passed', 'diagnostic_passed') else 1)
