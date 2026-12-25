//go:build linux

package ui

import (
	"encoding/binary"
	"os"
	"strings"
	"sync"
	"unsafe"

	"github.com/ebitengine/purego"
)

const (
	xcbAtomCardinal              = 6
	xcbAtomWindow                = 33
	xcbClientMessage             = 33
	xcbEventSubstructureNotify   = 1 << 19
	xcbEventSubstructureRedirect = 1 << 20
	xcbConfigWindowStackMode     = 1 << 6
	xcbStackModeAbove            = 0
	netWMStateRemove             = 0
	ewmhSourcePager              = 2
	ewmhAllDesktops              = 0xFFFFFFFF
)

type xcbScreen struct {
	Root, DefaultColormap, WhitePixel, BlackPixel, CurrentInputMasks uint32
	WidthPixels, HeightPixels, WidthMillimeters, HeightMillimeters   uint16
	MinInstalledMaps, MaxInstalledMaps                               uint16
	RootVisual                                                       uint32
	BackingStores, SaveUnders, RootDepth, AllowedDepthsLength        uint8
}

type xcbScreenIterator struct {
	Data       *xcbScreen
	Remaining  int32
	ByteOffset int32
}

type xcbVoidCookie struct{ Sequence uint32 }
type xcbAtomCookie struct{ Sequence uint32 }
type xcbPropertyCookie struct{ Sequence uint32 }

type xcbAtomReply struct {
	ResponseType uint8
	Padding      uint8
	Sequence     uint16
	Length       uint32
	Atom         uint32
}

type xcbPropertyReply struct {
	ResponseType uint8
	Format       uint8
	Sequence     uint16
	Length       uint32
	Type         uint32
	BytesAfter   uint32
	ValueLength  uint32
	Pad          [12]byte
}

type xcbClientEvent struct {
	ResponseType uint8
	Format       uint8
	Sequence     uint16
	Window, Type uint32
	Data         [20]byte
}

type raiseXCBAPI struct {
	connect            func(*byte, *int32) uintptr
	disconnect         func(uintptr)
	connectionHasError func(uintptr) int32
	getSetup           func(uintptr) unsafe.Pointer
	rootsIterator      func(unsafe.Pointer) xcbScreenIterator
	internAtom         func(uintptr, uint8, uint16, *byte) xcbAtomCookie
	internAtomReply    func(uintptr, xcbAtomCookie, *unsafe.Pointer) *xcbAtomReply
	getProperty        func(uintptr, uint8, uint32, uint32, uint32, uint32, uint32) xcbPropertyCookie
	getPropertyReply   func(uintptr, xcbPropertyCookie, *unsafe.Pointer) *xcbPropertyReply
	getPropertyValue   func(*xcbPropertyReply) unsafe.Pointer
	getPropertyLength  func(*xcbPropertyReply) int32
	mapWindow          func(uintptr, uint32) xcbVoidCookie
	configureWindow    func(uintptr, uint32, uint16, *uint32) xcbVoidCookie
	sendEvent          func(uintptr, uint8, uint32, uint32, *byte) xcbVoidCookie
	flush              func(uintptr) int32
	free               func(unsafe.Pointer)
}

var (
	raiseXCBOnce sync.Once
	raiseXCB     *raiseXCBAPI
)

func loadRaiseXCB() *raiseXCBAPI {
	raiseXCBOnce.Do(func() {
		libxcb, err := purego.Dlopen("libxcb.so.1", purego.RTLD_NOW|purego.RTLD_LOCAL)
		if err != nil {
			return
		}
		libc, err := purego.Dlopen("libc.so.6", purego.RTLD_NOW|purego.RTLD_LOCAL)
		if err != nil {
			purego.Dlclose(libxcb)
			return
		}
		api := &raiseXCBAPI{}
		purego.RegisterLibFunc(&api.connect, libxcb, "xcb_connect")
		purego.RegisterLibFunc(&api.disconnect, libxcb, "xcb_disconnect")
		purego.RegisterLibFunc(&api.connectionHasError, libxcb, "xcb_connection_has_error")
		purego.RegisterLibFunc(&api.getSetup, libxcb, "xcb_get_setup")
		purego.RegisterLibFunc(&api.rootsIterator, libxcb, "xcb_setup_roots_iterator")
		purego.RegisterLibFunc(&api.internAtom, libxcb, "xcb_intern_atom")
		purego.RegisterLibFunc(&api.internAtomReply, libxcb, "xcb_intern_atom_reply")
		purego.RegisterLibFunc(&api.getProperty, libxcb, "xcb_get_property")
		purego.RegisterLibFunc(&api.getPropertyReply, libxcb, "xcb_get_property_reply")
		purego.RegisterLibFunc(&api.getPropertyValue, libxcb, "xcb_get_property_value")
		purego.RegisterLibFunc(&api.getPropertyLength, libxcb, "xcb_get_property_value_length")
		purego.RegisterLibFunc(&api.mapWindow, libxcb, "xcb_map_window")
		purego.RegisterLibFunc(&api.configureWindow, libxcb, "xcb_configure_window")
		purego.RegisterLibFunc(&api.sendEvent, libxcb, "xcb_send_event")
		purego.RegisterLibFunc(&api.flush, libxcb, "xcb_flush")
		purego.RegisterLibFunc(&api.free, libc, "free")
		raiseXCB = api
	})
	return raiseXCB
}

func buildClientMessage(winID, msgType uint32, data [5]uint32) xcbClientEvent {
	ev := xcbClientEvent{
		ResponseType: xcbClientMessage,
		Format:       32,
		Window:       winID,
		Type:         msgType,
	}
	for i, word := range data {
		binary.LittleEndian.PutUint32(ev.Data[i*4:], word)
	}
	return ev
}

func (api *raiseXCBAPI) atom(conn uintptr, name string) uint32 {
	buf := append([]byte(name), 0)
	cookie := api.internAtom(conn, 0, uint16(len(name)), &buf[0])
	reply := api.internAtomReply(conn, cookie, nil)
	if reply == nil {
		return 0
	}
	atom := reply.Atom
	api.free(unsafe.Pointer(reply))
	return atom
}

func (api *raiseXCBAPI) getUint32List(conn uintptr, winID, prop, propType, longLen uint32) []uint32 {
	if prop == 0 {
		return nil
	}
	cookie := api.getProperty(conn, 0, winID, prop, propType, 0, longLen)
	reply := api.getPropertyReply(conn, cookie, nil)
	if reply == nil {
		return nil
	}
	defer api.free(unsafe.Pointer(reply))
	byteLen := int(api.getPropertyLength(reply))
	if byteLen < 4 || reply.Format != 32 {
		return nil
	}
	valPtr := api.getPropertyValue(reply)
	if valPtr == nil {
		return nil
	}
	count := byteLen / 4
	raw := unsafe.Slice((*uint32)(valPtr), count)
	out := make([]uint32, count)
	copy(out, raw)
	return out
}

func (api *raiseXCBAPI) sendToRoot(conn uintptr, root, winID, msgType uint32, data [5]uint32) {
	if msgType == 0 {
		return
	}
	ev := buildClientMessage(winID, msgType, data)
	const mask = xcbEventSubstructureNotify | xcbEventSubstructureRedirect
	api.sendEvent(conn, 0, root, mask, (*byte)(unsafe.Pointer(&ev)))
}

// raiseCurrentProcessWindow 在 Linux X11 下通过 EWMH Pager 协议（source_indication=2）
// 将当前进程拥有的顶层窗口切到当前桌面、解除最小化并置顶激活，以绕过焦点窃取保护。
func raiseCurrentProcessWindow() bool {
	if strings.TrimSpace(os.Getenv("DISPLAY")) == "" {
		return false
	}
	api := loadRaiseXCB()
	if api == nil {
		return false
	}
	conn := api.connect(nil, nil)
	if conn == 0 {
		return false
	}
	defer api.disconnect(conn)
	if api.connectionHasError(conn) != 0 {
		return false
	}
	setup := api.getSetup(conn)
	if setup == nil {
		return false
	}
	iter := api.rootsIterator(setup)
	if iter.Data == nil {
		return false
	}
	root := iter.Data.Root

	clientListAtom := api.atom(conn, "_NET_CLIENT_LIST")
	wmPIDAtom := api.atom(conn, "_NET_WM_PID")
	activeAtom := api.atom(conn, "_NET_ACTIVE_WINDOW")
	stateAtom := api.atom(conn, "_NET_WM_STATE")
	hiddenAtom := api.atom(conn, "_NET_WM_STATE_HIDDEN")
	desktopAtom := api.atom(conn, "_NET_WM_DESKTOP")
	curDesktopAtom := api.atom(conn, "_NET_CURRENT_DESKTOP")
	if clientListAtom == 0 || wmPIDAtom == 0 || activeAtom == 0 {
		return false
	}

	myPID := uint32(os.Getpid())
	clients := api.getUint32List(conn, root, clientListAtom, xcbAtomWindow, 4096)
	var matched []uint32
	for _, winID := range clients {
		pids := api.getUint32List(conn, winID, wmPIDAtom, xcbAtomCardinal, 1)
		if len(pids) > 0 && pids[0] == myPID {
			matched = append(matched, winID)
		}
	}
	if len(matched) == 0 {
		return false
	}

	curDesktop := uint32(ewmhAllDesktops)
	if cd := api.getUint32List(conn, root, curDesktopAtom, xcbAtomCardinal, 1); len(cd) > 0 {
		curDesktop = cd[0]
	}

	for _, winID := range matched {
		if wd := api.getUint32List(conn, winID, desktopAtom, xcbAtomCardinal, 1); len(wd) > 0 {
			targetDesktop := wd[0]
			if targetDesktop != ewmhAllDesktops && curDesktop != ewmhAllDesktops && targetDesktop != curDesktop {
				api.sendToRoot(conn, root, root, curDesktopAtom, [5]uint32{targetDesktop, 0, 0, 0, 0})
			}
		}
		if stateAtom != 0 && hiddenAtom != 0 {
			api.sendToRoot(conn, root, winID, stateAtom, [5]uint32{netWMStateRemove, hiddenAtom, 0, ewmhSourcePager, 0})
		}
		api.mapWindow(conn, winID)
		stackMode := uint32(xcbStackModeAbove)
		api.configureWindow(conn, winID, xcbConfigWindowStackMode, &stackMode)
		api.sendToRoot(conn, root, winID, activeAtom, [5]uint32{ewmhSourcePager, 0, 0, 0, 0})
	}
	api.flush(conn)
	return true
}
