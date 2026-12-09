#!/usr/bin/env python3
"""Synthetic checks; never reads real snapshots or credentials."""
import importlib.util
import unittest
from pathlib import Path

spec = importlib.util.spec_from_file_location('iliyw_import', Path(__file__).with_name('storefront-import-iliyw.py'))
module = importlib.util.module_from_spec(spec)
spec.loader.exec_module(module)


class ImportConversionTests(unittest.TestCase):
    def test_banners_never_link_to_archived_products(self):
        categories = [dict(id='c', slug='accessories', active=True)]
        product = dict(slug='necklace', categoryId='c', active=True)
        self.assertEqual(module.banner_destination(product, categories), '/products/necklace')
        product['active'] = False
        self.assertEqual(module.banner_destination(product, categories), '/category/accessories')
        categories[0]['active'] = False
        self.assertEqual(module.banner_destination(product, categories), '/shop')
        self.assertEqual(module.banner_destination(None, categories), '/shop')

    def test_related_banner_search_is_encoded_and_keeps_an_active_product_link(self):
        from urllib.parse import parse_qs, urlparse
        product = dict(slug='necklace', active=False)
        href = module.banner_destination(product, [], 'شیرو خورشید')
        self.assertEqual(urlparse(href).path, '/search')
        self.assertEqual(parse_qs(urlparse(href).query)['q'], ['شیرو خورشید'])
        product['active'] = True
        self.assertEqual(module.banner_destination(product, [], 'شیرو خورشید'), '/products/necklace')

    def test_integer_rial_conversion_preserves_decimal_source_amounts(self):
        self.assertEqual(module.money('1580000.00'), 15800000)
        self.assertEqual(module.money(None), 0)
        with self.assertRaises(ValueError):
            module.money('1.05')

    def test_offset_timestamps_preserve_the_instant(self):
        self.assertEqual(module.stamp('2026-11-24T12:30:00+03:30'), '2026-11-24T09:00:00Z')
        self.assertEqual(module.stamp('2026-11-24 09:00:00'), '2026-11-24T09:00:00Z')

    def test_attributes_preserve_variant_ids_stock_and_stable_option_identities(self):
        variants = [dict(id='iliyw-variant-1', colorName='۱', size='M', price=10000, stock=3),
                    dict(id='iliyw-variant-2', colorName='۲', size='M', price=20000, stock=2)]
        attributes = module.variant_attributes(variants)
        self.assertEqual([a['name'] for a in attributes], ['سایز', 'طرح'])
        self.assertEqual([v['stock'] for v in variants], [3, 2])
        self.assertEqual([v['id'] for v in variants], ['iliyw-variant-1', 'iliyw-variant-2'])
        same = [dict(v) for v in reversed(variants)]
        module.variant_attributes(same)
        self.assertEqual(same[1]['attributes'], variants[0]['attributes'])

    def test_indistinguishable_legacy_variants_are_never_merged(self):
        variants = [dict(id='iliyw-variant-1', size='M', stock=3), dict(id='iliyw-variant-2', size='M', stock=2)]
        attributes = module.variant_attributes(variants)
        self.assertEqual(attributes[-1]['name'], 'مدل')
        self.assertNotEqual(variants[0]['attributes'], variants[1]['attributes'])
        self.assertEqual(sum(v['stock'] for v in variants), 5)


if __name__ == '__main__':
    unittest.main()
