package ui

import (
	"container/list"

	"github.com/vivaui/viva/gfx"
)

type mediaCacheEntry struct {
	id     int
	bitmap gfx.Bitmap
	bytes  int64
}

type mediaBitmapCache struct {
	maxBytes int64
	bytes    int64
	entries  map[int]*list.Element
	order    list.List
}

func newMediaBitmapCache(maxBytes int64) *mediaBitmapCache {
	if maxBytes <= 0 {
		maxBytes = maxMediaCacheBytes
	}
	return &mediaBitmapCache{
		maxBytes: maxBytes,
		entries:  make(map[int]*list.Element),
	}
}

func (c *mediaBitmapCache) Get(id int) (gfx.Bitmap, bool) {
	if c == nil || id == 0 {
		return gfx.Bitmap{}, false
	}
	e, ok := c.entries[id]
	if !ok {
		return gfx.Bitmap{}, false
	}
	c.order.MoveToBack(e)
	return e.Value.(*mediaCacheEntry).bitmap, true
}

func (c *mediaBitmapCache) Put(id int, bm gfx.Bitmap) {
	if c == nil || id == 0 || bm.Width <= 0 || bm.Height <= 0 {
		return
	}
	size := int64(len(bm.Pix))
	if size > c.maxBytes || size == 0 {
		if old := c.entries[id]; old != nil {
			c.remove(old)
		}
		return
	}
	if old := c.entries[id]; old != nil {
		entry := old.Value.(*mediaCacheEntry)
		c.bytes -= entry.bytes
		entry.bitmap, entry.bytes = bm, size
		c.order.MoveToBack(old)
	} else {
		c.entries[id] = c.order.PushBack(&mediaCacheEntry{id: id, bitmap: bm, bytes: size})
	}
	c.bytes += size
	for c.bytes > c.maxBytes {
		c.remove(c.order.Front())
	}
}

func (c *mediaBitmapCache) remove(e *list.Element) {
	entry := c.order.Remove(e).(*mediaCacheEntry)
	delete(c.entries, entry.id)
	c.bytes -= entry.bytes
}

func (c *mediaBitmapCache) Clear() {
	if c == nil {
		return
	}
	clear(c.entries)
	c.order.Init()
	c.bytes = 0
}

func (c *mediaBitmapCache) Bytes() int64 {
	if c == nil {
		return 0
	}
	return c.bytes
}

func (c *mediaBitmapCache) Len() int {
	if c == nil {
		return 0
	}
	return len(c.entries)
}
