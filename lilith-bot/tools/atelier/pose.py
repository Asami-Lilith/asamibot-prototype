# Elbow, cuff, knee, ankle, head roll in degrees
poses=[
((30,72,29,90),(69,76,54,65),(46,119,43,151),(59,119,62,151),0),
((29,73,30,90),(83,64,87,44),(47,119,49,151),(61,118,78,137),-8),
((32,72,46,82),(69,72,53,82),(48,120,44,151),(56,120,61,151),8),
((30,70,44,72),(64,70,55,50),(48,119,58,151),(60,120,53,151),-6),
((22,68,11,81),(83,59,92,42),(42,117,30,151),(65,118,80,140),5),
((29,73,36,90),(81,68,66,79),(44,118,34,151),(59,119,58,151),-4),
((24,64,11,54),(71,73,65,90),(42,119,26,151),(62,117,78,147),3),
((27,69,35,52),(73,69,63,52),(49,119,48,151),(56,119,64,151),-8)]
def sleeve(ctx,col,shoulder,path,gesture):
    from math import hypot
    x,y,u,v=path
    def segment(a,b,r,s,fore):
        X,Y=a;U,V=b
        h=hypot(U-X,V-Y);dx=(U-X)/h;dy=(V-Y)/h
        def point(t,w):return (round(X+dx*t+dy*w),round(Y+dy*t-dx*w))
        def fill(c,*pts,o=None):ctx.polygon([point(*p) for p in pts],col(c),col(o))
        def stroke(c,*pts):ctx.line([point(*p) for p in pts],col(c))
        if fore:
            fill('k3',(h-2,-3),(h+5,-3),(h+8,-1),(h+8,2),(h+5,3),(h-2,3),o='k1')
            if gesture=='wave':
                for j in (-2,0,2):stroke('k2',(h+6,j),(h+10-abs(j)//2,j*1.5))
                stroke('k2',(h+3,-2),(h+6,-5))
            if gesture=='peace':
                for j in (-1,1):
                    stroke('k1',(h+6,j),(h+13,4*j))
                    stroke('k3',(h+6,j+1),(h+13,4*j+1))
        fill('j3',(-3,-r+2),(1,-r),(h*.62,-s-1),(h,-s),(h,s),(h*.55,s+1),(0,r),(-3,r-2),o='#493e54')
        fill('j2',(0,2),(h*.6,4),(h-1,2),(h-1,s-1),(3,r-1))
        stroke('j4',(1,-r+2),(h*.45,-s+1),(h*.62,-s+2))
        stroke('j1',(2,r-1),(6,1),(4,5))
        if fore:
            stroke('w4',(h-3,-s+1),(h-3,s-1))
            stroke('j1',(h-5,-s+1),(h-5,s-1))
            stroke('g4',(h-2,2),(h-2,3))
    segment(shoulder,(x,y),6,7,False)
    segment((x,y),(u,v),7,6,True)
