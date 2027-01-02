from pose import poses,sleeve
from PIL import Image,ImageDraw,ImageFont
import math,random,colorsys
from dataclasses import dataclass
@dataclass
class Part:
    kind:str
    anchor:str
    color:str
    tilt:int=0
styles=[('Sakura',350,24,84,205,26,30,348),('Lagoon',210,24,88,172,32,39,32),('Mulberry',264,33,65,336,35,31,18),('Apricot',24,53,75,218,37,43,10),('Lilac',253,30,80,261,25,45,175),('Cocoa',12,28,44,22,32,60,355)]
def palette(i,seed):
    r=random.Random(seed)
    _,h,s,l,a,b,c,d=styles[i]
    def tone(h,s,l):
        h+=r.uniform(-12,12);s+=r.uniform(-7,7);l+=r.uniform(-7,7)
        return [tuple(round(v*255) for v in colorsys.hls_to_rgb(((h+shift)%360)/360,min(97,max(12,L))/100,S/100)) for shift,L,S in [(-16,l*.48,s*.72),(-12,l*.70,s),(-6,l*.87,s),(0,l,s),(6,l+10,s+4),(12,l+20,s+7)]]
    p=dict(h=tone(h,s,l),j=tone(a,b,c),r=tone(d,65,68),w=tone(26,36,93),k=tone(12,76,91),e=tone(a+3,55,57),g=tone(39,72,69))
    p["u"]=p["j"];p["m"]=p["r"];return p
def draw(i,seed,look=0,overrides={},guide=False,pose=0,view=0,head_only=False,wardrobe=None):
    pal=palette(i,seed);pal.update(overrides)
    im=Image.new('RGBA',(104,166));ctx=ImageDraw.Draw(im)
    def col(k):return pal[k[0]][int(k[1])] if k and len(k)==2 else k
    def poly(f,p,o=None):ctx.polygon(list(zip(p[::2],p[1::2])),fill=col(f),outline=col(o))
    def line(f,*p):ctx.line(p,col(f))
    def oval(f,*p,o=None):ctx.ellipse(p,col(f),outline=col(o))
    # orthographic rig, yaw around vertical, pitch and roll for head attachments
    def project(x,y,z,head=False):
        a=-.24 if head else -.34
        u=x*math.cos(a)+z*math.sin(a);v=y
        if head:u,v=u*.998-v*.065,v*.998+u*.065
        return round(52+u),round((26 if head else 0)+v)
    joints={n:project(*v) for n,v in dict(neck=(0,46,0),hip=(2,87,0),ls=(-13,52,0),rs=(13,52,0),le=(-18,72,0),re=(16,74,0),lh=(-19,91,4),rh=(4,63,15),lk=(-6,119,2),rk=(7,119,-3),lf=(-9,151,3),rf=(10,151,-3)).items()}
    joints.update({n:project(*v,True) for n,v in dict(temple=(17,-2,10),crown=(0,-11,0),ear=(20,5,0),part=(4,-17,9)).items()})
    if guide:
        for chain in ['lh le ls neck rs re rh','neck hip lk lf','hip rk rf']:
            ctx.line([joints[n] for n in chain.split()], '#8cabc1',2)
        oval(None,31,6,73,46,o='#8cabc1')
        for x,y in joints.values():oval('#da8080',x-1,y-1,x+1,y+1)
        return im
    ink='#493e54';light='#fff9f2'
    oval('#dacdd0',26,155,80,159)
    # hair behind
    if look and wardrobe is None:
        poly('h2',[32,21,74,18,78,42,85,57,93,63,87,64,82,61,90,76,96,78,91,81,83,79,87,87,80,84,72,73,72,85,33,76,22,70,18,63,23,66,27,57,22,59,28,45],'h0')
        poly('h1',[35,27,72,34,77,58,85,73,78,69,82,77,51,70,26,69,33,61])
        poly('h3',[65,29,75,32,78,47,86,60,80,56,86,69,91,76,85,73,76,61])
        line('h4',74,40,77,51,82,59)
    # legs and loafers
    left,right,L,R,roll=poses[pose]
    for root,(u,v,x,y) in [(60,R),(44,L)]:
        poly('k3',[root-6,94,root+6,94,u+4,v+1,u-4,v+1],'k1')
        poly('k2',[root-5,98,root+5,98,(root+u)//2+3,110,(root+u)//2-4,108,u-4,v])
        def leg(t):return round(u+(x-u)*t),round(v+(y-v)*t)
        a,b=leg(.33);m,n=leg(.94)
        width=round(4*math.hypot(x-u,y-v)/(y-v))
        poly('j2',[u-width,v,u+width,v,a+width,b,x+width-1,y,x-width+1,y,a-width,b],ink)
        line('j4',u-3,v+2,u+3,v+2)
        line('j3',u-2,v+4,m-1,n)
        lift=4 if y<145 else 0
        poly(ink,[x-4,y-4,x+3,y-4,x+4,y+5,x-10,y+5+lift,x-10,y+2+lift,x-5,y-1])
        line('j4',x-8,y+2+lift,x-5,y+1+lift,x-2,y+1)
        line('r3',x-4,y-2,x+1,y-2)
        line('j2',x-9,y+4+lift,x+2,y+4)
    if pose not in (2,3,7):sleeve(ctx,col,(38,54),left,'')
    # skirt
    skirt=['r','j','w'][look]
    def S(n):return skirt+str(n)
    poly(S(2),[35,74,67,74,73,88,82,99,70,104,55,105,40,104,22,100,30,87],ink)
    for x,t in [(35,25),(40,34),(46,44),(52,55),(58,66),(64,76)]:
        y=103-abs(t-50)//7
        poly(S(3),[x,78,t,y-1,t+5,y-1,t+3,y-6])
        line(S(1),x,83,t-1,y)
        line('w4',t,y-2,t+4,y-2)
    # neck, blouse, relaxed sleeve
    poly('k3',[47,39,56,40,56,48,63,51,49,61,40,50,46,48],'k1')
    poly('k2',[47,42,55,42,55,46,47,48])
    poly('w3',[40,48,49,54,57,48,66,52,63,78,34,78,34,52],'w1')
    line('w2',48,60,48,76)
    if look==2:
        poly('w3',[40,49,43,48,44,71,56,71,60,49,64,51,61,78,72,96,67,99,43,100,30,96,39,77],'w1')
        for x in range(34,69,6):oval('w4',x-3,95,x+3,99)
        line('r2',37,79,60,79)
        line('w2',44,84,41,95)
    else:
        poly('j3',[39,49,44,52,43,72,40,91,29,88,35,68],ink)
        poly('j3',[56,50,65,51,69,74,76,93,55,91,53,79],ink)
        poly('j2',[60,62,64,79,70,91,55,89])
        line('j4',56,57,55,80,57,90)
        for y in (71,78,85):oval('g4',57,y,58,y+1)
    if look==1:
        poly('j3',[46,46,35,49,21,68,32,72,48,58,72,72,81,68,68,50,56,46,49,52],ink)
        line('g3',24,67,32,69,47,56,72,69,78,67)
    else:
        poly('w4',[43,46,49,53,56,46,63,50,52,62,48,56,43,61,36,50],'w1')
        line('j3',39,50,43,57,48,54,53,58,60,50)
    def ornament(part):
        x,y=joints[part.anchor];f=part.color
        def P(c,p,o=None):
            pts=[]
            for a,b in zip(p[::2],p[1::2]):pts.extend([x+a,y+b+round(a*part.tilt/10)])
            poly(c,pts,o)
        if part.kind=='bow':
            P(f+'3',[-1,0,-6,12,-2,10,0,5,3,12,6,11,1,0],f+'1')
            P(f+'3',[-8,-4,0,-1,7,-4,8,3,0,1,-7,4],f+'0')
            oval('g4',x-1,y-1,x+1,y+1,o='g1')
        if part.kind=='pin':
            P(f+'4',[0,-5,1,-1,5,0,1,1,0,5,-1,1,-5,0,-1,-1],f+'2')
            line(light,x-1,y,x+1,y)
        if part.kind=='beret':
            P('u2',[-26,7,-29,4,-29,-2,-24,-7,-14,-10,1,-12,14,-10,22,-6,24,0,21,9,8,4,-6,3],ink)
            P('u3',[-28,3,-27,-2,-22,-6,-10,-10,4,-11,15,-8,21,-4,13,-2,0,-3,-15,0])
            P('u4',[-18,-4,-9,-8,2,-8,-12,-5])
            P('u1',[-24,7,-17,3,-7,1,9,1,22,5,21,9,6,4,-6,4,-18,7,-22,10],ink)
            P(f+'3',[12,2,19,-5,17,3])
    if wardrobe:wardrobe(ctx,col)
    joints['collar']=(48,56)
    ornament(Part('bow','collar','m',1))
    if pose in (2,3,7):sleeve(ctx,col,(37,54),left,'')
    sleeve(ctx,col,(65,54),right,{1:'wave',4:'peace'}.get(pose,''))
    body=im
    im=Image.new('RGBA',body.size);ctx=ImageDraw.Draw(im)
    # bob silhouette and curved cheeks
    poly('h2',[27,28,29,19,37,11,50,7,64,10,74,19,77,31,76,39,80,43,75,43,78,46,69,49,60,47,54,43,43,47,30,46,25,42,29,42,25,38],'h0')
    oval('k3',31,13,64,43,o='#ba807c')
    poly('k3',[32,27,34,37,38,41,45,44,51,44,59,41,64,36,65,25])
    line('#bb8780',33,35,35,39,39,42,45,44,51,44,59,41,63,37)
    if view==1:
        oval('k3',35,17,67,43,o='#ba807c')
        poly('k3',[34,25,64,25,62,38,57,42,49,43,42,41,36,36])
    if view==2:
        poly('h2',[52,20,69,21,67,41,54,45,49,41,53,35],'h1')
        oval('k2',52,32,56,36,o='#bd8880')
    for x,y in [[(40,30),(55,31)],[(43,31),(58,31)],[(41,31)]][view]:
        oval(light,x-3,y-1,x+3,y+5)
        oval('e0',x-3,y-1,x+2,y+5)
        oval('e3',x-2,y+1,x+1,y+5)
        line('e5',x-1,y+4,x+1,y+4)
        line(ink,x-4,y,x-2,y-2,x+2,y-2,x+3,y-1)
        line(ink,x-3,y-1,x+2,y-1)
        line(light,x-2,y,x-1,y)
        line('#f6a6a4',x-3,y+7,x+1,y+7)
    lip=[46,49,37][view];line('#b87778',lip,39,lip+2,39-int(pose in (1,4)))
    # swept fringe, tapering clumps
    poly('h3',[27,31,27,23,30,16,36,10,45,7,56,7,65,10,72,16,75,25,74,36,76,41,72,40,70,44,65,45,61,43,65,41,66,31,63,25,64,36,61,39,61,30,56,23,55,19,53,24,49,28,45,29,48,25,49,20,45,25,40,27,37,27,41,23,36,26,34,33,35,40,39,44,33,43,29,39,30,31],'h1')
    poly('h2',[28,26,32,18,31,26,30,36,34,42,30,39,28,35])
    poly('h2',[68,22,73,27,72,36,74,39,71,38,68,43,64,43,68,38])
    line('h2',36,26,42,21,45,16)
    line('h2',53,16,51,23,48,26)
    line('h2',59,17,61,22,66,27)
    line('h4',37,13,42,10,49,9)
    for x,y,w in [(32,20,2),(35,18,4),(41,17,2),(45,16,3),(58,16,2),(62,17,5),(68,20,2),(31,32,1),(69,31,2)]:
        line('h4',x,y,x+w,y-1)
        line('h5',x,y-1,x+w//2,y-1)
    if look==1:
        poly('h3',[34,26,39,17,55,15,59,22,54,20,49,24,42,26,37,26])
        line('h2',34,27,40,26,47,23,52,19)
        line('h2',42,26,48,25,53,21)
        line('h4',39,23,45,20)
    if look==2:
        poly('h3',[35,26,38,18,56,18,60,27,54,26,53,23,52,27,44,27,44,24,42,26])
        line('h2',37,26,42,26,44,23)
        line('h2',45,27,52,27,53,21)
        line('h2',55,26,59,27)
    if wardrobe is None and look==1:ornament(Part('beret','crown','r',2))
    if wardrobe is None and look==2:
        for x in range(34,73,5):
            y=round(8+(x-51)**2*.025)
            oval('w4',x-3,y-3,x+3,y+3,o='w2')
        ornament(Part('bow','ear','r',-3))
    elif wardrobe is None:ornament(Part('pin','temple','g'))
    # edge of near-side lock in front of cheek
    poly('h2',[63,29,67,33,66,39,61,43,64,37])
    line('h1',63,31,63,38,60,41)
    if view==2:
        poly('h3',[49,20,62,17,65,34,60,42,56,44,58,38,58,29,53,27,51,38,47,41,49,36,48,27])
        line('h1',49,24,48,32,47,40)
        line('h2',56,23,60,31,59,38)
        line('h4',53,23,55,25)
        if look!=2:ornament(Part('pin','temple','g'))
    head=im.rotate(roll,center=(51,43))
    if head.getbbox()[1]==0: head=Image.new('RGBA',body.size);head.alpha_composite(im.rotate(roll,center=(51,43)),(0,3))
    if head_only:return head
    body.alpha_composite(head)
    return body
