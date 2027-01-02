import unittest
from rig import Rig
from bake import actor,Path,json

class TestRig(unittest.TestCase):
    def test_wrap(self):
        self.assertEqual(Rig.solve(175,-175,-159),Rig(175,185,201))
        self.assertEqual(Rig.solve(158,131,0),Rig(158,131,76))
        for hip in range(-180,181,15):
            for head in range(-360,361,15):
                r=Rig.solve(hip,head/2,head)
                self.assertLessEqual(abs(r.shoulder-hip),30)
                self.assertLessEqual(abs(r.head-r.shoulder),55)

    def test_catalog(self):
        poses=json.loads(Path(__file__).with_name('poses.json').read_text())
        self.assertEqual(Rig.solve(*poses['回眸']['angles']).view,'profile')
        for conf in poses.values():
            for long in (False,True):
                x,y,r,b=actor(conf,long=long).getbbox()
                self.assertTrue(x>0 and y>0 and r<144 and b<200)
