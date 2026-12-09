"""Operational capabilities available when provisioning a storefront API."""

MODULES = (
    ("attachments", "پیوست سفارش"),
    ("discounts", "تخفیف و کمپین"),
    ("wishlist", "علاقه‌مندی"),
    ("support", "پشتیبانی گپچی"),
    ("analytics", "آنالیتیکس"),
    ("try-it-on", "پرو مجازی"),
    ("collections", "کالکشن محصولات"),
)
MODULE_IDS = {key for key, _ in MODULES}
DEFAULT_MODULES = ("attachments", "discounts", "analytics", "wishlist", "collections")
PROVISION_OPTIONS = {
    "name", "domain", "title", "ownerPhone", "adminPhone",
    "demo", "demoCatalog", "image", "modules", "smsKey", "smsTemplate",
}


def provision_modules(spec):
    if not isinstance(spec, dict) or spec.keys() - PROVISION_OPTIONS:
        raise ValueError("Unknown storefront option")
    modules = spec.get("modules")
    if modules is None:
        return DEFAULT_MODULES
    if not isinstance(modules, list) or any(
        not isinstance(module, str) or module not in MODULE_IDS for module in modules
    ):
        raise ValueError("Unknown storefront module")
    return modules
