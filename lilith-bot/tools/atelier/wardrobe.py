"""Bake material masks independently. No cartesian product of costume parts."""
from bake import actor, Image, ImageDraw, Path, json, draw
from pose import poses
root=Path(__file__).resolve().parent
out=root/'../../internal/arcade/snow'
markers={k:[(1+6*n+j,0,0) for j in range(6)] for n,k in enumerate('hjrwkegum')}
def color(k):return markers[k[0]][int(k[1])] if k else None

def brush(d,c,x=0,y=0):
    def pts(a):return [(x+i,y+j) for i,j in zip(a[::2],a[1::2])]
    def P(k,*a,o=None):d.polygon(pts(a),c(k),c(o))
    def L(k,*a):d.line(pts(a),c(k))
    def E(k,*a,o=None):d.ellipse(pts(a),c(k),c(o))
    return P,L,E

def clothes(n,side):
    def paint(d,c,x=0,y=0):
        P,L,E=brush(d,c,x,y)
        if n>=8:return collection(n,P,L,E)
        if n==0:
            P('j2',35,52,44,48,49,55,57,48,66,52,49,68,o='j0')
            L('w4',38,53,49,64,62,52)
            P('r3',48,57,52,59,50,76,46,73)
        elif n==1:
            P('w3',42,51,55,51,49,68,o='w1')
            for v in (71,76):L('g3',42,v,55,v)
        elif n==2:
            P('j2',36,54,51,60,64,53,75,86,61,80,51,91,38,79,28,85,o='j0')
            L('g3',30,82,38,76,51,87,60,77,72,83)
            for u,v in [(45,70),(55,78),(60,66)]:
                L('g4',u-2,v,u+2,v);L('g4',u,v-2,u,v+2)
        elif n==3:
            P('w2',35,53,50,59,65,53,60,73,50,79,39,73,o='j1')
            P('w4',38,55,49,61,49,74,41,70)
            for v in (75,80,85):L('g2',36,v,50,v+3,63,v)
        elif n==4:
            P('r3',37,51,60,51,64,87,33,87,o='r1')
            L('w4',42,51,54,70);L('w4',59,51,42,72)
            P('j3',35,69,61,69,62,79,34,79,o='j1')
            L('g4',35,74,61,74)
            for u,v in [(39,65),(57,82),(45,84)]:E('w4',u-1,v-1,u+1,v+1)
        elif n==5:
            P('j1',38,51,43,53,58,86,51,86,o='j0')
            P('g1',34,73,64,73,64,79,34,79,o='j0')
            E('g4',46,72,53,80,o='g0');E('j2',48,74,51,78)
            P('j2',37,81,46,81,45,90,36,89,o='g2')
        elif n==6:
            P('w4',38,52,60,52,59,76,68,89,46,93,32,88,41,76,o='w1')
            for u in range(35,65,5):E('w4',u-2,86,u+3,91,o='w2')
            L('r2',39,75,59,75)
            for v in (61,66,71):E('r3',48,v,50,v+2)
        else:
            P('j2',40,48,59,48,72,81,55,71,42,89,35,69,o='j0')
            P('r3',38,49,57,51,64,48,61,56,40,60,o='r1')
            L('g3',59,59,38,78);L('g3',61,61,40,80)
    return paint

def part(tag,n,side=False):
    im=Image.new('RGBA',(104,166));P,L,E=brush(ImageDraw.Draw(im),color)
    if n>=8:hair_extra(tag,n,side,P,L,E);return im
    if tag=='hair':
        if n==1:
            P('h2',31,24,70,20,81,54,94,77,78,69,81,82,55,74,27,79,30,65,21,73,27,51,o='h0')
            P('h3',65,27,71,32,78,56,88,73,78,66,71,49)
            L('h4',72,39,76,55,81,63)
        if n in (2,3):
            for sign in ([1,-1] if n==2 and not side else [1]):
                def T(*a):return [52+sign*v if i%2==0 else v for i,v in enumerate(a)]
                P('h3',*T(12,21,23,13,32,14,39,21,41,34,38,47,44,56,37,54,31,48,33,60,25,52,24,37,17,29),o='h0')
                P('h2',*T(26,19,34,28,33,40,38,49,31,45,27,33))
                L('h5',*T(26,16,32,17,36,21))
                L('r2',*T(21,13,24,24))
        if n==5:
            for x in ([71] if side else [21,71]):
                for y in range(29,77,12):
                    E('h3',x,y,x+14,y+17,o='h1')
                    L('h2',x+4,y+3,x+10,y+9,x+7,y+14)
                    L('h4',x+2,y+5,x+5,y+3)
    if tag=='fringe':
        if n==0:
            L('h2',45,9,48,5,55,4,58,6)
        if n==1 and not side:
            P('h3',31,23,33,47,38,47,35,25,o='h1')
            P('h3',62,23,63,47,69,47,69,29,o='h1')
        if n==2:
            for x in ([72] if side else [27,72]):
                P('r3',x-4,13,x,16,x+5,12,x+4,21,x,18,x-4,21,o='r1')
        if n==3:L('h4',41,15,53,11,66,12,73,17)
        if n==4:
            L('h2',31,31,32,39,38,42);L('h4',68,31,67,38,62,42)
            if not side:P('h3',37,22,56,20,60,26,39,26)
        if n in (6,7):
            for x in ([68] if side or n==7 else [30,68]):
                for i in range(7):
                    u=x+(i%2)*3;v=37+i*5
                    P('h3',u,v,u+5,v-3,u+9,v+1,u+4,v+6,o='h1')
                    L('h4',u+2,v,u+5,v-1)
                L('r2',x,70,x+7,70)
    if tag=='jewel':
        x=54 if side else 66
        if n==1:P('g4',x,16,x+1,21,x+5,22,x+1,23,x,28,x-1,23,x-5,22,x-1,21,o='g2')
        if n==2:
            P('g3',38,10,37,3,45,7,51,0,57,7,65,3,63,12,o='g1')
            E('r3',49,5,53,10,o='g2')
        if n==3:
            for u in ([38] if side else [40,55]):E(None,u-6,27,u+5,37,o='j0')
            if not side:L('j0',45,31,49,31)
            else:L('j0',43,30,54,31)
        if n==4:
            for u,v in [(0,-4),(4,0),(0,4),(-4,0)]:E('r4',x+u-3,18+v,x+u+3,24+v,o='r1')
            E('g4',x-2,19,x+2,23)
        if n==5:
            P('w4',x,24,x+3,13,x+14,8,x+11,16,x+8,16,x+9,19,o='w1')
            L('g2',x,25,x+10,13)
        if n==6:
            L('g2',x,35,x,40);E('g4',x-2,39,x+2,44,o='g1')
        if n==7:
            P('j3',26,14,31,7,46,2,61,2,74,8,77,15,73,20,58,13,41,12,o='j0')
            L('j4',33,9,47,4,57,4);L('j1',28,14,44,11,60,13,73,19)
            L('g4',63,11,69,13)
    return im

def extra(tag,n):
    im=Image.new('RGBA',(104,166));P,L,E=brush(ImageDraw.Draw(im),color)
    if tag=='shape' and n:
        chin=[44,46,45,43,46][n];width=[6,4,2,8,1][n]
        P('k3',35,37,39,39,57,39,61,37,58,42,48+width,chin,48-width,chin,38,42)
        L('k1',35,38,39,42,48-width,chin,48+width,chin,58,42,61,38)
        L('r1',46,40,48,40)
        if n==3:L('r4',37,37,43,37);L('r4',54,37,59,37)
    if tag=='gender' and n:
        if n==1:
            P('j2',41,100,62,100,63,117,55,117,52,106,50,117,41,117,o='j0')
            L('j4',43,114,48,114);L('j4',56,114,61,114)
        if n==2:
            P('j2',32,91,68,91,70,101,54,103,49,99,47,103,31,101,o='j0')
            L('j4',34,95,42,95)
    if tag=='scene':
        for x,y in [(16,37),(82,99),(23,125),(78,133),(14,55),(87,68)]:
            x+=(n*3+y)%6;y+=(x+n)%8
            k=['g4','e2','r3','e5','r4'][n]
            L(k,x-2,y,x+2,y);L(k,x,y-2,x,y+2)
            if n==4:E('g4',x-1,y-1,x+1,y+1)
    if tag=='race':
        for x,s in [(33,-1),(68,1)]:
            if n==1:
                P('h3',x-9,21,x+6*s,2,x+9,15,o='h0')
                P('r4',x-4,16,x+5*s,7,x+4,14)
            if n==2:E('w4',x-5,0,x+5,19,o='w1');E('r4',x-2,3,x+2,14)
            if n==3:P('k3',x,31,x+14*s,26,x+7*s,36,x,37,o='k1')
            if n==4:P('e3',x,30,x+13*s,23,x+10*s,38,x,39,o='e1')
            if n==5:P('g3',x,16,x+9*s,11,x+11*s,2,x+4*s,8,x-4*s,10,o='g0')
    if tag=='face':
        for x,y in [(40,30),(55,31)]:
            if n==1 or n==2 and x==55:
                P('k3',x-4,y-2,x+4,y-2,x+4,y+5,x-4,y+5)
                L('j0',x-3,y+3,x,y,x+3,y+3)
            if n==3:L('j0',x-4,y-4,x+3,y-2)
            if n==4:P('k3',x-4,y-2,x+4,y-2,x+4,y+2,x-4,y+2);L('j0',x-3,y+2,x+3,y+2)
    if tag=='prop':
        if n==1:
            L('g1',8,83,8,74,14,70,21,74,21,83);P('g3',7,80,22,80,20,97,9,97,o='j0')
            E('g5',11,84,18,94)
        if n==2:
            P('w4',7,75,27,71,20,95,o='w1')
            for x,y in [(9,73),(20,67),(25,73),(15,76)]:E('r3',x-4,y-4,x+4,y+4,o='r1');E('g4',x-1,y-1,x+1,y+1)
        if n==3:L('g1',13,45,16,141);L('g3',14,45,17,141);E('e3',7,34,20,47,o='g2')
        if n==4:P('w3',11,82,2,45,9,50,16,80,o='j0');L('g1',6,83,21,79)
        if n==5:P('w4',6,81,25,78,27,90,8,93,o='w1');L('r2',6,81,17,86,25,78)
    return im

def atlas(name,items):
    a=Image.new('RGBA',(144*len(items),200))
    for i,im in enumerate(items):a.paste(im,(144*i,0))
    a.save(out/(name+'.png'))

def collection(n,P,L,E):
    # Shape families: crossed robes, corsets, ceremonial capes, field coats.
    a,b,t=[('r','w','g'),('j','w','r'),('w','r','j'),('j','r','g'),
           ('w','j','g'),('r','j','w'),('j','w','g'),('w','r','g'),
           ('j','r','g'),('r','w','g'),('j','w','e'),('w','e','g'),
           ('j','g','r'),('w','j','r'),('r','j','w'),('j','e','w')][n-8]
    if n in (8,9,10,15):
        P(a+'3',36,51,61,50,65,73,74,97,50,101,26,96,37,76,o=a+'1')
        P(b+'3',40,48,55,64,61,49,63,54,42,78,39,74,50,67)
        P(t+'2',36,68,62,68,63,74,35,74,o=t+'0')
        for u in range(33,70,7):L(a+'2',46+(u-47)//2,76,u,95)
        if n==8:
            for u in (30,65):P('w3',u,56,u+8,73,u+2,89,u-5,82,o='w1')
            L('g4',29,93,49,98,71,94)
        elif n==9:
            for u in range(36,64,6):L('g3',u,76,u-3,96)
            L('r4',38,80,61,80)
        elif n==10:
            P('r3',35,51,63,51,59,64,38,64,o='r1')
            P('g4',41,62,54,63,51,83,47,73,42,85)
        else:
            P('r3',37,50,46,51,67,92,61,97,o='g2')
            for v in range(59,90,7):E('g4',v//2+13,v,v//2+15,v+2)
    elif n in (11,12,13,14):
        P(a+'3',40,51,59,51,61,76,76,94,54,99,27,94,38,76,o=a+'0')
        P(b+'3',38,54,49,60,61,54,57,75,42,75,o=b+'1')
        for y in range(60,76,5):
            L(t+'3',43,y,55,y+3);L(t+'3',55,y,43,y+3)
        if n==11:
            for u in range(30,72,5):E('w4',u-2,91,u+3,97,o='w2')
            for u in range(36,62,5):E('w4',u,49,u+5,56,o='w1')
        if n==12:
            P('w4',37,51,52,54,41,90,31,85,o='g2')
            L('g3',35,84,42,81,48,57)
        if n==13:
            for y in (80,88,95):L('g3',34,y-2,51,y,67,y-2)
            P('j2',61,48,70,55,76,85,65,76)
        if n==14:
            for x in range(35,65,5):E('w2',x-3,46,x+4,56,o='w1')
            L('g2',35,58,50,66,63,58)
    elif n in (16,17,18,19):
        P(a+'3',38,50,64,50,78,90,63,85,53,100,36,81,25,88,o=a+'0')
        for u in (33,42,51,60,69):
            P(b+'3',49,55,u-4,83,u,91,u+4,84,o=b+'1')
        if n==16:
            for x,y in [(42,65),(52,83),(60,71)]:L('g5',x-3,y,x+3,y);L('g5',x,y-3,x,y+3)
        elif n==17:
            for y in (66,73,80):L('g4',38,y,60,y-4)
            P('g4',46,49,52,53,49,64,43,52)
        elif n==18:
            for y in range(57,83,6):L('e4',36,y,49,y+4,62,y)
        else:
            P('w4',33,49,50,57,65,47,56,66,44,68,o='g2')
            E('e3',46,56,52,62,o='g1')
    else:
        P(a+'3',34,52,62,49,70,93,52,87,31,94,o=a+'1')
        P(b+'2',39,52,43,50,64,86,59,88,o=b+'0')
        for v in range(61,84,6):E(t+'4',42,v,44,v+2)
        if n==20:
            E('g3',50,71,63,84,o='g0');E('w4',52,73,61,82);L('j1',56,74,56,78,59,78)
        elif n==21:
            for u in (37,53):P('j2',u,72,u+9,72,u+9,83,u,83,o='j0')
            L('r3',37,60,61,60)
        elif n==22:
            P('w4',34,48,61,51,62,59,37,57,o='j2')
            for y in range(62,90,5):L('w4',36,y,60,y)
        else:
            for u in (39,59):L('e5',u,53,u+3,63,u,78,u+4,91)
            L('w4',36,72,62,72)

def hair_extra(tag,n,side,P,L,E):
    if tag=='hair':
        if n in (8,9,10,11):
            for u in ([52] if n==8 else [70] if n==9 or side else [28,73]):
                r=[12,13,9,7][n-8];y=12 if n!=11 else 35
                E('h3',u-r,y-r,u+r,y+r,o='h0')
                L('h4',u-r+3,y,u-3,y-r+3,u+2,y-r+2)
                L('r2',u-r,y+5,u+r,y+6)
        else:
            for u in ([70] if side or n in (12,13,16,19,23) else [20,69]):
                w=[17,23,10,14,16,19,12,14,15,20,10,18][n-12]
                h=[93,63,79,96,55,70,59,86,103,68,90,100][n-12]
                P('h3',u+3,18,u+w,25,u+w-2,47,u+w+5,h-7,u+9,h-13,u+4,h,u-3,45,o='h0')
                L('h2',u+5,25,u+4,45,u+11,h-14);L('h4',u+7,29,u+9,43)
                if n in (13,15,17,19,21,23):
                    for v in range(41,h-6,12):
                        E('h3',u+5,v,u+w+2,v+12,o='h1');L('h4',u+8,v+3,u+w-2,v+5)
    elif tag=='fringe':
        x=55 if side else 65
        if n in (8,9,10,11,14,15,18,20,22):
            for v in range(30,42+(n%4)*7,5):
                P('h3',x,v,x+4,v-3,x+8,v,x+3,v+6,o='h1')
        if n%3==0:L('h2',33,22,43,17,52,11,66,17)
        elif n%3==1:P('h3',33,24,40,18,56,20,57,25,44,26,o='h2')
        else:L('h4',35,18,45,13,56,13,66,18)
    elif tag=='jewel':
        if n in (8,9,10,11):
            for x in range(33,70,6):
                y=10+abs(51-x)//3
                if n==8:E('r4',x-3,y-3,x+3,y+3,o='r1')
                if n==9:P('g4',x-3,y,x,y-8,x+3,y+1,o='g1')
                if n==10:E('w4',x-2,y-2,x+2,y+2,o='w1')
                if n==11:P('e3',x-4,y-5,x+4,y,x,y+4,o='e1')
        elif n in (12,13,14,15):
            P('j3',30,16,37,4,63,4,71,16,o='j0')
            if n==12:P('j2',36,14,35,1,65,1,64,15,o='j0')
            if n==13:P('r3',25,17,49,0,78,17,o='r0')
            if n==14:E('w4',25,4,73,17,o='w1')
            if n==15:E('j4',31,5,69,17,o='g2')
            L('g4',22,17,49,14,78,17)
        else:
            x=55 if side else 66
            if n==16:E(None,31,1,72,10,o='g3');E(None,34,3,69,8,o='g5')
            if n==17:P('g4',x,18,x+9,10,x+5,23,x,25,x-7,14,o='g2')
            if n==18:
                for v in range(18,40,4):E('r3',x,v,x+3,v+3,o='g1')
            if n==19:
                for u in (32,67):P('e4',u-4,25,u,11,u+4,25,u,32,o='e1')
            if n==20:E('g3',x-6,14,x+6,26,o='g1');E('j3',x-3,17,x+3,23)
            if n==21:
                for u in (33,68):E('j3',u-5,25,u+5,38,o='j1');E('g4',u-2,29,u+2,34)
            if n==22:P('r3',x-9,14,x,19,x+8,13,x+8,25,x,21,x-9,26,o='r1')
            if n==23:L('e4',31,29,68,29);P('e2',34,29,65,29,60,34,39,34,o='e4')

if __name__=='__main__':
    for index,pose in enumerate([0,1,5,6,2]):
        atlas('card'+str(index),[draw(0,9,[0,0,1,0,0,0,2,1][n%8],markers,pose=pose,wardrobe=clothes(n,False)) for n in range(24)])
    catalog=json.loads((root/'poses.json').read_text())
    catalog['击掌']=dict(catalog['碰拳'],arms=[[25,48,10,31],[66,74,62,91]],roll=-6)
    catalog['牵手']=dict(catalog['碰拳'],arms=[[28,70,11,83],[65,73,62,91]],roll=5)
    for name,cfg in catalog.items():
        atlas('photo'+name,[actor(cfg,0,False,markers,clothes(n,True)) for n in range(24)])
    for tag in ['hair','fringe','jewel']:
        for side in (0,1):atlas(tag+str(side),[part(tag,n,side) for n in range(24)])
    for tag,size in [('race',6),('face',5),('prop',6),('gender',3),('scene',5),('shape',5)]:atlas(tag,[extra(tag,n) for n in range(size)])
    from mounts import bake_mounts
    bake_mounts(catalog,atlas,part,extra,color,out)
