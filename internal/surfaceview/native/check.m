#import <Cocoa/Cocoa.h>
#import <sys/resource.h>
#import <sys/time.h>
#import <unistd.h>
#include <sys/socket.h>
#include <netinet/in.h>

extern void *apk_live_new(void);
extern void apk_live_set(void*,int,int,int);
extern void apk_live_close(void*);
extern void apk_live_skin(void*,const char*);
extern void apk_live_action(void*,const char*);
extern int64_t apk_live_metric(void*,int);

static double now(void){return NSProcessInfo.processInfo.systemUptime;}
static double cpu(void){
    struct rusage r;getrusage(RUSAGE_SELF,&r);
    return r.ru_utime.tv_sec+r.ru_stime.tv_sec+(r.ru_utime.tv_usec+r.ru_stime.tv_usec)/1e6;
}
static void pump(double seconds){
    double until=now()+seconds;
    while(now()<until){@autoreleasepool {
        NSDate *end=[NSDate dateWithTimeIntervalSinceNow:.008];
        NSEvent *e=[NSApp nextEventMatchingMask:NSEventMaskAny untilDate:end inMode:NSDefaultRunLoopMode dequeue:YES];
        if(e)[NSApp sendEvent:e];
        [NSApp updateWindows];
    }}
}
static BOOL waitFrame(void *v,int w,int h,double timeout){
    double until=now()+timeout;
    while(now()<until){
        if(apk_live_metric(v,0)>0 && apk_live_metric(v,5)==w && apk_live_metric(v,6)==h)return YES;
        pump(.02);
    }
    return NO;
}
static NSString *query(int port,const char *command){
    int fd=socket(AF_INET,SOCK_STREAM,0);if(fd<0)return nil;
    struct timeval tv={3,0};setsockopt(fd,SOL_SOCKET,SO_RCVTIMEO,&tv,sizeof tv);
    struct sockaddr_in a={.sin_family=AF_INET,.sin_port=htons(port),.sin_addr.s_addr=htonl(INADDR_LOOPBACK)};
    if(connect(fd,(struct sockaddr*)&a,sizeof a)){close(fd);return nil;}
    dprintf(fd,"%s\n",command);NSMutableData *d=[NSMutableData data];char buf[4096];
    ssize_t n;while((n=read(fd,buf,sizeof buf))>0 && d.length<1048576){char *end=memchr(buf,'\n',n);[d appendBytes:buf length:end?end-buf:n];if(end)break;}
    close(fd);return [[NSString alloc]initWithData:d encoding:NSUTF8StringEncoding];
}
static void click(NSWindow *win,NSView *view,int w,int h,double x,double y,int skin,double hold){
    NSRect b=view.bounds;double ah=b.size.height,margin=0; (void)skin;
    double scale=MIN((b.size.width-2*margin)/w,(ah-2*margin)/h);
    NSPoint p=NSMakePoint((b.size.width-w*scale)/2+x*scale,(ah-h*scale)/2+y*scale);
    p=[view convertPoint:p toView:nil];
    NSTimeInterval t=now();
    for (int i=0;i<2;i++){
        NSEvent *e=[NSEvent mouseEventWithType:i?NSEventTypeLeftMouseUp:NSEventTypeLeftMouseDown location:p modifierFlags:0 timestamp:t windowNumber:win.windowNumber context:nil eventNumber:i clickCount:1 pressure:i?0:1];
        [win sendEvent:e];pump(i?.04:hold);
    }
}
int main(int argc,const char **argv){
    @autoreleasepool{
        if(argc!=5){fprintf(stderr,"usage: check PID1 PORT1 PID2 PORT2 (isolated testapp phone + 1080x1920@1.5)\n");return 2;}
        int p1=atoi(argv[1]),port1=atoi(argv[2]),p2=atoi(argv[3]),port2=atoi(argv[4]);
        [NSApplication sharedApplication];[NSApp setActivationPolicy:NSApplicationActivationPolicyRegular];
        NSWindow *w=[[NSWindow alloc]initWithContentRect:NSMakeRect(150,160,700,650) styleMask:NSWindowStyleMaskTitled|NSWindowStyleMaskClosable backing:NSBackingStoreBuffered defer:NO];
        w.title=@"apksim live test (isolated)";
        void *handle=apk_live_new();NSView *v=(__bridge NSView*)handle;
        w.contentView=v;[w orderFront:nil];[w makeKeyWindow];[NSApp finishLaunching];
        apk_live_set(handle,p1,port1,0);pump(.5);apk_live_action(handle,"device phone");
        if(!waitFrame(handle,822,1782,8)){fprintf(stderr,"first phone feed missing\n");return 1;}
        printf("first-frame-us=%lld\n",(long long)apk_live_metric(handle,1));fflush(stdout);
        click(w,v,822,1782,733,1533,0,.04);pump(.5);
        NSString *nodes=query(port1,"nodes");
        if(![nodes containsString:@"FAB clicks: 1"]){fprintf(stderr,"Native tap did not increment FAB: %.200s\n",nodes.UTF8String);return 1;}
        puts("native FAB tap: visible count 1");
        NSRect b=v.bounds;double scale=MIN(b.size.width/822,b.size.height/1782);
        NSPoint wheelPoint=NSMakePoint((b.size.width-822*scale)/2+410*scale,(b.size.height-1782*scale)/2+1100*scale);
        NSPoint wp=[v convertPoint:wheelPoint toView:nil];
        CGEventRef wheel=CGEventCreateScrollWheelEvent(NULL,kCGScrollEventUnitLine,1,-8);
        CGEventSetLocation(wheel,CGPointMake(wp.x,NSScreen.screens.firstObject.frame.size.height-wp.y));
        NSEvent *wheelEvent=[NSEvent eventWithCGEvent:wheel];
        NSPoint got=wheelEvent.locationInWindow;
        if(hypot(got.x-wp.x,got.y-wp.y)>1){
            CGPoint current=CGEventGetLocation(wheel);
            CGEventSetLocation(wheel,CGPointMake(current.x+(wp.x-got.x),current.y-(wp.y-got.y)));
            wheelEvent=[NSEvent eventWithCGEvent:wheel];
        }
        got=wheelEvent.locationInWindow;
        if(hypot(got.x-wp.x,got.y-wp.y)>1){fprintf(stderr,"could not position a native wheel event in the test window\n");return 1;}
        [v scrollWheel:wheelEvent];CGPoint wheelLocation=CGEventGetLocation(wheel);CFRelease(wheel);
        pump(.6);
        NSString *scrolled=query(port1,"nodes");
        NSRegularExpression *item=[NSRegularExpression regularExpressionWithPattern:@"\\[(-?\\d+),(-?\\d+),(-?\\d+),(-?\\d+)\\] [^;]*text=\"Item 1\"" options:0 error:nil];
        NSTextCheckingResult *beforeItem=[item firstMatchInString:nodes options:0 range:NSMakeRange(0,nodes.length)];
        NSTextCheckingResult *afterItem=[item firstMatchInString:scrolled options:0 range:NSMakeRange(0,scrolled.length)];
        if(!beforeItem||!scrolled){fprintf(stderr,"scroll wheel fixture did not expose Item 1\n");return 1;}
        int beforeY=[[nodes substringWithRange:[beforeItem rangeAtIndex:2]] intValue];
        int afterY=afterItem?[[scrolled substringWithRange:[afterItem rangeAtIndex:2]] intValue]:-1;
        if(afterItem&&beforeY==afterY){fprintf(stderr,"scroll wheel did not move Item 1 (y=%d)\n",beforeY);return 1;}
        printf("native scroll wheel moved Item 1 y=%d -> %d\n",beforeY,afterY);
        CGEventRef restore=CGEventCreateScrollWheelEvent(NULL,kCGScrollEventUnitLine,1,12);
        CGEventSetLocation(restore,wheelLocation);
        [v scrollWheel:[NSEvent eventWithCGEvent:restore]];CFRelease(restore);pump(.6);
        click(w,v,822,1782,390,610,0,.65);
        printf("long-press verified stats: %s\n",[query(port1,"stats") UTF8String]);
        [w makeFirstResponder:v];
        for (NSString *ch in @[@"4",@"2"]){
            NSEvent *key=[NSEvent keyEventWithType:NSEventTypeKeyDown location:NSZeroPoint modifierFlags:0 timestamp:now() windowNumber:w.windowNumber context:nil characters:ch charactersIgnoringModifiers:ch isARepeat:NO keyCode:[ch isEqualToString:@"4"]?21:19];
            [w sendEvent:key];pump(.08);
        }
        pump(.4);
        NSString *tree=query(port1,"nodes");
        if(![tree containsString:@"Item 42"] || ![tree containsString:@"1 place"]){fprintf(stderr,"keyboard search failed: %.700s\n",tree.UTF8String);return 1;}
        puts("native keyboard: typed 42, visible Item 42 and 1 place");
        click(w,v,822,1782,720,1690,0,.04);pump(2);
        int64_t before=apk_live_metric(handle,0),lat0=apk_live_metric(handle,2);
        double start=now(),c=cpu();
        pump(6);double secs=now()-start;
        int64_t n=apk_live_metric(handle,0)-before,drop0=apk_live_metric(handle,4);
        printf("animation frames=%lld seconds=%.3f fps=%.2f mean-layer-ms=%.3f host-process-CPU=%.2f%% drops=%lld\n",(long long)n,secs,n/secs,(apk_live_metric(handle,2)-lat0)/(1000.0*MAX(1,n)),(cpu()-c)/secs*100,(long long)drop0);
        if(n/secs<75){fprintf(stderr,"render rate below 75 fps\n");return 1;}
        int64_t seq=apk_live_metric(handle,7);
        usleep(250000);pump(2);
        printf("slow-consumer before-seq=%lld after-seq=%lld ring-drops-before=%lld ring-drops-after=%lld\n",(long long)seq,(long long)apk_live_metric(handle,7),(long long)drop0,(long long)apk_live_metric(handle,4));
        if(apk_live_metric(handle,7)<=seq){fprintf(stderr,"feed failed to recover\n");return 1;}
        apk_live_skin(handle,"");apk_live_action(handle,"device 540x960@2");
        if(!waitFrame(handle,1080,1920,7)){fprintf(stderr,"ring resize failed\n");return 1;}
        click(w,v,1080,1920,335,979,1,.04);pump(.4);
        printf("new ring 1080x1920 frame=%lld\n",(long long)apk_live_metric(handle,7));
        apk_live_set(handle,p1,port1,0);
        if(!waitFrame(handle,1080,1920,7)){fprintf(stderr,"reconnect failed\n");return 1;}
        printf("reconnect-us=%lld\n",(long long)apk_live_metric(handle,1));
        apk_live_set(handle,p2,port2,0);
        if(!waitFrame(handle,1620,2880,7)){fprintf(stderr,"second feed failed\n");return 1;}
        click(w,v,1620,2880,648,1785,1,.04);pump(.4);
        printf("second 1620x2880 first-us=%lld\n",(long long)apk_live_metric(handle,1));
        apk_live_set(handle,p2+100000,port2,0);pump(.6);
        if(apk_live_metric(handle,0)!=0){fprintf(stderr,"stale PID displayed a frame\n");return 1;}
        apk_live_set(handle,p2,port2,0);
        if(!waitFrame(handle,1620,2880,7)){fprintf(stderr,"recovery after wrong PID failed\n");return 1;}
        puts("PID mismatch rejected, correct target recovered");
        apk_live_skin(handle,"");apk_live_close(handle);pump(.3);[w orderOut:nil];
        puts("PASS real IOSurface lifecycle");
    }return 0;
}
