#import <Cocoa/Cocoa.h>
#import <QuartzCore/QuartzCore.h>
#import <IOSurface/IOSurface.h>
#import <ImageIO/ImageIO.h>
#import <os/lock.h>
#include <stdatomic.h>
#include <sys/socket.h>
#include <sys/time.h>
#include <netinet/in.h>
#include <netinet/tcp.h>
#include <unistd.h>
#include <string.h>
#include "surfaceclient.h"

static int64_t micros(void) {
    struct timeval t; gettimeofday(&t,NULL);
    return (int64_t)t.tv_sec*1000000+t.tv_usec;
}

static int controlOpen(int port) {
    int fd=socket(AF_INET,SOCK_STREAM,0); if(fd<0)return -1;
    int one=1; struct timeval limit={5,0};
    setsockopt(fd,SOL_SOCKET,SO_NOSIGPIPE,&one,sizeof one);
    setsockopt(fd,SOL_SOCKET,SO_RCVTIMEO,&limit,sizeof limit);
    setsockopt(fd,SOL_SOCKET,SO_SNDTIMEO,&limit,sizeof limit);
    setsockopt(fd,IPPROTO_TCP,TCP_NODELAY,&one,sizeof one);
    struct sockaddr_in a={.sin_family=AF_INET,.sin_port=htons(port),.sin_addr.s_addr=htonl(INADDR_LOOPBACK)};
    if(connect(fd,(struct sockaddr*)&a,sizeof a)){close(fd);return -1;} return fd;
}
static NSString *controlLine(int fd,NSString *line) {
    if(fd<0)return nil;
    NSData *d=[[line stringByAppendingString:@"\n"] dataUsingEncoding:NSUTF8StringEncoding];
    const char *p=d.bytes; size_t n=d.length;
    while(n){ssize_t got=send(fd,p,n,0);if(got<=0)return nil;p+=got;n-=got;}
    NSMutableData *reply=[NSMutableData data]; char c;
    while(reply.length<65536 && recv(fd,&c,1,0)==1){if(c=='\n')return [[NSString alloc]initWithData:reply encoding:NSUTF8StringEncoding];[reply appendBytes:&c length:1];}
    return nil;
}

typedef void (*LiveObserver)(void*,const char*,const char*);
@class APKSurfaceView;
@interface APKSession:NSObject {
@public atomic_bool ended;
}
@property(weak) APKSurfaceView *view;
@property int pid,port;
@property(strong) NSMutableArray<NSString*> *pending;
@property(strong) NSCondition *condition;
@property BOOL inputReady;
- (void)start;
- (void)end;
- (void)enqueue:(NSString*)command;
@end

@interface APKSurfaceView:NSView
@property(strong) CALayer *screen,*skinFrame,*skinMask;
@property NSDictionary *skinGeometry;
@property LiveObserver observer;
@property NSString *lastSkinReply;
@property int64_t actionUntil;
@property NSString *actionMessage;
@property(strong) APKSession *session;
@property int pixelsW,pixelsH;
@property BOOL touching;
@property NSPoint last;
@property int64_t frames,lastSeq,firstUs,latencySum,maxLatency,ringDrops;
@property int64_t statusFrames,statusUs,statusLatency;
@property(strong) NSTimer *statusTimer;
@property int64_t startedUs;
@property BOOL chinese;
- (void)connectPID:(int)pid port:(int)port;
- (void)disconnect;
- (BOOL)display:(ApksimSurfaceFrame)frame session:(APKSession*)session;
- (void)message:(NSString*)en zh:(NSString*)zh session:(APKSession*)session;
- (void)updateStatus;
- (NSRect)deviceRect;
- (void)touch:(NSString*)kind pos:(NSPoint)p;
- (void)emit:(NSString*)kind value:(NSString*)value;
- (void)setSkinVisual:(NSString*)json;
- (BOOL)skinActive;
@end

@implementation APKSession
- (instancetype)init {if((self=[super init])){atomic_init(&ended,false);_condition=[NSCondition new];_pending=[NSMutableArray new];}return self;}
- (void)enqueue:(NSString*)line {
    [self.condition lock];
    if(!atomic_load(&ended)&&self.inputReady){
        BOOL move=[line hasPrefix:@"touch move "];
        if(move && [self.pending.lastObject hasPrefix:@"touch move "])self.pending[self.pending.count-1]=line;
        else if(self.pending.count<64)[self.pending addObject:line];
        else if(!move){
            NSUInteger idx=[self.pending indexOfObjectPassingTest:^BOOL(NSString *s,NSUInteger i,BOOL *stop){return [s hasPrefix:@"touch move "];}];
            if(idx!=NSNotFound){[self.pending removeObjectAtIndex:idx];[self.pending addObject:line];}
            else { [self.pending removeAllObjects]; [self.pending addObject:@"touch cancel 0 0"]; }
        }
        [self.condition signal];
    }
    [self.condition unlock];
}
- (void)end {
    atomic_store(&ended,true);
    [self.condition lock]; [self.pending removeAllObjects]; [self.condition signal]; [self.condition unlock];
}
- (void)start {
    // Independent verified input channel. A closed viewport never forwards input to a new port owner.
    [NSThread detachNewThreadWithBlock:^{
        @autoreleasepool {
            int fd=controlOpen(self.port);
            NSString *stats=controlLine(fd,@"stats");
            NSString *needle=[NSString stringWithFormat:@" pid=%d ",self.pid];
            BOOL ok=stats&&[[stats stringByAppendingString:@" "] containsString:needle];
            [self.condition lock];self.inputReady=ok;[self.condition unlock];
            if(ok){
                NSString *initial=controlLine(fd,@"skin");
                dispatch_async(dispatch_get_main_queue(),^{APKSurfaceView *v=self.view;if(v.session==self){[v emit:@"stats" value:stats];if(initial){v.lastSkinReply=initial;[v emit:@"skin" value:initial];}}});
                BOOL held=NO;
                int64_t nextSkin=micros()+1000000;
                while(!atomic_load(&self->ended)){
                    @autoreleasepool {
                        [self.condition lock];
                        while(self.pending.count==0&&!atomic_load(&self->ended)&&micros()<nextSkin)
                            [self.condition waitUntilDate:[NSDate dateWithTimeIntervalSinceNow:MAX(.01,(nextSkin-micros())/1000000.0)]];
                        NSString *cmd=nil;
                        if(!atomic_load(&self->ended)&&self.pending.count){cmd=self.pending.firstObject;[self.pending removeObjectAtIndex:0];}
                        [self.condition unlock];
                        if(!cmd){
                            if(atomic_load(&self->ended))break;
                            cmd=@"skin";nextSkin=micros()+1000000;
                        }
                        NSString *reply=controlLine(fd,cmd);
                        if(!reply)break;
                        BOOL reshape=[cmd hasPrefix:@"skin "]||[cmd hasPrefix:@"device "]||[cmd hasPrefix:@"size "]||[cmd hasPrefix:@"rotate "]||[cmd hasPrefix:@"fold "];
                        BOOL action=reshape||[cmd hasPrefix:@"shot "];
                        NSString *skinReply=[cmd isEqualToString:@"skin"]?reply:(reshape?controlLine(fd,@"skin"):nil);
                        if(skinReply){
                            nextSkin=micros()+1000000;
                            dispatch_async(dispatch_get_main_queue(),^{
                                APKSurfaceView *v=self.view;
                                if(v.session==self&&(reshape||![v.lastSkinReply isEqualToString:skinReply])){
                                    v.lastSkinReply=skinReply;[v emit:@"skin" value:skinReply];
                                }
                            });
                        }
                        if(action){
                            dispatch_async(dispatch_get_main_queue(),^{
                                APKSurfaceView *v=self.view;
                                if(v.session==self){
                                    v.actionUntil=micros()+3000000;
                                    if([cmd hasPrefix:@"shot "])v.actionMessage=[NSString stringWithFormat:@"%@ · %@",reply,[cmd substringFromIndex:5]];
                                    else if([reply containsString:@"error"]||[reply containsString:@"failed"]){
                                        v.actionMessage=reply;
                                        if([cmd hasPrefix:@"skin "])[v emit:@"skinError" value:reply];
                                    }
                                    else v.actionMessage=v.chinese?@"设备配置已更新":@"Device configuration updated";
                                    [v updateStatus];
                                }
                            });
                        }
                        if([cmd hasPrefix:@"touch down "])held=YES;
                        if([cmd hasPrefix:@"touch up "]||[cmd hasPrefix:@"touch cancel "])held=NO;
                    }
                }
                if(held)controlLine(fd,@"touch cancel 0 0");
            }
            if(fd>=0)close(fd);
            [self.condition lock];self.inputReady=NO;[self.pending removeAllObjects];[self.condition unlock];
        }
    }];
    NSThread *thread=[[NSThread alloc]initWithBlock:^{
        @autoreleasepool {
            char error[1024]={0};
            ApksimSurfaceClient *client=NULL;
            for(int attempt=0;attempt<8&&!atomic_load(&self->ended);attempt++){
                client=apksim_surface_attach(self.port,NULL,error,sizeof error);
                if(client||!strstr(error,"another surfacewatch"))break;
                [NSThread sleepForTimeInterval:.18];
            }
            if(!client||apksim_surface_pid(client)!=self.pid){
                if(client)apksim_surface_close(client);
                NSString *detail=client?@"PID mismatch":[NSString stringWithUTF8String:error];
                dispatch_async(dispatch_get_main_queue(),^{[self.view message:[@"Feed unavailable: " stringByAppendingString:detail?:@""] zh:[@"画面连接失败：" stringByAppendingString:detail?:@""] session:self];});
                [self end];return;
            }
            int64_t shown=0;
            while(!atomic_load(&self->ended)){
                @autoreleasepool {
                    ApksimSurfaceFrame f;
                    int r=apksim_surface_next(client,&f,100);
                    if(r<0)break;
                    if(r==0)continue;
                    if(f.width<=0||f.height<=0||f.width>16384||f.height>16384)break;
                    __block BOOL accepted=NO;
                    dispatch_sync(dispatch_get_main_queue(),^{accepted=[self.view display:f session:self];});
                    if(!accepted){apksim_surface_release(client,f.seq);break;}
                    if(shown)apksim_surface_release(client,shown);
                    shown=f.seq;
                }
            }
            apksim_surface_close(client);
            if(!atomic_load(&self->ended)){
                dispatch_async(dispatch_get_main_queue(),^{[self.view message:@"Feed disconnected · reconnect to resume" zh:@"画面连接已断开 · 点击重连" session:self];});
            }
            [self end];
        }
    }];
    thread.name=@"apksim IOSurface";thread.qualityOfService=NSQualityOfServiceUserInteractive;[thread start];
}
@end

@implementation APKSurfaceView
- (instancetype)initWithFrame:(NSRect)rect {
    if((self=[super initWithFrame:rect])){
        self.wantsLayer=YES;self.layer.backgroundColor=[NSColor colorWithWhite:.08 alpha:1].CGColor;
        self.screen=[CALayer layer];self.screen.contentsGravity=kCAGravityResizeAspect;
        self.screen.actions=@{@"contents":[NSNull null],@"bounds":[NSNull null],@"position":[NSNull null]};
        [self.layer addSublayer:self.screen];
        self.skinFrame=[CALayer layer];self.skinFrame.hidden=YES;
        self.skinFrame.actions=@{@"contents":[NSNull null],@"bounds":[NSNull null],@"position":[NSNull null]};
        self.skinFrame.contentsGravity=kCAGravityResize;
        [self.layer addSublayer:self.skinFrame];
        [self setAccessibilityLabel:@"Android interactive display"];
    }return self;
}
- (BOOL)isFlipped{return YES;}
- (BOOL)acceptsFirstResponder{return YES;}
- (BOOL)acceptsFirstMouse:(NSEvent*)e{return YES;}
- (void)emit:(NSString*)kind value:(NSString*)value {
    if(self.observer&&value)self.observer((__bridge void*)self,kind.UTF8String,value.UTF8String);
}
- (BOOL)skinActive {
    return self.skinGeometry && self.skinFrame.contents &&
        [self.skinGeometry[@"w"] intValue]==self.pixelsW && [self.skinGeometry[@"h"] intValue]==self.pixelsH;
}
- (void)layout {
    [super layout];
    NSRect b=self.bounds;
    [CATransaction begin];[CATransaction setDisableActions:YES];
    NSRect r=[self deviceRect];self.screen.frame=r;
    BOOL active=[self skinActive];self.skinFrame.hidden=!active;
    if(active){
        NSDictionary *g=self.skinGeometry;
        double ow=[g[@"outerW"] doubleValue],oh=[g[@"outerH"] doubleValue];
        double k=MIN(b.size.width/ow,b.size.height/oh);
        self.skinFrame.frame=NSMakeRect((b.size.width-ow*k)/2,(b.size.height-oh*k)/2,ow*k,oh*k);
        self.screen.cornerRadius=[g[@"radius"] doubleValue]*k;
        self.screen.masksToBounds=YES;
        if(self.skinMask){self.skinMask.frame=self.screen.bounds;self.screen.mask=self.skinMask;}
        else self.screen.mask=nil;
    }else{
        self.screen.cornerRadius=0;self.screen.masksToBounds=NO;self.screen.mask=nil;
    }
    [CATransaction commit];
}
static CGImageRef rotatedPNG(NSString *encoded,int turns){
    if(!encoded.length)return NULL;
    NSData *data=[[NSData alloc]initWithBase64EncodedString:encoded options:0];if(!data)return NULL;
    CGImageSourceRef source=CGImageSourceCreateWithData((__bridge CFDataRef)data,NULL);
    if(!source)return NULL;
    CGImageRef image=CGImageSourceCreateImageAtIndex(source,0,NULL);CFRelease(source);
    if(!image||!(turns&3))return image;
    size_t w=CGImageGetWidth(image),h=CGImageGetHeight(image),ow=(turns&1)?h:w,oh=(turns&1)?w:h;
    CGColorSpaceRef cs=CGColorSpaceCreateDeviceRGB();
    CGContextRef ctx=CGBitmapContextCreate(NULL,ow,oh,8,0,cs,(CGBitmapInfo)kCGImageAlphaPremultipliedLast);CGColorSpaceRelease(cs);
    if(!ctx){CGImageRelease(image);return NULL;}
    CGContextTranslateCTM(ctx,ow/2.0,oh/2.0);CGContextRotateCTM(ctx,(turns&3)*M_PI/2);
    CGContextDrawImage(ctx,CGRectMake(-(double)w/2.0,-(double)h/2.0,w,h),image);
    CGImageRef out=CGBitmapContextCreateImage(ctx);CGContextRelease(ctx);CGImageRelease(image);return out;
}
- (void)setSkinVisual:(NSString*)json {
    self.skinGeometry=nil;self.skinFrame.contents=nil;self.skinMask=nil;
    if(json.length){
        NSDictionary *g=[NSJSONSerialization JSONObjectWithData:[json dataUsingEncoding:NSUTF8StringEncoding] options:0 error:nil];
        if([g isKindOfClass:NSDictionary.class]){
            CGImageRef frame=rotatedPNG(g[@"frame"],[g[@"frameQuarter"] intValue]);
            if(frame){
                self.skinGeometry=g;self.skinFrame.contents=(__bridge id)frame;CGImageRelease(frame);
                CGImageRef mask=rotatedPNG(g[@"mask"],[g[@"maskQuarter"] intValue]);
                if(mask){self.skinMask=[CALayer layer];self.skinMask.contents=(__bridge id)mask;self.skinMask.contentsGravity=kCAGravityResize;CGImageRelease(mask);}
            }else [self emit:@"status" value:self.chinese?@"原生皮肤图像无法解码":@"Native skin image could not be decoded"];
        }
    }
    if(self.touching){[self touch:@"cancel" pos:self.last];self.touching=NO;}
    [self layout];
}
- (void)disconnect {
    [self.statusTimer invalidate];self.statusTimer=nil;
    [self.session end];self.session=nil;self.touching=NO;
    [CATransaction begin];[CATransaction setDisableActions:YES];self.screen.contents=nil;[CATransaction commit];
    self.pixelsW=self.pixelsH=0;self.lastSkinReply=nil;[self setSkinVisual:@""];
}
- (void)connectPID:(int)pid port:(int)port {
    [self disconnect];
    self.frames=self.lastSeq=self.firstUs=self.latencySum=self.maxLatency=self.ringDrops=0;
    self.statusFrames=self.statusLatency=0;self.statusUs=micros();
    self.startedUs=micros();
    [self emit:@"status" value:self.chinese?@"正在连接实时画面…":@"Connecting live display…"];
    if(pid<=0||port<=0||port>65535){[self emit:@"status" value:self.chinese?@"实例控制口尚未就绪":@"Instance control port not ready"];return;}
    APKSession *s=[APKSession new];s.pid=pid;s.port=port;s.view=self;self.session=s;[s start];
    __weak APKSurfaceView *weak=self;
    self.statusTimer=[NSTimer scheduledTimerWithTimeInterval:1 repeats:YES block:^(NSTimer *timer){[weak updateStatus];}];
}
- (void)message:(NSString*)en zh:(NSString*)zh session:(APKSession*)session {
    if(self.session==session){
        [self emit:@"status" value:self.chinese?zh:en];
        self.touching=NO;self.screen.contents=nil;self.pixelsW=self.pixelsH=0;[self layout];
    }
}
- (BOOL)display:(ApksimSurfaceFrame)f session:(APKSession*)session {
    if(self.session!=session||atomic_load(&session->ended))return NO;
    if(self.pixelsW!=f.width||self.pixelsH!=f.height){
        if(self.touching){[session enqueue:@"touch cancel 0 0"];self.touching=NO;}
        self.pixelsW=f.width;self.pixelsH=f.height;[self layout];
    }
    [CATransaction begin];[CATransaction setDisableActions:YES];
    self.screen.contents=(__bridge id)f.surface;
    [CATransaction commit];
    int64_t now=micros(),latency=MAX(0,now-f.presentUs);
    if(!self.firstUs)self.firstUs=now;
    self.frames++;self.lastSeq=f.seq;self.latencySum+=latency;self.maxLatency=MAX(self.maxLatency,latency);self.ringDrops=f.dropped;
    if(self.frames==1)[self updateStatus];
    return YES;
}
- (void)updateStatus {
    APKSession *s=self.session;
    if(!s||atomic_load(&s->ended)||self.frames==0)return;
    int64_t now=micros(),count=self.frames-self.statusFrames;
    double fps=count*1000000.0/MAX(1,now-self.statusUs);
    double avg=count?(self.latencySum-self.statusLatency)/(1000.0*count):0;
    [s.condition lock];BOOL input=s.inputReady;[s.condition unlock];
    NSString *suffix=input?(count?(self.chinese?@"实时":@"Live"):(self.chinese?@"静止 · 等待新帧":@"Idle · waiting for new frames")):(self.chinese?@"输入未连接":@"Input offline");
    if(self.actionUntil>now && self.actionMessage.length) suffix=self.actionMessage;
    [self emit:@"status" value:suffix];
    [self emit:@"telemetry" value:[NSString stringWithFormat:@"{\"width\":%d,\"height\":%d,\"fps\":%.2f,\"ms\":%.3f,\"frames\":%lld,\"drops\":%lld}",self.pixelsW,self.pixelsH,fps,avg,(long long)self.frames,(long long)self.ringDrops]];
    self.statusFrames=self.frames;self.statusUs=now;self.statusLatency=self.latencySum;
}
- (NSRect)deviceRect {
    if(!self.pixelsW||!self.pixelsH)return NSZeroRect;
    NSRect b=self.bounds;double h=b.size.height;
    if([self skinActive]){
        NSDictionary *g=self.skinGeometry;
        double ow=[g[@"outerW"] doubleValue],oh=[g[@"outerH"] doubleValue];
        double k=MIN(b.size.width/ow,h/oh);
        return NSMakeRect((b.size.width-ow*k)/2+[g[@"x"] doubleValue]*k,(h-oh*k)/2+[g[@"y"] doubleValue]*k,self.pixelsW*k,self.pixelsH*k);
    }
    double scale=MAX(0,MIN(b.size.width/self.pixelsW,h/self.pixelsH));
    double w=self.pixelsW*scale,dh=self.pixelsH*scale;
    return NSMakeRect((b.size.width-w)/2,(h-dh)/2,w,dh);
}
- (BOOL)mapEvent:(NSEvent*)event clamp:(BOOL)clamp result:(NSPoint*)p {
    NSRect r=[self deviceRect];NSPoint v=[self convertPoint:event.locationInWindow fromView:nil];
    if(NSIsEmptyRect(r)||(!clamp&&!NSPointInRect(v,r)))return NO;
    p->x=MIN(self.pixelsW-1,MAX(0,floor((v.x-r.origin.x)*self.pixelsW/r.size.width)));
    p->y=MIN(self.pixelsH-1,MAX(0,floor((v.y-r.origin.y)*self.pixelsH/r.size.height)));
    return YES;
}
- (void)touch:(NSString*)kind pos:(NSPoint)p {
    self.last=p;[self.session enqueue:[NSString stringWithFormat:@"touch %@ %.0f %.0f",kind,p.x,p.y]];
}
- (void)mouseDown:(NSEvent*)e {
    NSPoint p;if(![self mapEvent:e clamp:NO result:&p])return;
    [self.window makeFirstResponder:self];self.touching=YES;[self touch:@"down" pos:p];
}
- (void)mouseDragged:(NSEvent*)e {
    NSPoint p;if(self.touching&&[self mapEvent:e clamp:YES result:&p])[self touch:@"move" pos:p];
}
- (void)mouseUp:(NSEvent*)e {
    if(!self.touching)return;NSPoint p=self.last;[self mapEvent:e clamp:YES result:&p];[self touch:@"up" pos:p];self.touching=NO;
}
- (BOOL)resignFirstResponder {if(self.touching){[self touch:@"cancel" pos:self.last];self.touching=NO;}return [super resignFirstResponder];}
- (void)scrollWheel:(NSEvent*)e {
    NSPoint p;if(![self mapEvent:e clamp:NO result:&p])return;
    double dy=e.hasPreciseScrollingDeltas?e.scrollingDeltaY/24:e.scrollingDeltaY;
    if(dy!=0)[self.session enqueue:[NSString stringWithFormat:@"wheel %.0f %.0f %.3f",p.x,p.y,dy]];
}
- (void)keyDown:(NSEvent*)e {
    NSString *key=nil;
    switch(e.keyCode){
        case 36:case 76:key=@"ENTER";break;case 48:key=@"TAB";break;case 51:key=@"DEL";break;
        case 53:key=@"BACK";break;case 117:key=@"FORWARD_DEL";break;
        case 123:key=@"DPAD_LEFT";break;case 124:key=@"DPAD_RIGHT";break;case 125:key=@"DPAD_DOWN";break;case 126:key=@"DPAD_UP";break;
        case 115:key=@"MOVE_HOME";break;case 119:key=@"MOVE_END";break;case 116:key=@"PAGE_UP";break;case 121:key=@"PAGE_DOWN";break;
    }
    NSEventModifierFlags flags=e.modifierFlags;
    NSString *plain=e.charactersIgnoringModifiers.lowercaseString;
    if((flags&NSEventModifierFlagCommand)&&[plain isEqualToString:@"v"]){[self.session enqueue:@"paste"];return;}
    if((flags&(NSEventModifierFlagCommand|NSEventModifierFlagControl))&&plain.length==1){
        unichar ch=[plain characterAtIndex:0];
        if((ch>='a'&&ch<='z')||(ch>='0'&&ch<='9')){
            [self.session enqueue:[NSString stringWithFormat:@"key %@ 1 ctrl",plain.uppercaseString]];return;
        }
    }
    if(key){[self.session enqueue:[@"key " stringByAppendingString:key]];return;}
    NSString *text=e.characters;
    if(text.length&&[text rangeOfCharacterFromSet:NSCharacterSet.controlCharacterSet].location==NSNotFound)
        [self.session enqueue:[@"type64 " stringByAppendingString:[[text dataUsingEncoding:NSUTF8StringEncoding] base64EncodedStringWithOptions:0]]];
}
@end

__attribute__((visibility("default"))) void *apk_live_new(void) {
    return (__bridge_retained void*)[[APKSurfaceView alloc]initWithFrame:NSMakeRect(0,0,600,600)];
}
__attribute__((visibility("default"))) void apk_live_set(void *ptr,int pid,int port,int chinese) {
    APKSurfaceView *view=(__bridge APKSurfaceView*)ptr;view.chinese=chinese;
    [view connectPID:pid port:port];
}
__attribute__((visibility("default"))) void apk_live_close(void *ptr) {
    APKSurfaceView *view=(__bridge_transfer APKSurfaceView*)ptr;[view disconnect];
}
__attribute__((visibility("default"))) void apk_live_skin(void *ptr,const char *json) {
    APKSurfaceView *v=(__bridge APKSurfaceView*)ptr;[v setSkinVisual:json?[NSString stringWithUTF8String:json]:@""];
}
__attribute__((visibility("default"))) void apk_live_observe(void *ptr,LiveObserver observer) {
    APKSurfaceView *v=(__bridge APKSurfaceView*)ptr;v.observer=observer;
}
__attribute__((visibility("default"))) void apk_live_action(void *ptr,const char *line) {
    APKSurfaceView *v=(__bridge APKSurfaceView*)ptr;NSString *cmd=[NSString stringWithUTF8String:line];
    if(!v.session||atomic_load(&v.session->ended))return;
    if([cmd hasPrefix:@"skin "]||[cmd hasPrefix:@"device "]||[cmd hasPrefix:@"rotate "]||[cmd hasPrefix:@"size "]){
        if(v.touching){[v touch:@"cancel" pos:v.last];v.touching=NO;}
    }
    [v.session enqueue:cmd];
}
__attribute__((visibility("default"))) int64_t apk_live_metric(void *ptr,int index) {
    APKSurfaceView *v=(__bridge APKSurfaceView*)ptr;
    switch(index){case 0:return v.frames;case 1:return v.firstUs-v.startedUs;case 2:return v.latencySum;case 3:return v.maxLatency;case 4:return v.ringDrops;case 5:return v.pixelsW;case 6:return v.pixelsH;case 7:return v.lastSeq;default:return 0;}
}
