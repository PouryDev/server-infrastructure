#!/usr/bin/env python3
"""Prepare a private Iliyw Laravel snapshot for the isolated local Storefront.

Input/output directories contain customer data and must live outside the checkout.
This command never connects to, or modifies, the production application.
"""
import argparse
import hashlib
import html
import json
import mimetypes
import re
import shutil
from decimal import Decimal
from collections import defaultdict
from datetime import datetime, timezone
from pathlib import Path
from urllib.parse import quote, unquote, urlparse


def stamp(value):
    if not value:
        return "2000-01-01T00:00:00Z"
    parsed = datetime.fromisoformat(value.replace("Z", "+00:00"))
    if parsed.tzinfo is None:
        parsed = parsed.replace(tzinfo=timezone.utc)
    return parsed.astimezone(timezone.utc).isoformat().replace("+00:00", "Z")


def money(value):
    amount = Decimal(str(value or 0)) * 10
    if not amount.is_finite() or amount != amount.to_integral_value():
        raise ValueError("source amount cannot be represented as integer IRR")
    return int(amount)


def canonical_phone(raw):
    value = str(raw or "").translate(str.maketrans("۰۱۲۳۴۵۶۷۸۹٠١٢٣٤٥٦٧٨٩", "01234567890123456789"))
    value = re.sub(r"[\s()\-]", "", value)
    if value.startswith("0098"):
        value = "+98" + value[4:]
    elif value.startswith("09"):
        value = "+98" + value[1:]
    elif value.startswith("989"):
        value = "+" + value
    return value if re.fullmatch(r"\+989\d{9}", value) else None


def slug(raw, fallback):
    return raw if re.fullmatch(r"[a-z0-9][a-z0-9-]{0,99}", raw or "") else fallback


def variant_attributes(items):
    attributes = []
    for field, identity, name in [("size", "size", "سایز"), ("colorName", "color", "رنگ")]:
        values = list(dict.fromkeys(v.get(field) or "پیش‌فرض" for v in items))
        if all(not v.get(field) for v in items):
            continue
        if identity == "color" and all(re.fullmatch(r"[0-9۰-۹٠-٩]+", value) for value in values):
            name = "طرح"
        options = []
        for value in values:
            option = dict(id="option-" + hashlib.sha256(value.encode()).hexdigest()[:20], value=value)
            color = next((v.get("color") for v in items if (v.get(field) or "پیش‌فرض") == value), "")
            if identity == "color" and color:
                option["color"] = color
            options.append(option)
        attributes.append(dict(id=identity, name=name, options=options))
        for v in items:
            v.setdefault("attributes", {})[identity] = next(o["id"] for o in options if o["value"] == (v.get(field) or "پیش‌فرض"))
    keys = [tuple(sorted(v.get("attributes", {}).items())) for v in items]
    if len(items) > 1 and len(set(keys)) != len(keys):
        attributes.append(dict(id="model", name="مدل", options=[dict(id=v["id"], value=v.get("sku") or "مدل " + v["id"].rsplit("-", 1)[-1]) for v in items]))
        for v in items:
            v.setdefault("attributes", {})["model"] = v["id"]
    for v in items:
        if attributes:
            v["name"] = " / ".join(a["name"] + ": " + next(o["value"] for o in a["options"] if o["id"] == v["attributes"][a["id"]]) for a in attributes)
    return attributes


def banner_destination(target, categories, fallback_query=""):
    """Inactive source products are archived, not public banner destinations."""
    if target and target.get("active"):
        return "/products/" + target["slug"]
    if fallback_query:
        return "/search?q=" + quote(fallback_query, safe="")
    category = next((c for c in categories if target and c["id"] == target.get("categoryId") and c.get("active")), None)
    return "/category/" + category["slug"] if category else "/shop"


def prepare(root, uploads, store="iliywstore"):
    if store not in {"iliywstore", "jemehshop"}:
        raise ValueError("unsupported isolated store")
    prefix = "iliyw" if store == "iliywstore" else "jemeh"
    brand = "ایلی استور" if store == "iliywstore" else "جمه"

    source = json.loads((root / "source.json").read_text())
    tables = source["tables"]
    doc = {key: [] for key in ["users", "categories", "products", "campaigns", "media", "addresses", "orders", "historicalVariants"]}
    transient = {"cache", "cache_locks", "sessions", "password_reset_tokens", "personal_access_tokens", "jobs", "job_batches", "failed_jobs", "migrations"}
    raw = {key: value for key, value in tables.items() if key not in transient}
    # Payment credentials are encrypted by SaveSettings, not duplicated into raw JSONB.
    if "payment_gateways" in raw:
        raw["payment_gateways"] = [dict(row, config={"archivedPrivately": True}) for row in raw["payment_gateways"]]
    doc.update(source=store, raw=raw)
    warnings, media_map, redirects = [], {}, []
    uploads.mkdir(parents=True, exist_ok=True)

    def media(raw):
        if not raw:
            return ""
        key = unquote(urlparse(raw).path).removeprefix("/storage/").lstrip("/")
        if key in media_map:
            return media_map[key]
        if key.startswith("images/"):
            source = root / "branding/public" / key
        else:
            source = root / "uploads" / key
        if not source.is_file() or not source.resolve().is_relative_to(root.resolve()):
            warnings.append({"missingMedia": key})
            return ""
        data = source.read_bytes()
        identity = prefix + "-" + hashlib.sha256(key.encode()).hexdigest()[:28]
        target = uploads / ("media-" + identity)
        shutil.copyfile(source, target)
        target.chmod(0o644)
        doc["media"].append(dict(id=identity, name=source.name, mime=mimetypes.guess_type(source.name)[0] or "application/octet-stream", size=len(data), createdAt=stamp(None)))
        media_map[key] = "/media/" + identity
        return media_map[key]

    by_user, phone_set, aliases = {}, set(), {}
    for row in tables["users"]:
        phone = canonical_phone(row["phone"])
        if not phone:
            phone = "+98999" + str(row["id"]).zfill(7)
            warnings.append({"nonMobileUser": row["id"], "preservedAsLoginAlias": True})
        if phone in phone_set:
            raise ValueError("duplicate normalized phone; manual reconciliation required")
        phone_set.add(phone)
        names = []
        for candidate in [row.get("instagram_id"), str(row["phone"])]:
            if candidate:
                candidate = candidate.strip().lower()
                if candidate in aliases and aliases[candidate] != row["id"]:
                    raise ValueError("duplicate login alias; manual reconciliation required")
                aliases[candidate] = row["id"]
                if candidate not in names:
                    names.append(candidate)
        item = dict(id=f"{prefix}-user-{row['id']}", phone=phone, name=row["name"] or "", role="admin" if row["is_admin"] else "customer", passwordHash=row["password"], aliases=names, createdAt=stamp(row["created_at"]))
        doc["users"].append(item)
        by_user[row["id"]] = item

    images, variants = defaultdict(list), defaultdict(list)
    for row in sorted(tables["product_images"], key=lambda x: x.get("sort_order", 0)):
        image = media(row["path"])
        if image:
            images[row["product_id"]].append(image)
    for row in tables["product_variants"]:
        variants[row["product_id"]].append(row)
    colors = {x["id"]: x for x in tables["colors"]}
    sizes = {x["id"]: x for x in tables["sizes"]}
    categories = {x["id"]: x for x in tables["categories"]}
    products = {}
    for row in tables["products"]:
        items = []
        for v in variants[row["id"]]:
            color, size = colors.get(v["color_id"], {}), sizes.get(v["size_id"], {})
            items.append(dict(id=f"{prefix}-variant-{v['id']}", name=" / ".join(filter(None, [color.get("name"), size.get("name")])) or "پیش‌فرض", sku=v["sku"] or "", color=color.get("hex_code") or "", colorName=color.get("name") or "", size=size.get("name") or "", price=money(v["price"] if v["price"] is not None else row["price"]), stock=int(v["stock"])))
        if not items or not row["has_variants"]:
            # Keep any historical variants while exposing the simple product's actual stock.
            doc["historicalVariants"].extend(dict(v, productId=f"{prefix}-product-{row['id']}") for v in items)
            items = [dict(id=f"{prefix}-simple-{row['id']}", name="پیش‌فرض", sku=f"{prefix.upper()}-{row['id']}", price=money(row["price"]), stock=int(row["stock"]))]
        old = row["slug"]
        new = slug(old, f"{prefix}-product-{row['id']}")
        if new != old:
            redirects.append(dict(old=old, id=f"{prefix}-product-{row['id']}"))
        category = categories.get(row["category_id"], {})
        gallery = list(dict.fromkeys(images[row["id"]]))
        item = dict(id=f"{prefix}-product-{row['id']}", slug=new, name=row["title"], description=row["description"] or "", categoryId=f"{prefix}-category-{category['id']}" if category else "", category=category.get("name", ""), brandId=None, tags=[], active=bool(row["is_active"]), image=gallery[0] if gallery else (media("images/placeholder.jpg") if store == "jemehshop" else ""), images=gallery[:12], variants=items, attributes=variant_attributes(items), attachments=[], createdAt=stamp(row["created_at"]), updatedAt=stamp(row["updated_at"]))
        products[row["id"]] = item
        doc["products"].append(item)
    for i, row in enumerate(tables["categories"]):
        category_products = [p for p in doc["products"] if p["categoryId"] == f"{prefix}-category-{row['id']}"]
        if store == "jemehshop":
            # Category artwork should use a real product photo, never the
            # missing-photo placeholder from an older inactive draft.
            category_products = sorted((p for p in category_products if p["images"]), key=lambda p: not p["active"])
        doc["categories"].append(dict(id=f"{prefix}-category-{row['id']}", name=row["name"], slug=slug(row["slug"], f"category-{row['id']}"), description=row["description"] or "", active=bool(row["is_active"]), position=i, image=next((p["image"] for p in category_products if p["image"]), "")))

    targets = defaultdict(list)
    for row in tables["campaign_targets"]:
        targets[row["campaign_id"]].append(row)
    for row in tables["campaigns"]:
        product_ids, category_names = [], []
        for target in targets[row["id"]]:
            if target["targetable_type"].endswith("Product"):
                if target["targetable_id"] in products:
                    product_ids.append(products[target["targetable_id"]]["id"])
            elif target["targetable_type"].endswith("Category"):
                category_names.append(categories[target["targetable_id"]]["name"])
        if targets[row["id"]] and not product_ids and not category_names:
            warnings.append({"campaignMissingTargets": row["id"]})
            continue
        doc["campaigns"].append(dict(id=f"{prefix}-campaign-{row['id']}", code="", name=row["name"], kind="percent" if row["type"] == "percentage" else "fixed", value=int(row["discount_value"]) if row["type"] == "percentage" else money(row["discount_value"]), cap=money(row["max_discount_amount"]), products=product_ids, categories=category_names, startsAt=stamp(row["starts_at"]), endsAt=stamp(row["ends_at"]) if row["ends_at"] else "0001-01-01T00:00:00Z", automatic=True, active=bool(row["is_active"]), stackable=False))
    for row in tables["discount_codes"]:
        doc["campaigns"].append(dict(id=f"{prefix}-discount-{row['id']}", code=row["code"], name=row["code"], kind="percent" if row["type"] == "percentage" else "fixed", value=int(row["value"]) if row["type"] == "percentage" else money(row["value"]), cap=money(row["max_discount_amount"]), minSubtotal=money(row["min_order_amount"]), limit=int(row["usage_limit"] or 0), startsAt=stamp(row["starts_at"]), endsAt=stamp(row["expires_at"]) if row["expires_at"] else "0001-01-01T00:00:00Z", active=bool(row["is_active"])))

    default_users, by_address = set(), {}
    for row in sorted(tables["addresses"], key=lambda x: x["id"]):
        address = dict(name=row["recipient_name"] or "", phone=canonical_phone(row["recipient_phone"]) or str(row["recipient_phone"] or ""), province=row["province"] or "", city=row["city"] or "", street=row["address"] or "", postal=row["postal_code"] or "")
        by_address[row["id"]] = address
        default = bool(row["is_default"]) and row["user_id"] not in default_users
        if default:
            default_users.add(row["user_id"])
        doc["addresses"].append(dict(id=f"{prefix}-address-{row['id']}", userID=by_user[row["user_id"]]["id"], label=row["title"] or "نشانی", default=default, address=address, createdAt=stamp(row.get("created_at")), updatedAt=stamp(row.get("updated_at"))))

    invoices, order_items, transactions = defaultdict(list), defaultdict(list), defaultdict(list)
    for row in tables["invoices"]:
        invoices[row["order_id"]].append(row)
    for row in tables["order_items"]:
        order_items[row["order_id"]].append(row)
    for row in tables["transactions"]:
        transactions[row["invoice_id"]].append(row)
    for row in tables["orders"]:
        paid_invoices = [v for v in invoices[row["id"]] if v["status"] == "paid"]
        paid = bool(paid_invoices)
        invoice = max(paid_invoices or invoices[row["id"]], key=lambda x: x["id"], default={})
        verified = [v for v in transactions[invoice.get("id")] if v["status"] == "verified"]
        status = {"confirmed": "processing", "delivered": "completed", "shipped": "shipped", "processing": "processing", "cancelled": "canceled", "pending": "processing" if paid else "awaiting_payment"}[row["status"]]
        lines = []
        for line in order_items[row["id"]]:
            p = products[line["product_id"]]
            lines.append(dict(productId=p["id"], variantId=f"{prefix}-variant-{line['product_variant_id']}" if line["product_variant_id"] else f"{prefix}-simple-{line['product_id']}", slug=p["slug"], category=p["category"], name=p["name"], variant=line["variant_display_name"] or "پیش‌فرض", price=money(line["unit_price"]), quantity=int(line["quantity"]), attachments=[], rules=[]))
        subtotal = sum(x["price"] * x["quantity"] for x in lines)
        total, shipping = money(row["final_amount"] if row["final_amount"] is not None else row["total_amount"]), money(row["delivery_fee"])
        doc["orders"].append(dict(id=f"{prefix}-order-{row['id']}", userId=by_user[row["user_id"]]["id"], phone=by_user[row["user_id"]]["phone"], status=status, paymentStatus="paid" if paid else "pending", gateway="legacy", authority="", reference=str(verified[-1].get("gateway_transaction_id") or invoice.get("invoice_number") or "") if paid else "", quote=dict(lines=lines, subtotal=subtotal, discount=max(0, subtotal + shipping - total), shipping=shipping, total=total, campaigns=[], gateways=[], delivery=dict(methodId=f"{prefix}-delivery-{row['delivery_method_id']}", name=next((d["title"] for d in tables["delivery_methods"] if d["id"] == row["delivery_method_id"]), "ارسال"), kind="shipping", fee=shipping)), address=by_address.get(row["delivery_address_id"]) or dict(name=row["customer_name"], phone=canonical_phone(row["customer_phone"]) or str(row["customer_phone"]), province="", city="", street=row["customer_address"] or "", postal=""), createdAt=stamp(row["created_at"]), expiresAt="2000-01-01T00:00:00Z", legacySource=store))

    footer = (root / "branding/resources/js/components/Footer.jsx").read_text()
    href = re.search(r'href="(https://trustseal\.enamad\.ir/[^\"]+)"', footer).group(1)
    src = re.search(r'src="(https://trustseal\.enamad\.ir/[^\"]+)"', footer).group(1)
    code = re.search(r'code="([^\"]+)"', footer).group(1)
    enamad = f'<a href="{html.escape(href, quote=True)}"><img src="{html.escape(src, quote=True)}" code="{html.escape(code, quote=True)}"></a>'
    banners = []
    for row in sorted(tables["hero_slides"], key=lambda x: x["sort_order"]):
        image = media(row["image_path"])
        if not image:
            continue
        target = products.get(row["linkable_id"])
        fallback_query = ""
        if store == "jemehshop":
            title = (row["title"] or "").lower()
            fallback_query = next((query for marker, query in [("gothic", "گاثیک"), ("گاثیک", "گاثیک"), ("شیرو خورشید", "شیرو خورشید"), ("شیر و خورشید", "شیرو خورشید")] if marker in title), "")
        banners.append(dict(id=f"{prefix}-banner-{row['id']}", image=image, mobileImage=image, alt=row["title"] or brand, href=banner_destination(target, doc["categories"], fallback_query), active=bool(row["is_active"])))
    collections = [dict(id=f"{prefix}-collection-{c['id']}", slug=f"selection-{c['id']}", name=c["name"], description=c["description"], image=c["image"], mode="manual", productIds=[p["id"] for p in doc["products"] if p["categoryId"] == c["id"]], active=True, position=i) for i, c in enumerate(doc["categories"])]
    if store == "jemehshop":
        for collection, category in zip(collections, doc["categories"]):
            collection["active"] = category["active"]
    doc["settings"] = dict(revision=1, name=brand, logo=media("images/logo.png"), theme=dict(primary="#6d28d9", accent="#c026d3", darkLogo=True), banners=banners, collections=collections, enamadHtml=enamad, shipping=0, freeShipping=0, modules=dict(discounts=True, wishlist=True, analytics=True, collections=True, attachments=False, support=False), gateways=[], deliveryMethods=[dict(id=f"{prefix}-delivery-{r['id']}", name=r["title"], kind="shipping", carrier=r["title"], fee=money(r["fee"]), enabled=bool(r["is_active"]), minDays=2, maxDays=5) for r in tables["delivery_methods"]])

    discount_products = list(dict.fromkeys(pid for c in doc["campaigns"] if c.get("automatic") and c.get("active") for pid in c.get("products", [])))
    if discount_products:
        doc["settings"]["collections"].insert(0, dict(id=f"{prefix}-amazing", slug="amazing", name="شگفت‌انگیزهای " + brand, description="تخفیف‌های ویژه اکسسوری و تابلو", image=products[next(k for k,v in products.items() if v["id"]==discount_products[0])]["image"], mode="manual", productIds=discount_products, active=True, position=0))
    # Preserve real provider configuration for migration; activation is explicit on localhost.
    gateways = []
    for row in tables.get("payment_gateways", []):
        kind = row["type"]
        if kind not in ("zibal", "zarinpal"):
            warnings.append({"unsupportedGateway": kind, "active": bool(row["is_active"]), "archivedPrivately": True})
            if row["is_active"]:
                raise ValueError("active source gateway has no installed adapter")
            continue
        config = row.get("config") or {}
        if isinstance(config, str):
            config = json.loads(config)
        merchant = config.get("merchant_id") or source.get("privateConfig", {}).get(kind.upper() + "_MERCHANT_ID") or ""
        if merchant in ("zibal", "00000000-0000-4000-8000-000000000001") or config.get("sandbox"):
            merchant = ""
        gateways.append(dict(id=kind, name="زیبال" if kind == "zibal" else "زرین‌پال", enabled=False, sandbox=False, bnpl=False, credential=merchant, policy=dict(mode="all", products=[], variants=[])))
    doc["settings"]["gateways"] = gateways or [dict(id="zibal", name="زیبال", enabled=False, sandbox=False, bnpl=False, policy=dict(mode="all", products=[], variants=[]))]
    doc["settings"]["announcement"] = "خاص بودن یعنی دکوری که هیچ‌جا ندیدی ✌🏼"
    doc["settings"]["description"] = "فروشگاه آنلاین اکسسوری و تابلو با بهترین قیمت"
    socials = [dict(label="اینستاگرام ایلی استور", url="https://instagram.com/iliywstore_"), dict(label="تلگرام ایلی استور", url="https://t.me/iliystore")]
    doc["settings"]["socialLinks"] = socials
    pages = {}
    for file, key, title in [("AboutPage.jsx", "about", "درباره ایلی استور"), ("ContactPage.jsx", "contact", "تماس با ایلی استور"), ("ReturnsPage.jsx", "returns", "شرایط بازگشت کالا"), ("ShippingPage.jsx", "shopping-guide", "ارسال و تحویل سفارش")]:
        text = (root / "branding/resources/js/components" / file).read_text()
        paragraphs = []
        for match in re.finditer(r"<(h1|h2|h3|p)\b[^>]*>(.*?)</\1>", text, re.S):
            body = re.sub(r"<[^>]+>|\{[^}]*\}", "", match.group(2))
            body = " ".join(html.unescape(body).split())
            if body:
                paragraphs.append(body)
        pages[key] = dict(title=title, body="\n\n".join(paragraphs), links=socials if key=="contact" else [])
    if store == "jemehshop":
        doc["settings"]["theme"] = dict(template="jemeh-shop", mode="dark", primary="#bf224a", accent="#fb7185", darkLogo=True)
        doc["settings"]["announcement"] = "جزئیات کوچیک، استایلِ خودت"
        doc["settings"]["description"] = "جمه؛ انتخاب اکسسوری، کفش و شلوار برای استایل خودت"
        socials = [dict(label="اینستاگرام جمه", url="https://instagram.com/jemehshopp"), dict(label="تلگرام جمه", url="https://t.me/jemeh_shop")]
        doc["settings"]["socialLinks"] = socials
        pages["about"]["title"] = "درباره جمه"
        pages["contact"]["title"] = "تماس با جمه"
        pages["contact"]["links"] = socials
        # An old holiday campaign remains in the archive, without a false offer collection.
        now = datetime.now(timezone.utc)
        live_ids = {pid for campaign in doc["campaigns"] if campaign.get("automatic") and campaign.get("active") and datetime.fromisoformat(campaign["startsAt"].replace("Z", "+00:00")) <= now and (campaign["endsAt"].startswith("0001") or datetime.fromisoformat(campaign["endsAt"].replace("Z", "+00:00")) > now) for pid in campaign.get("products", [])}
        if not live_ids:
            doc["settings"]["collections"] = [collection for collection in doc["settings"]["collections"] if collection["slug"] != "amazing"]
    doc["settings"]["contentPages"] = pages
    doc["redirects"] = redirects
    output = root / "normalized.json"
    output.write_text(json.dumps(doc, ensure_ascii=False))
    output.chmod(0o600)
    report = dict(counts={k: len(doc[k]) for k in ["users", "products", "categories", "addresses", "orders", "campaigns", "media"]}, warnings=warnings, rewrittenProductSlugs=len(redirects), sourceRows={k: len(v) for k, v in tables.items()}, archivedBusinessRows={k: len(v) for k, v in raw.items()}, excludedRuntimeRows={k: len(v) for k, v in tables.items() if k in transient}, dynamicProducts=sum(bool(p.get("attributes")) for p in doc["products"]))
    (root / "preparation-report.json").write_text(json.dumps(report, ensure_ascii=False, indent=2))
    print(json.dumps(report, ensure_ascii=False))


if __name__ == "__main__":
    parser = argparse.ArgumentParser()
    parser.add_argument("snapshot", type=Path)
    parser.add_argument("uploads", type=Path)
    parser.add_argument("--store", choices=["iliywstore", "jemehshop"], default="iliywstore")
    args = parser.parse_args()
    prepare(args.snapshot.resolve(), args.uploads.resolve(), args.store)
