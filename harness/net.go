package main

import (
	"errors"
	"io"
	"net"
	"os"
	"sync"
	"time"

	"raftsim/rt"
)

var (
	errClosed  = errors.New("use of closed connection")
	errRefused = errors.New("connection refused")
	errReset   = errors.New("connection reset by peer")
)

// network is a simulated stream network. Bytes arrive in order after a random
// delay. While a link is cut they wait, as unacknowledged TCP data would.
type network struct {
	mu    sync.Mutex
	rng   *rt.Rand
	tail  float64       // chance of a slow delivery
	worst time.Duration // bound on a slow delivery
	hosts map[string]*listener
	cut   map[link]bool
	slow  map[link]time.Duration
	pipes []*pipe
}

type link struct{ from, to string } // server names, not addresses

type chunk struct {
	at   time.Time
	data []byte
}

// pipe carries one direction of a connection.
type pipe struct {
	link  link
	queue []chunk
	err   error // returned to the reader once the queue is empty
	reset bool  // err overrides queued data
	wake  chan struct{}
}

func newNetwork(rng *rt.Rand) *network {
	return &network{rng: rng, hosts: map[string]*listener{}, cut: map[link]bool{}, slow: map[link]time.Duration{}}
}

func (p *pipe) notify() {
	select {
	case p.wake <- struct{}{}:
	default:
	}
}

// delay draws one delivery time. The caller holds mu.
func (n *network) delay(l link) time.Duration {
	d := 100*time.Microsecond + time.Duration(n.rng.Float64()*float64(900*time.Microsecond))
	if n.rng.Float64() < n.tail {
		d += time.Duration(n.rng.Float64() * float64(n.worst))
	}
	return d + n.slow[l]
}

// setCut opens or closes one direction of a link.
func (n *network) setCut(l link, down bool) {
	n.mu.Lock()
	defer n.mu.Unlock()
	n.cut[l] = down
	n.wakeAll()
}

func (n *network) setSlow(l link, d time.Duration) {
	n.mu.Lock()
	defer n.mu.Unlock()
	n.slow[l] = d
}

// repair restores every link but keeps the usual delays.
func (n *network) repair() {
	n.mu.Lock()
	defer n.mu.Unlock()
	n.cut, n.slow = map[link]bool{}, map[link]time.Duration{}
	n.wakeAll()
}

// heal repairs the network for good.
func (n *network) heal() {
	n.mu.Lock()
	defer n.mu.Unlock()
	n.cut, n.slow = map[link]bool{}, map[link]time.Duration{}
	n.tail = 0
	n.wakeAll()
}

func (n *network) wakeAll() {
	live := n.pipes[:0]
	for _, p := range n.pipes {
		if p.err == nil || len(p.queue) > 0 && !p.reset {
			live = append(live, p)
		}
		p.notify()
	}
	n.pipes = live
}

// resetPeer breaks every connection that touches a server.
func (n *network) resetPeer(name string) {
	n.mu.Lock()
	defer n.mu.Unlock()
	for _, p := range n.pipes {
		if p.link.from == name || p.link.to == name {
			p.err, p.reset = errReset, true
		}
	}
	n.wakeAll()
}

// listener implements raft.StreamLayer for one incarnation of a server.
type listener struct {
	net     *network
	inc     *incarnation
	addr    string
	backlog chan net.Conn
	closed  chan struct{}
	once    bool
}

func (n *network) listen(inc *incarnation, addr string) *listener {
	l := &listener{net: n, inc: inc, addr: addr, backlog: make(chan net.Conn, 64), closed: make(chan struct{})}
	n.mu.Lock()
	defer n.mu.Unlock()
	n.hosts[addr] = l
	return l
}

func (l *listener) Accept() (net.Conn, error) {
	l.inc.fence()
	select {
	case c := <-l.backlog:
		return c, nil
	case <-l.closed:
		return nil, errClosed
	}
}

func (l *listener) Close() error {
	l.net.mu.Lock()
	defer l.net.mu.Unlock()
	if !l.once {
		l.once = true
		close(l.closed)
	}
	if l.net.hosts[l.addr] == l {
		delete(l.net.hosts, l.addr)
	}
	return nil
}

func (l *listener) Addr() net.Addr { return address(l.addr) }

type address string

func (a address) Network() string { return "sim" }
func (a address) String() string  { return string(a) }

func (l *listener) dial(addr string, timeout time.Duration) (net.Conn, error) {
	l.inc.fence()
	if timeout <= 0 {
		timeout = time.Second
	}
	n := l.net
	n.mu.Lock()
	me, peer := l.inc.node.name, nameOf(addr)
	there, back := link{me, peer}, link{peer, me}
	d := n.delay(there) + n.delay(back)
	n.mu.Unlock()
	if d > timeout {
		d = timeout
	}
	time.Sleep(d)
	l.inc.fence()
	n.mu.Lock()
	host, blocked := n.hosts[addr], n.cut[there] || n.cut[back]
	if blocked || d == timeout {
		n.mu.Unlock()
		time.Sleep(timeout - d)
		return nil, os.ErrDeadlineExceeded
	}
	defer n.mu.Unlock()
	if host == nil {
		return nil, errRefused
	}
	out := &pipe{link: there, wake: make(chan struct{}, 1)}
	in := &pipe{link: back, wake: make(chan struct{}, 1)}
	select {
	case host.backlog <- &conn{net: n, inc: host.inc, local: address(addr), remote: address(l.addr), r: out, w: in}:
	default:
		return nil, errRefused
	}
	n.pipes = append(n.pipes, out, in)
	return &conn{net: n, inc: l.inc, local: address(l.addr), remote: address(addr), r: in, w: out}, nil
}

// conn is one end of a connection.
type conn struct {
	net           *network
	inc           *incarnation
	local, remote address
	r, w          *pipe
	closed        bool
	readBy        time.Time
}

// take returns data that has arrived, or how long to wait for more (-1 for no
// known end). The caller holds mu.
func (c *conn) take(p []byte) (n int, wait time.Duration, err error) {
	now, q := time.Now(), c.r
	switch {
	case c.closed:
		return 0, 0, errClosed
	case q.reset:
		return 0, 0, q.err
	case !c.readBy.IsZero() && !c.readBy.After(now):
		return 0, 0, os.ErrDeadlineExceeded
	}
	wait = -1
	if !c.net.cut[q.link] {
		if len(q.queue) > 0 {
			head := &q.queue[0]
			if !head.at.After(now) {
				n = copy(p, head.data)
				head.data = head.data[n:]
				if len(head.data) == 0 {
					q.queue = q.queue[1:]
				}
				return n, 0, nil
			}
			wait = head.at.Sub(now)
		} else if q.err != nil {
			return 0, 0, q.err
		}
	}
	if !c.readBy.IsZero() && (wait < 0 || c.readBy.Sub(now) < wait) {
		wait = c.readBy.Sub(now)
	}
	return 0, wait, nil
}

func (c *conn) Read(p []byte) (int, error) {
	for {
		c.inc.fence()
		c.net.mu.Lock()
		n, wait, err := c.take(p)
		c.net.mu.Unlock()
		if n > 0 || err != nil {
			return n, err
		}
		var timeout <-chan time.Time
		if wait >= 0 {
			timeout = time.After(wait)
		}
		select {
		case <-c.r.wake:
		case <-timeout:
		}
	}
}

func (c *conn) Write(p []byte) (int, error) {
	c.inc.fence()
	c.net.mu.Lock()
	defer c.net.mu.Unlock()
	q := c.w
	switch {
	case c.closed:
		return 0, errClosed
	case q.reset:
		return 0, q.err
	case q.err != nil:
		return 0, errReset
	}
	at := time.Now().Add(c.net.delay(q.link))
	if k := len(q.queue); k > 0 && q.queue[k-1].at.After(at) {
		at = q.queue[k-1].at
	}
	q.queue = append(q.queue, chunk{at, append([]byte(nil), p...)})
	q.notify()
	return len(p), nil
}

func (c *conn) Close() error {
	c.net.mu.Lock()
	defer c.net.mu.Unlock()
	if !c.closed {
		c.closed = true
		if c.w.err == nil {
			c.w.err = io.EOF
		}
		if c.r.err == nil {
			c.r.err = errReset // the peer can no longer write
		}
		c.w.notify()
		c.r.notify()
	}
	return nil
}

func (c *conn) LocalAddr() net.Addr  { return c.local }
func (c *conn) RemoteAddr() net.Addr { return c.remote }

func (c *conn) SetReadDeadline(t time.Time) error {
	c.net.mu.Lock()
	defer c.net.mu.Unlock()
	c.readBy = t
	c.r.notify()
	return nil
}

func (c *conn) SetWriteDeadline(time.Time) error { return nil } // writes never block

func (c *conn) SetDeadline(t time.Time) error { return c.SetReadDeadline(t) }
