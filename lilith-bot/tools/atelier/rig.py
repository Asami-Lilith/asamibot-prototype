from dataclasses import dataclass
from math import radians, sin, cos
from PIL import ImageDraw

def follow(parent,target,limit):
    delta=(target-parent+180)%360-180
    return parent+max(-limit,min(limit,delta))

@dataclass(frozen=True)
class Rig:
    hip:float
    shoulder:float
    head:float

    @classmethod
    def solve(cls,hip,shoulder,head):
        s=follow(hip,shoulder,30)
        return cls(hip,s,follow(s,head,55))

    @property
    def view(self):
        a=abs((self.head+180)%360-180)
        return 'front' if a<42 else 'profile' if a<116 else 'rear'

    def project(self,joint,x,y,z):
        a=radians(getattr(self,joint))
        return (round(x*cos(a)-z*sin(a)),round(y),z*cos(a)+x*sin(a))

    # Two elliptical rings form the collar. Sort facets back to front.
    def collar(self,im,origin,c):
        draw=ImageDraw.Draw(im)
        def point(n,r,y):
            a=radians(n*15)
            x,v,z=self.project('shoulder',r*sin(a),y+max(0,cos(a))*2,r*.65*cos(a))
            return ((origin[0]+x,origin[1]+v),z)
        faces=[]
        for n in range(24):
            q=[point(n,8,0),point(n+1,8,0),point(n+1,15,6),point(n,15,6)]
            faces.append((sum(z for _,z in q),[p for p,_ in q]))
        for depth,q in sorted(faces):
            draw.polygon(q,c('w4' if depth>24 else 'w2'))
            draw.line(q[2:],c('j1'))
