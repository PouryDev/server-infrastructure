"""Regenerate original lens textures and mock product cards without external assets."""
from pathlib import Path
from math import atan2, cos, exp, hypot, pi, sin
from random import Random
from PIL import Image, ImageDraw, ImageFont, ImageFilter

out = Path(__file__).resolve().parents[1] / "internal/adapter/web/assets/images/lenz"
out.mkdir(parents=True, exist_ok=True)
palette = {
    "olive": ("#7D8855", "#e7e6d5", "MIST OLIVE"),
    "honey": ("#A8703C", "#f0e2d0", "AMBER HONEY"),
    "fog": ("#89969C", "#e6e9e9", "MOON GREY"),
    "sea": ("#557E8A", "#e1e9e7", "COAST BLUE"),
    "hazel": ("#87674D", "#eee1d9", "EARTH HAZEL"),
    "moss": ("#667754", "#e3e7d9", "SOFT MOSS"),
}

def rgb(hex_value):
    return tuple(int(hex_value[i:i+2],16) for i in [1,3,5])

def bound(x):
    return max(0, min(1, x))

font = "/usr/share/fonts/truetype/dejavu/DejaVuSans.ttf"
for idx, (slug, (tone, bg, label)) in enumerate(palette.items()):
    res = 384
    tex = Image.new("RGBA", (res,res))
    pixels = tex.load()
    cr,cg,cb = rgb(tone)
    rng = Random(idx+281)
    phases = [rng.random()*2*pi for _ in range(10)]
    for y in range(res):
        for x in range(res):
            u,v = (x-res/2)/(res*.472), (y-res/2)/(res*.472)
            r = hypot(u,v)
            inner = .352 + .019*sin(atan2(v,u)*16)
            if r < inner or r > 1.012:
                continue
            t = atan2(v,u)
            fibers = sum(sin(t*k + r*(k%9+3)+phases[j])/(1+j*.29)
                         for j,k in enumerate([23,39,61,97,131,157,191,211,271,347]))/6
            noise = rng.uniform(-5,5)
            sunset = exp(-((r-.51)*8.5)**2)
            rim = exp(-((r-.934)*16)**2)
            stripes = 1 + .26*sin(t*19 + r*19) + fibers
            light = 29*stripes - 46*rim - 7 + noise
            alpha = bound((r-inner)*27)*bound((1.012-r)*36)
            alpha *= .86 + .10*sin(t*25+r*27)**2
            tint = (cr+light+sunset*21, cg+light+sunset*9, cb+light-sunset*11)
            pixels[x,y] = (*[round(max(0,min(255,c))) for c in tint], round(alpha*255))
    tex.save(out/f"{slug}-texture.png",optimize=True)

    side = 640
    card = Image.new("RGB",(side,side),rgb(bg)).convert("RGBA")
    grad=Image.new("RGBA",(side,side))
    gp=grad.load()
    for y in range(side):
        for x in range(side):
            v=bound(1-hypot(x-185,y-110)/570)
            gp[x,y]=(255,251,238,int(100*v))
    card=Image.alpha_composite(card,grad)
    shadow=Image.new("RGBA",card.size)
    ds=ImageDraw.Draw(shadow)
    ds.ellipse((111,112,542,529), fill=(51,45,33,50))
    card=Image.alpha_composite(card,shadow.filter(ImageFilter.GaussianBlur(23)))
    d=ImageDraw.Draw(card)
    d.ellipse((94,76,548,530),fill=(255,253,241,160),outline=(255,255,255,230),width=2)
    d.ellipse((115,97,527,509),outline=(95,81,58,66),width=1)
    d.ellipse((130,112,512,494),outline=(147,125,94,63),width=1)
    card.alpha_composite(tex.resize((365,365),getattr(Image, "Resampling", Image).LANCZOS),(139,120))
    d=ImageDraw.Draw(card)
    d.arc((113,95,529,511),204,269,fill=(255,255,255,205),width=4)
    d.arc((101,83,541,523),38,76,fill=(255,255,255,155),width=2)
    d.line((27,40,43,40),fill=(61,61,44),width=1)
    d.line((35,32,35,48),fill=(61,61,44),width=1)
    d.text((604,37),f"0{idx+1} / 06",font=ImageFont.truetype(font,14),fill="#4b463d",anchor="ra")
    d.line((35,562,605,562),fill=(102,97,83,160),width=1)
    d.text((35,584),label,font=ImageFont.truetype(font,22),fill="#302d27")
    d.text((605,589),"LENZ STUDIO",font=ImageFont.truetype(font,13),fill="#4b463d",anchor="ra")
    card.convert("RGB").save(out/f"{slug}.jpg",quality=88,optimize=True)
