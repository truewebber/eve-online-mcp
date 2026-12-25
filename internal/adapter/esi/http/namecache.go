package http

import (
	"container/list"
	"sync"
	"time"
)

const (
	maxNameEntries = 50_000
	// Owners rename structures, and CCP renames items and stations.
	nameTTL = 24 * time.Hour
)

type nameItem struct {
	id      int
	name    string
	fetched time.Time
}

type nameCache struct {
	mu    sync.Mutex
	ll    *list.List
	items map[int]*list.Element
}

func newNameCache() *nameCache {
	return &nameCache{ll: list.New(), items: map[int]*list.Element{}}
}

// An expired name stays in names, so it is still shown when ESI cannot give
// a new one. Absent and expired ids are both in toFetch.
type nameHit struct {
	names   map[int]string
	toFetch []int
}

func (c *nameCache) get(ids []int) nameHit {
	c.mu.Lock()
	defer c.mu.Unlock()
	out := nameHit{names: map[int]string{}}
	for _, id := range ids {
		el, ok := c.items[id]
		if !ok {
			out.toFetch = append(out.toFetch, id)

			continue
		}
		item, ok := el.Value.(*nameItem)
		if !ok {
			out.toFetch = append(out.toFetch, id)

			continue
		}
		c.ll.MoveToFront(el)
		out.names[id] = item.name
		if time.Since(item.fetched) >= nameTTL {
			out.toFetch = append(out.toFetch, id)
		}
	}

	return out
}

func (c *nameCache) put(id int, name string) {
	if id == 0 || name == "" {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if el, ok := c.items[id]; ok {
		item, ok := el.Value.(*nameItem)
		if !ok {
			return
		}
		item.name, item.fetched = name, time.Now()
		c.ll.MoveToFront(el)

		return
	}
	c.items[id] = c.ll.PushFront(&nameItem{id: id, name: name, fetched: time.Now()})
	for c.ll.Len() > maxNameEntries {
		el := c.ll.Back()
		if el == nil {
			break
		}
		item, ok := el.Value.(*nameItem)
		if !ok {
			c.ll.Remove(el)

			continue
		}
		c.ll.Remove(el)
		delete(c.items, item.id)
	}
}
