//go:build windows

package tray

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"image"
	"image/draw"
	"image/png"
	"runtime"
	"sync"
	"syscall"
	"time"
	"unsafe"

	"github.com/dante-ernande/agent-skyscan/internal/assets"
)

var (
	user32   = syscall.NewLazyDLL("user32.dll")
	shell32  = syscall.NewLazyDLL("shell32.dll")
	gdi32    = syscall.NewLazyDLL("gdi32.dll")
	kernel32 = syscall.NewLazyDLL("kernel32.dll")

	pRegisterClassEx       = user32.NewProc("RegisterClassExW")
	pCreateWindowEx        = user32.NewProc("CreateWindowExW")
	pDefWindowProc         = user32.NewProc("DefWindowProcW")
	pDestroyWindow         = user32.NewProc("DestroyWindow")
	pGetMessage            = user32.NewProc("GetMessageW")
	pTranslateMessage      = user32.NewProc("TranslateMessage")
	pDispatchMessage       = user32.NewProc("DispatchMessageW")
	pPostMessage           = user32.NewProc("PostMessageW")
	pPostQuitMessage       = user32.NewProc("PostQuitMessage")
	pRegisterWindowMessage = user32.NewProc("RegisterWindowMessageW")
	pCreatePopupMenu       = user32.NewProc("CreatePopupMenu")
	pAppendMenu            = user32.NewProc("AppendMenuW")
	pSetMenuDefaultItem    = user32.NewProc("SetMenuDefaultItem")
	pTrackPopupMenu        = user32.NewProc("TrackPopupMenu")
	pDestroyMenu           = user32.NewProc("DestroyMenu")
	pGetCursorPos          = user32.NewProc("GetCursorPos")
	pSetForegroundWindow   = user32.NewProc("SetForegroundWindow")
	pSetTimer              = user32.NewProc("SetTimer")
	pGetSystemMetrics      = user32.NewProc("GetSystemMetrics")
	pCreateIconIndirect    = user32.NewProc("CreateIconIndirect")
	pDestroyIcon           = user32.NewProc("DestroyIcon")
	pShellNotifyIcon       = shell32.NewProc("Shell_NotifyIconW")
	pCreateDIBSection      = gdi32.NewProc("CreateDIBSection")
	pCreateBitmap          = gdi32.NewProc("CreateBitmap")
	pDeleteObject          = gdi32.NewProc("DeleteObject")
	pGetModuleHandle       = kernel32.NewProc("GetModuleHandleW")
)

const (
	wmNull        = 0x0000
	wmDestroy     = 0x0002
	wmClose       = 0x0010
	wmTimer       = 0x0113
	wmLButtonUp   = 0x0202
	wmRButtonUp   = 0x0205
	wmContextMenu = 0x007B
	wmApp         = 0x8000
	wmTray        = wmApp + 1 // clique no ícone
	wmNotify      = wmApp + 2 // aviso pendente (Notify)

	nimAdd        = 0
	nimModify     = 1
	nimDelete     = 2
	nifMessage    = 0x01
	nifIcon       = 0x02
	nifTip        = 0x04
	nifInfo       = 0x10
	niifUser      = 0x04
	niifLargeIcon = 0x20

	mfString       = 0x0000
	mfGrayed       = 0x0001
	mfSeparator    = 0x0800
	tpmRightButton = 0x0002
	tpmBottomAlign = 0x0020
	tpmNoNotify    = 0x0080
	tpmReturnCmd   = 0x0100

	smCxSmIcon = 49
	smCxIcon   = 11
	tipTimer   = 1
)

type wndClassEx struct {
	cbSize        uint32
	style         uint32
	lpfnWndProc   uintptr
	cbClsExtra    int32
	cbWndExtra    int32
	hInstance     uintptr
	hIcon         uintptr
	hCursor       uintptr
	hbrBackground uintptr
	lpszMenuName  *uint16
	lpszClassName *uint16
	hIconSm       uintptr
}

type point struct{ x, y int32 }

type msg struct {
	hwnd    uintptr
	message uint32
	wParam  uintptr
	lParam  uintptr
	time    uint32
	pt      point
	private uint32
}

type guid struct {
	d1 uint32
	d2 uint16
	d3 uint16
	d4 [8]byte
}

// notifyIconData é o NOTIFYICONDATAW (versão do Vista em diante).
type notifyIconData struct {
	cbSize           uint32
	hWnd             uintptr
	uID              uint32
	uFlags           uint32
	uCallbackMessage uint32
	hIcon            uintptr
	szTip            [128]uint16
	dwState          uint32
	dwStateMask      uint32
	szInfo           [256]uint16
	uVersion         uint32
	szInfoTitle      [64]uint16
	dwInfoFlags      uint32
	guidItem         guid
	hBalloonIcon     uintptr
}

type iconInfo struct {
	fIcon    int32
	xHotspot uint32
	yHotspot uint32
	hbmMask  uintptr
	hbmColor uintptr
}

type bitmapInfoHeader struct {
	biSize          uint32
	biWidth         int32
	biHeight        int32
	biPlanes        uint16
	biBitCount      uint16
	biCompression   uint32
	biSizeImage     uint32
	biXPelsPerMeter int32
	biYPelsPerMeter int32
	biClrUsed       uint32
	biClrImportant  uint32
}

// estado do único ícone do processo (o laço de mensagens roda numa thread só).
var st struct {
	mu        sync.Mutex
	hwnd      uintptr
	cfg       Config
	nid       notifyIconData
	bigIcon   uintptr
	recreated uint32 // mensagem "TaskbarCreated": o Explorer reiniciou, o ícone precisa voltar
	title     string
	text      string
	lastClick time.Time
	running   bool
}

// Supported diz se há bandeja neste sistema.
func Supported() bool { return true }

// Run mostra o ícone e roda o laço de mensagens até ctx acabar. Só um por processo.
func Run(ctx context.Context, c Config) error {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	st.mu.Lock()
	if st.running {
		st.mu.Unlock()
		return errors.New("a bandeja já está rodando")
	}
	st.running, st.cfg = true, c
	st.mu.Unlock()

	inst, _, _ := pGetModuleHandle.Call(0)
	class := utf16("SkyScanAgentTray")
	wc := wndClassEx{lpfnWndProc: syscall.NewCallback(wndProc), hInstance: inst, lpszClassName: class}
	wc.cbSize = uint32(unsafe.Sizeof(wc))
	if r, _, err := pRegisterClassEx.Call(uintptr(unsafe.Pointer(&wc))); r == 0 {
		return fmt.Errorf("RegisterClassEx: %w", err)
	}
	// janela comum e invisível (não "message-only"), para receber o aviso TaskbarCreated
	hwnd, _, err := pCreateWindowEx.Call(0, uintptr(unsafe.Pointer(class)), uintptr(unsafe.Pointer(utf16("SkyScan Agent"))),
		0, 0, 0, 0, 0, 0, 0, inst, 0)
	if hwnd == 0 {
		return fmt.Errorf("CreateWindowEx: %w", err)
	}
	recreated, _, _ := pRegisterWindowMessage.Call(uintptr(unsafe.Pointer(utf16("TaskbarCreated"))))

	small := makeIcon(metric(smCxSmIcon, 16))
	st.mu.Lock()
	st.hwnd, st.recreated, st.bigIcon = hwnd, uint32(recreated), makeIcon(metric(smCxIcon, 32))
	st.nid = notifyIconData{hWnd: hwnd, uID: 1, uFlags: nifMessage | nifIcon | nifTip, uCallbackMessage: wmTray, hIcon: small}
	st.nid.cbSize = uint32(unsafe.Sizeof(st.nid))
	setTip(&st.nid, tooltip())
	st.mu.Unlock()

	// no login o Explorer pode ainda não ter a bandeja: tenta de novo por alguns segundos
	for i := 0; i < 20 && !shellNotify(nimAdd); i++ {
		time.Sleep(500 * time.Millisecond)
	}
	pSetTimer.Call(hwnd, tipTimer, 15000, 0)
	go func() { <-ctx.Done(); pPostMessage.Call(hwnd, wmClose, 0, 0) }()

	var m msg
	for {
		r, _, _ := pGetMessage.Call(uintptr(unsafe.Pointer(&m)), 0, 0, 0)
		if int32(r) <= 0 {
			break
		}
		pTranslateMessage.Call(uintptr(unsafe.Pointer(&m)))
		pDispatchMessage.Call(uintptr(unsafe.Pointer(&m)))
	}
	pDestroyIcon.Call(small)
	pDestroyIcon.Call(st.bigIcon)
	return nil
}

// Notify mostra um aviso saindo do ícone (no Windows 10/11 vira uma notificação).
func Notify(title, text string) {
	st.mu.Lock()
	hwnd := st.hwnd
	st.title, st.text = title, text
	st.mu.Unlock()
	if hwnd != 0 {
		pPostMessage.Call(hwnd, wmNotify, 0, 0)
	}
}

func wndProc(hwnd, message, wParam, lParam uintptr) uintptr {
	switch uint32(message) {
	case wmTray:
		switch uint32(lParam) & 0xFFFF {
		case wmLButtonUp:
			click()
		case wmRButtonUp, wmContextMenu:
			showMenu(hwnd)
		}
		return 0
	case wmTimer:
		st.mu.Lock()
		st.nid.uFlags = nifTip
		setTip(&st.nid, tooltip())
		st.mu.Unlock()
		shellNotify(nimModify)
		return 0
	case wmNotify:
		st.mu.Lock()
		st.nid.uFlags = nifInfo
		copyUTF16(st.nid.szInfoTitle[:], st.title)
		copyUTF16(st.nid.szInfo[:], st.text)
		st.nid.dwInfoFlags = niifUser | niifLargeIcon
		st.nid.hBalloonIcon = st.bigIcon
		st.mu.Unlock()
		shellNotify(nimModify)
		return 0
	case wmClose:
		pDestroyWindow.Call(hwnd)
		return 0
	case wmDestroy:
		shellNotify(nimDelete)
		pPostQuitMessage.Call(0)
		return 0
	}
	st.mu.Lock()
	recreated := st.recreated
	st.mu.Unlock()
	if recreated != 0 && uint32(message) == recreated {
		st.mu.Lock()
		st.nid.uFlags = nifMessage | nifIcon | nifTip
		st.mu.Unlock()
		shellNotify(nimAdd)
		return 0
	}
	r, _, _ := pDefWindowProc.Call(hwnd, message, wParam, lParam)
	return r
}

// click: um clique abre o painel (o duplo clique não abre duas vezes).
func click() {
	st.mu.Lock()
	if time.Since(st.lastClick) < time.Second {
		st.mu.Unlock()
		return
	}
	st.lastClick = time.Now()
	f := st.cfg.OnClick
	st.mu.Unlock()
	if f != nil {
		go f()
	}
}

func showMenu(hwnd uintptr) {
	st.mu.Lock()
	build := st.cfg.Menu
	st.mu.Unlock()
	if build == nil {
		return
	}
	items := build()
	menu, _, _ := pCreatePopupMenu.Call()
	if menu == 0 {
		return
	}
	defer pDestroyMenu.Call(menu)
	for i, it := range items {
		if it.Label == "" {
			pAppendMenu.Call(menu, mfSeparator, 0, 0)
			continue
		}
		flags := uintptr(mfString)
		if it.Disabled {
			flags |= mfGrayed
		}
		pAppendMenu.Call(menu, flags, uintptr(i+1), uintptr(unsafe.Pointer(utf16(it.Label))))
		if it.Default {
			pSetMenuDefaultItem.Call(menu, uintptr(i+1), 0)
		}
	}
	var p point
	pGetCursorPos.Call(uintptr(unsafe.Pointer(&p)))
	pSetForegroundWindow.Call(hwnd) // senão o menu não fecha ao clicar fora
	cmd, _, _ := pTrackPopupMenu.Call(menu, tpmReturnCmd|tpmRightButton|tpmNoNotify|tpmBottomAlign,
		uintptr(p.x), uintptr(p.y), 0, hwnd, 0)
	pPostMessage.Call(hwnd, wmNull, 0, 0)
	if i := int(cmd) - 1; i >= 0 && i < len(items) && items[i].Action != nil && !items[i].Disabled {
		go items[i].Action()
	}
}

func shellNotify(action uintptr) bool {
	st.mu.Lock()
	nid := st.nid
	st.mu.Unlock()
	r, _, _ := pShellNotifyIcon.Call(action, uintptr(unsafe.Pointer(&nid)))
	return r != 0
}

func tooltip() string {
	if st.cfg.Tooltip == nil {
		return "SkyScan Agent"
	}
	return st.cfg.Tooltip()
}

func setTip(n *notifyIconData, s string) { copyUTF16(n.szTip[:], s) }

// copyUTF16 copia [s] para um campo fixo do Windows, cortando para caber com o zero final.
func copyUTF16(dst []uint16, s string) {
	u, _ := syscall.UTF16FromString(s)
	if len(u) > len(dst) {
		u = append(u[:len(dst)-1], 0)
	}
	copy(dst, u)
	for i := len(u); i < len(dst); i++ {
		dst[i] = 0
	}
}

func utf16(s string) *uint16 {
	p, _ := syscall.UTF16PtrFromString(s)
	return p
}

func metric(index, fallback int) int {
	v, _, _ := pGetSystemMetrics.Call(uintptr(index))
	if int(v) <= 0 {
		return fallback
	}
	return int(v)
}

// iconBGRA devolve os pixels do ícone de [px] (PNG embutido) em BGRA, de cima para baixo, alfa direto.
func iconBGRA(px int) (w, h int, bgra []byte) {
	img, err := png.Decode(bytes.NewReader(assets.IconPNG(px)))
	if err != nil {
		return 0, 0, nil
	}
	rgba := image.NewNRGBA(img.Bounds())
	draw.Draw(rgba, rgba.Bounds(), img, img.Bounds().Min, draw.Src)
	w, h = rgba.Bounds().Dx(), rgba.Bounds().Dy()
	bgra = make([]byte, w*h*4)
	for i := 0; i < w*h; i++ {
		r, g, b, a := rgba.Pix[i*4], rgba.Pix[i*4+1], rgba.Pix[i*4+2], rgba.Pix[i*4+3]
		bgra[i*4], bgra[i*4+1], bgra[i*4+2], bgra[i*4+3] = b, g, r, a
	}
	return w, h, bgra
}

// makeIcon cria um HICON de 32 bits com transparência a partir do PNG embutido.
func makeIcon(px int) uintptr {
	w, h, pix := iconBGRA(px)
	if pix == nil {
		return 0
	}
	bi := bitmapInfoHeader{biWidth: int32(w), biHeight: -int32(h), biPlanes: 1, biBitCount: 32}
	bi.biSize = uint32(unsafe.Sizeof(bi))
	var bits unsafe.Pointer
	color, _, _ := pCreateDIBSection.Call(0, uintptr(unsafe.Pointer(&bi)), 0, uintptr(unsafe.Pointer(&bits)), 0, 0)
	if color == 0 || bits == nil {
		return 0
	}
	defer pDeleteObject.Call(color)
	copy(unsafe.Slice((*byte)(bits), len(pix)), pix)
	mask, _, _ := pCreateBitmap.Call(uintptr(w), uintptr(h), 1, 1, 0)
	defer pDeleteObject.Call(mask)
	ii := iconInfo{fIcon: 1, hbmMask: mask, hbmColor: color}
	icon, _, _ := pCreateIconIndirect.Call(uintptr(unsafe.Pointer(&ii)))
	return icon
}
