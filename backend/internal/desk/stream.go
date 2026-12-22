package desk

import (
	"encoding/json"
	"time"
)

// message is one SSE message.
type message struct {
	event, id string
	data      []byte
	foreign   bool // of another computer (remote.go)
}

// send hands a message to every stream. Call with mu held.
func (d *Desk) send(msg message) {
	for c := range d.subs {
		select {
		case c <- msg:
		default: // too slow: drop it, it reconnects and gets the tree again
			delete(d.subs, c)
			close(c)
		}
	}
}

// subscribe returns a channel of every message from now on.
func (d *Desk) subscribe() (chan message, func()) {
	c := make(chan message, 256)
	d.mu.Lock()
	d.subs[c] = true
	d.mu.Unlock()
	return c, func() {
		d.mu.Lock()
		if d.subs[c] {
			delete(d.subs, c)
			close(c)
		}
		d.mu.Unlock()
	}
}

// flushTree sends the tree to every stream when it changed.
func (d *Desk) flushTree() {
	d.mu.Lock()
	defer d.mu.Unlock()
	if !d.dirty {
		return
	}
	d.dirty = false
	b, _ := json.Marshal(d.tree())
	d.send(message{event: "tree", data: b})
}

// TreeEvery is how often at most the tree goes out on the stream
// (150 ms).
const TreeEvery = 150 * time.Millisecond

// Run applies queued hook events in arrival order and pushes the tree to
// the streams, at most every TreeEvery, until stop is closed.
func (d *Desk) Run(stop <-chan struct{}) {
	d.mu.Lock()
	d.ran = true
	d.mu.Unlock()
	if d.listRuns != nil {
		go d.runs.recover(d.listRuns())
	}
	d.discover()
	flush := time.NewTicker(TreeEvery)
	defer flush.Stop()
	slow := time.NewTicker(time.Second)
	defer slow.Stop()
	n := 0
	for {
		select {
		case <-stop:
			return
		case q := <-d.queue:
			w := d.Apply(q.ev)
			if q.reply != nil {
				q.reply <- w
			}
		case <-flush.C:
			d.flushTree()
		case <-slow.C:
			n++
			d.discover()
			d.sweep(d.now())
			d.refreshAgents()
			if n%2 == 0 {
				d.tailWorking()
				d.settleTurns(d.now())
			}
		}
	}
}
