//go:build linux

package ui

import (
	"encoding/binary"
	"testing"
)

func TestBuildClientMessageEncoding(t *testing.T) {
	ev := buildClientMessage(0x123456, 0x789, [5]uint32{ewmhSourcePager, 0, 0, 0, 0})
	if ev.ResponseType != xcbClientMessage || ev.Format != 32 {
		t.Fatalf("unexpected header: %+v", ev)
	}
	if ev.Window != 0x123456 || ev.Type != 0x789 {
		t.Fatalf("unexpected target/type: %+v", ev)
	}
	if got := binary.LittleEndian.Uint32(ev.Data[0:4]); got != ewmhSourcePager {
		t.Fatalf("source indication = %d, want %d", got, ewmhSourcePager)
	}
	for i := 1; i < 5; i++ {
		if got := binary.LittleEndian.Uint32(ev.Data[i*4 : (i+1)*4]); got != 0 {
			t.Fatalf("word[%d] = %d, want 0", i, got)
		}
	}

	unhide := buildClientMessage(0x22, 0x33, [5]uint32{netWMStateRemove, 0x44, 0, ewmhSourcePager, 0})
	if binary.LittleEndian.Uint32(unhide.Data[0:4]) != netWMStateRemove ||
		binary.LittleEndian.Uint32(unhide.Data[4:8]) != 0x44 ||
		binary.LittleEndian.Uint32(unhide.Data[12:16]) != ewmhSourcePager {
		t.Fatalf("unexpected unhide frame: %+v", unhide)
	}
}

func TestRaiseCurrentProcessWindowEmptyDisplay(t *testing.T) {
	t.Setenv("DISPLAY", "")
	if raiseCurrentProcessWindow() {
		t.Fatal("expected false when DISPLAY is empty")
	}
}
