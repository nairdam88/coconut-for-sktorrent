# Makes every logo file from original.tiff, the drawing, which is not in the repository. Run: python3 -I make.py
import os
from collections import deque
from PIL import Image, ImageFilter
os.chdir(os.path.dirname(os.path.abspath(__file__)))
src=Image.open("original.tiff").convert("RGB"); W,H=src.size; p=src.load()
# the white background, reached from the edges, becomes transparent
light=lambda x,y: min(p[x,y])>200
bg=Image.new("L",(W,H),0); m=bg.load(); q=deque()
for x in range(W):
    for y in (0,H-1): q.append((x,y))
for y in range(H):
    for x in (0,W-1): q.append((x,y))
while q:
    x,y=q.popleft()
    if 0<=x<W and 0<=y<H and not m[x,y] and light(x,y):
        m[x,y]=255; q.extend(((x+1,y),(x-1,y),(x,y+1),(x,y-1)))
alpha=bg.filter(ImageFilter.MaxFilter(3)).point(lambda v:255-v).filter(ImageFilter.GaussianBlur(.7))
scene=src.convert("RGBA"); scene.putalpha(alpha); scene=scene.crop(alpha.getbbox())
scene.save("scene.png",optimize=True)
# square icon: only the dog, on a flat sunny colour
full=src.convert("RGBA"); full.putalpha(alpha)
dog=full.crop((60,80,985,935)); dog.paste((0,0,0,0),(860,0,925,240)); dog=dog.crop(dog.getchannel("A").getbbox())
S=1024; ico=Image.new("RGBA",(S,S),"#ffd45e"); w=900; d=dog.resize((w,round(dog.height*w/dog.width)),Image.LANCZOS)
ico.alpha_composite(d,((S-w)//2,(S-d.height)//2)); ico=ico.convert("RGB")
for n in (1024,512,256,64): ico.resize((n,n),Image.LANCZOS).save(f"icon-{n}.png",optimize=True)
# banner: scene and name
word=Image.open("wordmark.png").convert("RGBA"); sc=scene.resize((900,round(scene.height*900/scene.width)),Image.LANCZOS)
word=word.resize((word.width*5//4,word.height*5//4),Image.NEAREST)
b=Image.new("RGBA",(900+50+word.width,max(sc.height,word.height)),(0,0,0,0))
b.alpha_composite(sc,(0,(b.height-sc.height)//2)); b.alpha_composite(word,(950,(b.height-word.height)//2)); b.save("banner.png",optimize=True)
# header of the README: the banner on the yellow of the settings page
h=Image.new("RGBA",(2000,680),"#ffd45e"); h.alpha_composite(b,((2000-b.width)//2,(680-b.height)//2))
h.convert("RGB").quantize(200,method=Image.MEDIANCUT,dither=Image.Dither.NONE).save("header.png",optimize=True)
