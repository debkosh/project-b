#!/usr/bin/env python3
"""The Mac's floating video's own views (engine/browser/video_window_mac.mm), compiled by
themselves with no engine and no window on screen, from its smallest size to a large one, and
at each side of the size its shade changes at (docs/popout-video.md):

- over a white video, the time has 4.5 to 1 and the buttons and the line 3 to 1, and in a
  window under 168 high the shade is even, with no paler stripe across the middle;
- a press within 6 points of an edge, or 16 of a corner, resizes the window, the line to drag
  wins where the two meet, and anywhere else is the video's.

On a Mac alone. Exit 1 when one fails. Run: python3 tools/video_window_test.py
"""

import os
import subprocess
import sys
import tempfile

SOURCE = os.path.join(os.path.dirname(os.path.dirname(os.path.abspath(__file__))), "engine/browser/video_window_mac.mm")

# What the views need of Chromium: a pointer's shapes.
HEAD = r"""#import <Cocoa/Cocoa.h>
#import <QuartzCore/QuartzCore.h>
#include <algorithm>
#include <cmath>
namespace ui{namespace mojom{enum class CursorType{kPointer,kNorthEastSouthWestResize,kNorthWestSouthEastResize,kEastWestResize,kNorthSouthResize};}
struct Cursor{Cursor(mojom::CursorType t):t(t){}mojom::CursorType t;}; NSCursor* GetNativeCursor(const Cursor&){return NSCursor.arrowCursor;}}
"""

MAIN = r"""
static double lum(double v){v/=255;return v<=.04045?v/12.92:std::pow((v+.055)/1.055,2.4);}
int main(){@autoreleasepool{[NSApplication sharedApplication]; int bad=0;
 for(NSNumber* w in @[@240,@296,@300,@400,@640]){ const CGFloat W=w.doubleValue,H=std::round(W*9/16);
  PBVideoControls* c=[[PBVideoControls alloc]initWithFrame:NSMakeRect(0,0,400,225)]; [c setFrameSize:NSMakeSize(W,H)];
  NSBitmapImageRep* b=[[NSBitmapImageRep alloc]initWithBitmapDataPlanes:nil pixelsWide:W pixelsHigh:H bitsPerSample:8 samplesPerPixel:4 hasAlpha:YES isPlanar:NO colorSpaceName:NSDeviceRGBColorSpace bytesPerRow:0 bitsPerPixel:0];
  CGContextRef g=[NSGraphicsContext graphicsContextWithBitmapImageRep:b].CGContext; CGContextSetRGBFillColor(g,1,1,1,1);CGContextFillRect(g,CGRectMake(0,0,W,H)); [c.layer renderInContext:g];CGContextFlush(g);
  auto at=[&](CGFloat y){NSUInteger p[4];[b getPixel:p atX:(NSInteger)(W/2) y:(NSInteger)(H-1-y)];return (int)p[0];};
  printf("%dx%d:",(int)W,(int)H);
  struct{const char*n;CGFloat y;double want;}rows[]={{"line",13,3},{"time bottom",27,4.5},{"time top",41,4.5},{"mute top",42,3},{"close low",H-30,3},{"close high",H-14,3},{"middle",std::round(H/2),0}};
  for(auto&r:rows){int v=at(r.y);double k=1.05/(lum(v)+.05);if(k<r.want)bad++;printf("  %s #%02x %.1f%s",r.n,v,k,k<r.want?" FAIL":"");}
  int middle=at(std::round(H/2)),row=at(27); bool even=H<168;
  if(even?middle!=row:middle<0xc0){bad++;printf("  FAIL the middle is #%02x, the row #%02x",middle,row);}
  printf("\n");
  NSWindow* win=[[PBVideoPanel alloc]initWithContentRect:NSMakeRect(300,300,W,H) styleMask:NSWindowStyleMaskBorderless|NSWindowStyleMaskNonactivatingPanel backing:NSBackingStoreBuffered defer:YES];
  win.contentAspectRatio=NSMakeSize(1280,720); PBVideoView* v=[[PBVideoView alloc]initWithFrame:NSMakeRect(0,0,W,H)]; win.contentView=v;
  PBVideoLine* l=[[PBVideoLine alloc]initWithFrame:NSMakeRect(7,kEdge,W-14,14)];[v addSubview:l]; PBVideoEdges* e=[[PBVideoEdges alloc]initWithFrame:v.bounds];e.line=l;[v addSubview:e];
  struct{const char*n;CGFloat x,y;int want;}pts[]={{"left 5",5,H/2,1},{"left 7",7,H/2,0},{"right 5",W-5,H/2,1},{"right 7",W-7,H/2,0},{"top 5",W/2,H-5,1},{"top 7",W/2,H-7,0},{"bottom 5",W/2,5,1},{"line low",W/2,7,2},{"line high",W/2,19,2},{"line start knob",12,13,2},{"line end knob",W-12,13,2},{"above line",W/2,22,0},{"top left 15",15,H-15,1},{"top left 17",17,H-17,0},{"top right 15",W-15,H-15,1},{"bottom left 5",5,13,1},{"bottom right corner",W-3,3,1}};
  for(auto&p:pts){NSView* h=[v hitTest:NSMakePoint(p.x,p.y)];int got=h==e?1:h==l?2:0;if(got!=p.want){bad++;printf("FAIL %dx%d, a press at %s: %d, not %d\n",(int)W,(int)H,p.n,got,p.want);}}
  l.hidden=YES; if([v hitTest:NSMakePoint(12,13)]!=e){bad++;printf("FAIL the corner over a live stream, which has no line\n");}
 }
 printf(bad?"%d FAILED\n":"ok   the controls read over a white video, and the edges, corners and line take their presses\n",bad);return bad?1:0;}}
"""


def main():
    if sys.platform != "darwin":
        print("ok   the Mac's floating video is only on the Mac")
        return 0
    source = open(SOURCE).read()
    sizes = source[source.index("namespace {\nconstexpr"):source.index("@interface PBVideoPanel ")]
    views = source[source.index("@interface PBVideoPanel "):source.index("namespace project_b {")]
    with tempfile.TemporaryDirectory() as d:
        with open(d + "/views.mm", "w") as f:
            f.write(HEAD + sizes + views + MAIN)
        built = subprocess.run(["clang++", "-std=c++20", "-fobjc-arc", "-framework", "Cocoa", "-framework", "QuartzCore",
                                d + "/views.mm", "-o", d + "/views"], capture_output=True, text=True)
        if built.returncode:
            print("FAIL the views don't compile by themselves:\n" + built.stderr[-3000:])
            return 1
        return subprocess.run([d + "/views"]).returncode


sys.exit(main())
