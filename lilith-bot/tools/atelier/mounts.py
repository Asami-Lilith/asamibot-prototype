"""Bake wearable layers in local head space, then rotate around the neck."""
from math import sin, cos, radians, sqrt, hypot, atan2, degrees
from pathlib import Path
import json
from PIL import Image, ImageDraw
from rig import Rig
from pose import poses

spec=json.loads(Path(__file__).with_name('mounts.json').read_text())
cards=[0,1,5,6,2]
def blank():
    return Image.new('RGBA',(144,200))

def surface(x,z):
    a,b,c=spec['skull']['radii']
    return -b*sqrt(max(0,1-(x/a)**2-(z/c)**2))

class Head:
    def __init__(self,rig,roll,origin):
        self.rig,self.roll,self.origin=rig,roll,origin
        self.side=rig.view!='front'
        self.rear=rig.view=='rear'

    def point(self,x,y,z):
        a,b,d=self.rig.project('head',x,y,z)
        cx,cy=spec['skull']['center']
        return (cx+a,cy+b),d

    def place(self,im,offset=(0,0)):
        canvas=blank()
        ox,oy=self.origin
        canvas.alpha_composite(im,(ox+offset[0],oy+offset[1]))
        px,py=spec['skull']['pivot']
        return canvas.rotate(self.roll,center=(ox+px,oy+py))

    def ear(self,n,far,cap,color):
        im=Image.new('RGBA',(104,100))
        d=ImageDraw.Draw(im)
        for s in (-1,1):
            def poly(points,k,o=None):
                d.polygon(points,color(k),color(o))
            if n in (3,4):
                (x,y),depth=self.point(21*s,5,1)
                if (depth<0)!=far:continue
                w=s*(6 if self.side else 12)
                poly([(x-3*s,y),(x+w,y-7),(x+5*s,y+3),(x,y+5)],'k3' if n==3 else 'e3','k1' if n==3 else 'e1')
                continue
            if n==0:continue
            kind={1:'cat',2:'rabbit',5:'horn'}[n]
            u,dy,z=spec['ears'][kind]
            u+=2 if cap else 0
            base=surface(u,z)+dy
            (x,y),depth=self.point(s*u,base,z)
            if (depth<0)!=far:continue
            # Far ear sits behind the skull. Tip leans out and slightly back.
            (tx,ty),_=self.point(s*(u+6),base-(13 if n==2 else 10),z-4)
            if self.side and not self.rear:
                tx+=(-4 if far else 4)
                x+=(-5 if far else 4)
            ty=max(7 if self.origin[0]==33 else 0,ty)
            if cap:
                y-=6 if n==1 else 2
                ty=max(ty-6,6 if self.origin[0]==33 else 0)
            if n==1:
                w=7 if self.side else 8
                # Ear base follows the scalp tangent and blends into the locks.
                tx=x+max(-4,min(4,tx-x))
                ty=max(5 if self.origin[0]==33 else 0,min(y-7,ty))
                if self.origin[0]==33:y=max(y,ty+6)
                q=[(x-w,y+4),(x-w+1,y-2),(tx-2,ty+1),(tx-1,ty),
                   (tx+1,ty),(tx+3,ty+3),(x+w-1,y-1),(x+w,y+4)]
                poly(q,'h2' if far else 'h3')
                d.line(q,color('h0'))
                if not self.rear:
                    inner=[(x-w+3,y+2),(tx-1,ty+4),(tx,ty+3),(x+w-3,y+2),
                           (x+1,y+1),(x,y+3)]
                    poly(inner,'r3' if far else 'r4')
                    d.line(inner[:4],color('h1'))
                    d.line([(x-3,y+2),(x,y),(x+1,y+2),(x+3,y+1)],color('h5'))
                if cap:
                    d.line([(x-w,y+4),(x,y+2),(x+w,y+4)],color('h0'))
                else:
                    d.line([(x-w+1,y+4),(x-2,y+2),(x-1,y+4),(x+4,y+2)],color('h3'))
            elif n==2:
                d.ellipse((x-5,ty,x+5,y+6),color('w4'),color('w1'))
                if not self.rear:d.ellipse((x-2,ty+3,x+2,y+3),color('r4'))
            else:
                poly([(x-4,y+4),(tx,ty+5),(tx+2*s,ty),(tx+3*s,ty+7),(x+3,y+6)],'g3','g0')
        return self.place(im)

    def hat(self,n,color):
        im=Image.new('RGBA',(104,100))
        d=ImageDraw.Draw(im)
        rings=[]
        for radius,y,offset in spec['caps'][str(n)]:
            ring=[]
            for a in range(0,360,15):
                x=radius*cos(radians(a));z=radius*.86*sin(radians(a))
                (u,v),depth=self.point(x+offset,y-27+.10*x,z)
                ring.append(((u,v+round(depth*.13)),depth))
            rings.append(ring)
        fabric={7:'j',12:'j',13:'g',14:'w',15:'j'}[n]
        facets=[]
        for i,(lower,upper) in enumerate(zip(rings,rings[1:])):
            for j in range(24):
                q=[lower[j-1],lower[j],upper[j],upper[j-1]]
                depth=sum(z for _,z in q)/4
                shade=2 if i==0 and n!=13 else 3
                shade+=int(q[0][0][0]<42)-int(q[0][0][0]>65)
                facets.append((depth,[p for p,_ in q],shade))
        for _,q,shade in sorted(facets):
            d.polygon(q,color(fabric+str(shade)))
        d.polygon([p for p,_ in rings[-1]],color(fabric+'3'))
        edge=[p for p,z in sorted(rings[0]) if z>=-1]
        d.line(edge,color(fabric+'0'))
        d.line([(x,y-2) for x,y in edge],color('r3' if n==12 else fabric+'2'))
        if n in (7,15):
            (u,v),_=self.point(14,-15,14)
            d.line([(u-2,v+1),(u+2,v-3)],color('g4'),2)
        return self.place(im)

    def jewel(self,n,part,color):
        socket,_=spec['jewels'][n]
        if socket=='none' or (self.rear and socket=='eyes'):return blank()
        if socket=='cap':return self.hat(n,color)
        im=part('jewel',n,self.side)
        xyz=spec['sockets'][socket]
        if self.rear and socket=='temple':xyz=spec['sockets']['back']
        (x,y),_=self.point(*xyz)
        if socket=='eyes':
            if n==23 and self.side:im=im.crop((0,0,47,60))
            # Snap to the pixel artist's eye line after projection.
            target=38 if self.side else 48
            center=38 if self.side and n==3 else 49
            return self.place(im,(max(target-2,min(target+2,x))-center,y-32))
        if socket=='crown':return self.place(im,(x-51,0))
        if socket=='crest':
            # The band wraps the visible hemisphere. Narrow the front crest in profile.
            if self.side:
                im=im.resize((78,166),Image.Resampling.NEAREST)
                return self.place(im,(x-38,0))
            return self.place(im,(x-51,0))
        if n in (19,21):
            if self.side:
                im=im.crop((49,0,103,100))
                return self.place(im,(x-19,0))
            return self.place(im)
        return self.place(im,(x-(55 if self.side else 66),y-(36 if n==6 else 22)))

def bake_mounts(catalog,atlas,part,extra,color,out):
    frames={}
    for index,pose in enumerate(cards):
        frames['card'+str(index)]=Head(Rig.solve(18,15,12),poses[pose][-1],(20,26))
    for name,cfg in catalog.items():
        origin={'hug':(15,86),'rain':(33,34)}.get(cfg['template'],(20,34))
        frames['photo'+name]=Head(Rig.solve(*cfg['angles']),poses[2][-1] if name=='抱熊' else cfg['roll'],origin)
    for name,h in frames.items():
        layers=[h.ear(i,far,cap,color) for cap in (False,True) for far in (True,False) for i in range(6)]
        layers.extend(h.jewel(n,part,color) for n in range(24))
        layers.extend(h.place(part('fringe',n,h.side)) if not h.rear or n in (6,7) else blank() for n in range(24))
        layers.extend(h.place(extra(tag,n)) for tag in ('shape','face') for n in range(5))
        if name.startswith('card'):
            # Left cuff to hand direction, with the grip at the palm.
            ex,ey,u,v=poses[cards[int(name[-1])]][0]
            a,b=u-ex,v-ey
            length=hypot(a,b)
            for n,(gx,gy) in enumerate(spec['grips']):
                im=extra('prop',n)
                angle=0 if n in (1,3) else max(-30,min(30,degrees(atan2(a,b))))
                im=im.rotate(angle,center=(gx,gy))
                canvas=blank()
                canvas.alpha_composite(im,(20+round(u+4*a/length)-gx,26+round(v+4*b/length)-gy))
                layers.append(canvas)
        # Root follows neck and yaw, tips still hang down under gravity.
        for n in range(24):
            hair=part("hair",n,h.side and not h.rear)
            dx,_,_=h.rig.project("head",0,0,-5)
            ox,oy=h.origin
            layer=blank()
            layer.alpha_composite(hair,(ox+dx-1,oy))
            layers.append(layer)
        atlas('mount'+name,layers)
    (out/'mounts.json').write_text(json.dumps(dict(priority=spec['priority'],jewels=spec['jewels'],underCap=spec["ears"]["underCap"],tuckUnder=spec["tuckUnder"]),indent=2)+'\n')
