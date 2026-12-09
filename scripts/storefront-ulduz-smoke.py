#!/usr/bin/env python3
"""Opt-in local Ulduz QA. Creates a labeled demo order, review and return.
Refuses live sessions and contacts only the local nginx edge.
"""
import http.cookiejar,json,pathlib,urllib.request,urllib.error,uuid
HOST='ulduz.localhost'
class Client:
 def __init__(self):
  self.csrf='';self.http=urllib.request.build_opener(urllib.request.ProxyHandler({}),urllib.request.HTTPCookieProcessor(http.cookiejar.CookieJar()))
 def request(self,path,data=None,method=None,kind='application/json'):
  raw=json.dumps(data).encode() if isinstance(data,(dict,list)) else data
  req=urllib.request.Request('http://127.0.0.1'+path,data=raw,method=method,headers={'Host':HOST,'Origin':'http://'+HOST,'Content-Type':kind,'X-CSRF-Token':self.csrf})
  try:
   with self.http.open(req,timeout=20) as r:payload=r.read();status=r.status;ct=r.headers.get('Content-Type','')
  except urllib.error.HTTPError as r:payload=r.read();status=r.status;ct=r.headers.get('Content-Type','')
  return status,json.loads(payload) if 'json' in ct else payload
 def expect(self,status,path,data=None,method=None):
  actual,out=self.request(path,data,method);assert actual==status,(path,actual,out if not isinstance(out,bytes) else f'{len(out)} response bytes');return out
 def login(self,phone):
  assert self.expect(200,'/api/session')['demo']
  otp=self.expect(200,'/api/auth/otp',{'phone':phone})
  session=self.expect(200,'/api/auth/login',{'phone':phone,'code':otp['demoCode'],'password':''});self.csrf=session['csrf'];return session['user']
report={'host':HOST,'checks':[]}
def passed(s):report['checks'].append(s)
guest=Client();config=guest.expect(200,'/api/storefront');settings=config['settings'];assert settings['name']=='اولدوز گالری' and settings['theme']['template']=='ulduz-gallery';assert all(settings['modules'].values());passed('all six modules and Ulduz theme in public projection')
for path in ['/','/shop','/search?q=shirt','/categories','/brands','/collections/all','/collections/everyday','/collections/cozy','/collections/layers','/flashsales','/outlet','/blog','/blog/cream-and-burgundy','/pages/about','/pages/contact','/pages/shopping-guide','/account','/seller','/admin','/order','/checkout','/healthz','/readyz','/sitemap.xml','/robots.txt']:
 guest.expect(200,path)
passed('25 public, panel, health and SEO routes')
products=guest.expect(200,'/api/products');assert len(products)==12 and sum(len(p['variants']) for p in products)==48
for p in products:
 guest.expect(200,'/products/'+p['slug'])
 for img in p['images']:guest.expect(200,img)
passed('12 products, 48 variants and product media')
seller=Client();assert seller.login('+989120000201')['role']=='seller'
admin=Client();assert admin.login('+989120000202')['role']=='admin'
customer=Client();phone='+989'+str(100000000+uuid.uuid4().int%899999999);assert customer.login(phone)['role']=='customer'
customer.expect(403,'/api/seller/settings');passed('local OTP, seller/admin/customer role separation')
product_id=products[0]['id']
customer.expect(200,'/api/account/wishlist',{'productIds':[product_id]})
assert product_id in customer.expect(200,'/api/account/wishlist')
customer.expect(200,'/api/account/wishlist',{'productIds':[]})
passed('authenticated wishlist save, reload and removal')

attachment_product=next(item for item in products if item['slug']=='essential-tee')
attachment_variant=next(v for v in attachment_product['variants'] if v['stock']>0)
photo=(pathlib.Path(__file__).resolve().parents[1]/'storefront/internal/adapter/web/assets/images/ulduz-campaign.jpg').read_bytes()
boundary='ulduz-'+uuid.uuid4().hex
parts=[]
for key,value in {'productId':attachment_product['id'],'variantId':attachment_variant['id'],'ruleId':'design'}.items():
 parts.append(('--'+boundary+'\r\nContent-Disposition: form-data; name="'+key+'"\r\n\r\n'+value+'\r\n').encode())
parts.append(('--'+boundary+'\r\nContent-Disposition: form-data; name="file"; filename="ulduz-local-test.jpg"\r\nContent-Type: image/jpeg\r\n\r\n').encode()+photo+b'\r\n')
parts.append(('--'+boundary+'--\r\n').encode())
status,uploaded=customer.request('/api/uploads',b''.join(parts),kind='multipart/form-data; boundary='+boundary)
assert status==201,(status,uploaded)
assert customer.expect(200,'/api/uploads/'+uploaded['id'])==photo
outsider=Client();outsider.login('+989'+str(100000000+uuid.uuid4().int%899999999))
outsider.expect(403,'/api/uploads/'+uploaded['id'])
customer.expect(200,'/api/quote',{'lines':[{'productId':attachment_product['id'],'variantId':attachment_variant['id'],'quantity':1,'attachments':[uploaded['id']]}]})
passed('private per-item attachment upload, quoting and ownership')


p=next(p for p in products if p['slug']=='floral-sweatshirt');variant=next(v for v in p['variants'] if v['stock']>0);stock=variant['stock'];line={'productId':p['id'],'variantId':variant['id'],'quantity':1,'attachments':[]}
customer.expect(200,'/api/account/profile',{'name':'مشتری تست اولدوز'})
quote=customer.expect(200,'/api/quote',{'lines':[line],'code':'ULDUZ10'});assert quote['discount']>0
passed('first purchase discount and authoritative quote')
address={'name':'تست محلی اولدوز','phone':phone,'province':'تهران','city':'تهران','street':'نشانی آزمایشی اولدوز، خیابان نمونه، پلاک ۱','postal':'1234567890'}
checkout={'lines':[line],'code':'ULDUZ10','gateway':'demo','key':str(uuid.uuid4()),'address':address,'customerNote':'تست محلی امکانات اولدوز؛ بدون ارسال واقعی'}
out=customer.expect(201,'/api/checkout',checkout);order=out['order'];oid=order['id'];assert customer.expect(201,'/api/checkout',checkout)['order']['id']==oid
customer.expect(200,'/api/payment/demo/'+oid,{});customer.expect(200,'/api/payment/demo/'+oid,{})
paid=customer.expect(200,'/api/orders/'+oid);assert paid['paymentStatus']=='paid'
fresh=guest.expect(200,'/api/products/'+p['slug']);assert next(v for v in fresh['variants'] if v['id']==variant['id'])['stock']==stock-1
passed('demo checkout, replay protection, payment and exact inventory movement')
seller.expect(200,'/api/seller/orders/'+oid+'/shipment',{'carrier':'پست آزمایشی','trackingCode':'ULDUZ-LOCAL-TEST','note':'صرفا تست محلی'})
seller.expect(200,'/api/seller/orders/'+oid,{'status':'completed'})
customer.expect(201,'/api/reviews',{'productId':p['id'],'rating':5,'title':'تست خرید اولدوز','body':'این دیدگاه صرفاً برای بررسی نسخه آزمایشی ثبت شده است.'})
reviews=seller.expect(200,'/api/seller/reviews');review=next(r for r in reviews if r['productId']==p['id'] and r['status']=='pending');seller.expect(200,'/api/seller/reviews/'+review['id'],{'status':'published'})
customer.expect(201,'/api/customer/returns',{'orderId':oid,'reason':'درخواست نمونه برای بررسی بازگشت کالا در نسخه محلی'})
for state in ['approved','received','closed']:seller.expect(200,'/api/seller/returns/'+oid,{'status':state,'note':'تست محلی بدون بازپرداخت بانکی'})
passed('fulfillment, tracking, verified review moderation and return lifecycle')
report.update(status='passed',order=oid,seller='09120000201',admin='09120000202',customer=phone)
print(json.dumps(report,ensure_ascii=False,indent=2))
