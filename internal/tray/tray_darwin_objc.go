//go:build darwin && cgo

package tray

// Parte em Objective-C do ícone na barra de menus (NSStatusItem). Fica num arquivo separado porque o arquivo
// com //export (tray_darwin.go) não pode ter definições em C.

/*
#cgo CFLAGS: -x objective-c -fobjc-arc
#cgo LDFLAGS: -framework Cocoa -framework CoreGraphics
#import <Cocoa/Cocoa.h>
#import <CoreGraphics/CoreGraphics.h>
#include <stdlib.h>

extern void goTrayAction(int index);
extern char *goTrayMenu(void);
extern char *goTrayTooltip(void);

@interface SkyTray : NSObject <NSMenuDelegate>
@property(strong) NSStatusItem *item;
@end

@implementation SkyTray
// O menu é montado na hora de abrir: linhas "índice<TAB>marcas<TAB>texto"; marcas: d = desligado, s = separador.
- (void)menuNeedsUpdate:(NSMenu *)menu {
	[menu removeAllItems];
	char *spec = goTrayMenu();
	NSString *all = [NSString stringWithUTF8String:spec];
	free(spec);
	for (NSString *line in [all componentsSeparatedByString:@"\n"]) {
		NSArray<NSString *> *f = [line componentsSeparatedByString:@"\t"];
		if (f.count < 3) continue;
		if ([f[1] containsString:@"s"]) {
			[menu addItem:[NSMenuItem separatorItem]];
			continue;
		}
		NSMenuItem *it = [[NSMenuItem alloc] initWithTitle:f[2] action:@selector(pick:) keyEquivalent:@""];
		it.target = self;
		it.tag = f[0].integerValue;
		it.enabled = ![f[1] containsString:@"d"];
		[menu addItem:it];
	}
}
- (void)pick:(NSMenuItem *)sender {
	goTrayAction((int)sender.tag);
}
- (void)refresh:(NSTimer *)timer {
	char *tip = goTrayTooltip();
	self.item.button.toolTip = [NSString stringWithUTF8String:tip];
	free(tip);
}
@end

static SkyTray *skyTray;

// skyTrayCanRun: há uma sessão gráfica (alguém logado na tela)? Sem ela o Cocoa não tem onde desenhar.
static int skyTrayCanRun(void) {
	CFDictionaryRef d = CGSessionCopyCurrentDictionary();
	if (d == NULL) return 0;
	CFRelease(d);
	return 1;
}

static void skyTrayRun(const void *png1, int n1, const void *png2, int n2) {
	@autoreleasepool {
		[NSApplication sharedApplication];
		[NSApp setActivationPolicy:NSApplicationActivationPolicyAccessory]; // sem ícone no Dock
		skyTray = [SkyTray new];
		skyTray.item = [[NSStatusBar systemStatusBar] statusItemWithLength:NSSquareStatusItemLength];
		NSImage *img = [[NSImage alloc] initWithSize:NSMakeSize(18, 18)];
		NSBitmapImageRep *r1 = [[NSBitmapImageRep alloc] initWithData:[NSData dataWithBytes:png1 length:n1]];
		NSBitmapImageRep *r2 = [[NSBitmapImageRep alloc] initWithData:[NSData dataWithBytes:png2 length:n2]];
		if (r1) { r1.size = NSMakeSize(18, 18); [img addRepresentation:r1]; }
		if (r2) { r2.size = NSMakeSize(18, 18); [img addRepresentation:r2]; }
		img.template = YES; // o macOS pinta de preto ou branco conforme o tema
		skyTray.item.button.image = img;
		NSMenu *menu = [NSMenu new];
		menu.autoenablesItems = NO;
		menu.delegate = skyTray;
		skyTray.item.menu = menu;
		[skyTray refresh:nil];
		[NSTimer scheduledTimerWithTimeInterval:15 target:skyTray selector:@selector(refresh:) userInfo:nil repeats:YES];
		[NSApp run];
		[[NSStatusBar systemStatusBar] removeStatusItem:skyTray.item];
	}
}

// skyTrayStop pede ao laço do Cocoa para parar (de qualquer thread).
static void skyTrayStop(void) {
	dispatch_async(dispatch_get_main_queue(), ^{
		[NSApp stop:nil];
		// stop: só vale depois do próximo evento: manda um vazio para o laço acordar
		NSEvent *e = [NSEvent otherEventWithType:NSEventTypeApplicationDefined location:NSZeroPoint modifierFlags:0
		                               timestamp:0 windowNumber:0 context:nil subtype:0 data1:0 data2:0];
		[NSApp postEvent:e atStart:YES];
	});
}
*/
import "C"

import "unsafe"

func canRun() bool { return C.skyTrayCanRun() == 1 }

func runLoop(png1, png2 []byte) {
	C.skyTrayRun(unsafe.Pointer(&png1[0]), C.int(len(png1)), unsafe.Pointer(&png2[0]), C.int(len(png2)))
}

func stopLoop() { C.skyTrayStop() }
