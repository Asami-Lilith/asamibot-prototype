from sample import Image,ImageDraw,draw,sleeve,palette
from rig import Rig
import json
from pathlib import Path
from PIL import ImageOps
parts=json.loads(Path(__file__).with_name("parts.json").read_text())

def actor(config,i=0,long=False,overrides=None,wardrobe=None):
    mode=config["template"];angles=config["angles"]
    rig=Rig.solve(*angles)
    seed=9
    p=palette(i,seed);p.update(overrides or {})
    im=Image.new('RGBA',(144,200));d=ImageDraw.Draw(im)
    X,Y=20,34
    ink='#493e54'
    def c(k):return p[k[0]][int(k[1])] if k and len(k)==2 else k
    def pts(a):return [(x+X,y+Y) for x,y in zip(a[::2],a[1::2])]
    def P(k,*a,o=ink):d.polygon(pts(a),c(k),c(o))
    def L(k,*a):d.line(pts(a),c(k))
    def E(k,*a,o=None):d.ellipse(pts(a),c(k),c(o))
    def arm(side,n):
        x,y,z=rig.project("shoulder",side*13,54,0)
        path=config["arms"][n]
        sleeve(d,c,(X+50+x,Y+y-round(z/8)),[a+(X if i%2==0 else Y) for i,a in enumerate(path)],"")
    sit=mode=='sit';hug=mode=='hug';back=mode in ('back','away');rain=mode=='rain';bear=mode=='bear';pair=mode=='pair'
    if rain:X+=13
    E('#dfced0',12,153,89,159)
    if rain:
        X-=14;Y-=1
        L('g1',42,-31,42,-19)
        E('g3',40,-32,44,-28)
        P('r3',-16,9,-10,-5,1,-15,19,-22,42,-26,65,-23,84,-16,96,-5,104,9,91,5,76,9,60,5,44,9,25,5,10,9,-3,5,o='r0')
        P('r4',-12,4,2,-13,24,-22,38,-24,23,-17,14,-6,9,6,-3,3,o=None)
        P('r2',45,-24,69,-20,86,-11,100,5,91,3,77,7,71,-7,60,-18,o=None)
        for x in [10,44,76]:L('r1',42,-25,(42+x)//2,-19,x+(42-x)//6,-7,x,8)
        for x in [-16,10,44,76,104]:E('g3',x-1,8,x+1,10)
        for x,y in [(-10,36),(94,50),(4,106),(105,129),(9,74),(86,98)]:L('#88bacc',x,y,x-2,y+6)
        X+=14;Y+=1
    if sit:
        for x in (17,72):
            P('#936463',x,97,x+5,97,x+4,155,x,155)
        P('#cd9579',9,96,91,96,91,103,9,103)
        L('#f3c09b',10,97,90,97)
    if hug:Y+=52
    def part(target,name,offset=(0,0)):
        spec=parts[name]
        x,y,_=rig.project(spec['joint'],*spec['anchor'])
        x+=offset[0]+spec['origin'][0]
        y+=offset[1]+spec['origin'][1]
        brush=ImageDraw.Draw(target)
        for kind,fill,edge,coords in spec['layers']:
            points=[(x+a,y+b) for a,b in zip(coords[::2],coords[1::2])]
            if kind=='line':brush.line(points,c(fill))
            elif kind=='polygon':brush.polygon(points,c(fill),c(edge))
            else:raise ValueError(kind)
    if long:part(im,config.get("hair","long"),(X,Y))
    def leg(u,v,x,y):
        P('k3',u-5,v-3,u+5,v-3,u+4,v+5,u-5,v+5,o='k1')
        P('j2',u-5,v+2,u+4,v+2,x+3,y,x-4,y)
        L('j4',u-4,v+4,u+3,v+4)
        L('j3',u-2,v+7,x-2,y-5)
        if back:
            P(ink,x-4,y-3,x+3,y-3,x+4,y,x+10,y+2,x+10,y+5,x-4,y+5)
            L('j4',x+4,y+2,x+8,y+3);L('r3',x-2,y-1,x+3,y-1);return
        P(ink,x-4,y-3,x+3,y-3,x+3,y+5,x-12,y+5,x-12,y+2,x-6,y)
        L('j4',x-10,y+2,x-6,y+1,x-4,y+1)
        L('r3',x-4,y-1,x+1,y-1)
    if sit:
        leg(21,102,14,134);leg(35,104,38,137)
    elif not hug:
        for n,(u,x,y) in enumerate(config["legs"]):
            dx,_,_=rig.project("hip",(-1 if not n else 1)*7,0,0)
            u=round((u+51+(-1 if not n else 1)*abs(dx))/2)
            P('k3',u-6,94,u+6,94,u+4,120,u-5,120,o='k1')
            L('k2',u-4,102,u+4,103)
            leg(u,118,x,y)
    if pair:arm(-1,0)
    if rain:arm(-1,0)
    if not (sit or hug):
        P('r2',37,74,64,74,80,99,62,104,40,104,26,99)
        for t in range(28,75,9):
            y=102-abs(t-49)//6
            P('r3',40+(t-28)//2,79,t,y,t+6,y,o=None)
            L('r1',40+(t-28)//2,81,t,y)
            L('w4',t,y-2,t+6,y-2)
    # fitted jacket with offset seam and shoulder slope
    P('k3',42,38,55,38,56,51,43,54,o='k1')
    P('j3',46,47,57,47,65,54,63,74,69,89,46,91,32,85,37,70,36,57)
    P('j2',58,55,63,67,61,77,66,87,51,89,55,72,o=None)
    if back:
        P('w3',43,46,58,47,66,53,60,66,39,61,35,52,o='w1')
        L('j3',37,53,41,59,59,63,64,53)
        L('j1',43,67,45,81,40,86)
        arm(1,0)
    else:
        seam=48 if bear else 37
        P('w3',seam,51,54,49,seam+3,72,seam,80,o='w1')
        P('w4',44,46,seam+2,53,55,46,63,51,seam+6,62,seam,56,36,56,o='w1')
        L('j2',59,51,seam+6,59,seam+2,54)
        L('j4',seam+5,63,seam+5,85)
        for y in (69,76,83):E('g4',seam+7,y,seam+8,y+1)
        P('r3',seam-4,53,seam+2,56,seam+9,53,seam+8,60,seam+2,58,seam-4,61,o='r0')
    if wardrobe:wardrobe(d,c,X,Y)
    if sit:
        P('r3',39,74,60,77,69,91,66,97,40,101,16,105,12,96,19,88,o='r0')
        for x in (16,24,33,42):L('r1',54,80,x+3,91,x,101)
        L('w4',15,100,39,97,65,95)
        arm(1,0)
    if hug:
        P('r2',24,74,56,72,69,91,67,102,23,102,o='r0')
        for u,x in [(20,32),(32,45)]:
            leg(u,65,x,98)
            P('r3',u-6,69,u-5,59,u,56,u+5,57,59,83,64,99,u+8,99,o='r0')
            L('r1',u+3,63,u+14,94)
            L('w4',u-4,60,u+6,96)
        for x in (27,40):
            P('j2',x,91,x+3,98,x+3,103,x-10,103,x-10,100,x-4,98)
            L('r3',x-4,98,x+1,96)
        arm(1,0)
    if rain:
        L('j0',28,-2,19,79,22,83,26,82,27,78)
        L('g4',29,-2,20,79)
        arm(1,1)
    if pair:arm(1,1)
    if bear:
        arm(-1,0)
        for x in (36,58):E('#ae735a',x-5,56,x+5,66,o='#714755')
        E('#c88762',35,72,59,95,o='#714755')
        E('#ffe0ae',40,76,54,93)
        E('#dc9c72',32,58,62,79,o='#714755')
        E('#ffe0ae',42,69,52,76)
        for x in (40,53):E(ink,x,67,x+1,69);E('#d3966b',x-5,89,x+4,98,o='#714755')
        E(ink,45,70,48,72)
        arm(1,1)
    rig.collar(im,(X+50,Y+47),c)
    if rig.view=='front':
        head=draw(i,seed,0,overrides or {},head_only=True,wardrobe=wardrobe,pose=2 if bear else 0)
        if back:head=head.rotate(5,center=(51,43))
    else:
        head=Image.new('RGBA',(104,166));old=d;d=ImageDraw.Draw(head);X=Y=0
        E('h3',28,7,74,47,o='h0')
        P('k3',32,23,54,19,57,37,45,44,36,43,33,39,29,36,32,33,o='#bd8880')
        E('e0',35,29,40,35);E('e3',36,31,39,35);L('w5',36,30,37,30)
        L(ink,33,28,40,28,41,29);L('r4',37,37,41,37);L('#ab6967',33,39,35,39)
        P('h3',27,31,27,23,32,15,43,8,56,7,67,12,74,21,76,34,74,40,79,43,68,46,56,44,51,38,53,28,50,25,48,36,44,41,45,34,43,23,38,26,34,26,37,21,31,27,o='h1')
        E('k2',51,30,55,35,o='#bf8582')
        P('h2',59,23,64,35,71,40,66,40,70,43,58,41,56,35,o=None)
        L('h1',63,21,67,34,73,38);L('h2',44,15,41,21,37,24)
        L('h4',33,18,39,15,46,14);L('h5',50,14,55,15);L('h4',58,16,64,19)
        d=old;X=33 if rain else 20;Y=86 if hug else 34

    if rig.view=='rear':
        head=Image.new('RGBA',(104,166));old=d;d=ImageDraw.Draw(head);X=Y=0
        E('h3',27,7,74,48,o='h0')
        P('h3',28,25,30,41,26,45,34,44,40,49,51,46,61,49,72,44,78,45,74,38,74,25,o=None)
        P('h2',28,30,33,39,40,43,37,34,44,43,58,44,66,39,72,31,73,40,77,45,69,44,60,49,49,46,40,49,33,44,26,45,30,40,o=None)
        L('h1',29,34,30,41,26,45,34,44,40,49,51,46,61,49,69,44)
        L('h4',32,21,41,17,49,16);L('h5',36,19,41,18);L('h4',52,16,58,17,67,21)
        L('h2',44,12,39,22,40,30);L('h2',58,12,63,24,62,33)
        d=old;X=33 if rain else 20;Y=86 if hug else 34
    if rig.view!='front' and wardrobe is None:
        for ornament in config.get('ornaments',['bow' if rig.view=='rear' else 'star']):
            part(head,ornament)
    if rig.view!="front":
        head=head.rotate(config["roll"],center=(51,43))
    im.alpha_composite(head,(X-(5 if hug else 0),Y))

    return im

if __name__=='__main__':
    root=Path(__file__).resolve().parent
    catalog=json.loads((root/'poses.json').read_text())
    out=root/'../../internal/arcade/snow'
    markers={k:[(1+6*n+j,0,0) for j in range(6)] for n,k in enumerate('hjrwkegum')}
    preview=Image.new('RGB',(144*4,400),'#faf4ef')
    for n,(name,conf) in enumerate(catalog.items()):
        for long in (0,1):
            a=actor(conf,0,long,markers)
            a.save(out/f'{name}{long}.png')
        a=actor(conf,[0,4,1,0,4,3,2][n%7],n!=3)
        if name=="碰拳":a=ImageOps.mirror(a)
        preview.paste(a,(144*(n%4)+(21 if name=="碰拳" else 0),200*(n//4)),a)
    a=actor(catalog["碰拳"],0,False)
    preview.paste(a,(144*3-21,200),a)
    preview.resize((1152,800),0).save(root/'preview.png')
