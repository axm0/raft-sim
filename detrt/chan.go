package detrt

// Chan stands in for a Go channel. A nil *Chan behaves like a nil channel.
type Chan[T any] struct {
	id     uint64
	size   int
	buf    []T
	closed bool
	recvq  []*RecvCase[T]
	sendq  []*SendCase[T]
}

// MakeChan mirrors make(chan T, size).
func MakeChan[T any](size int) *Chan[T] {
	s.chans++
	return &Chan[T]{id: s.chans, size: size}
}

// wait is one blocked select (or single channel operation).
type wait struct {
	g    *gor
	done bool
	idx  int
}

func (w *wait) live() bool { return !w.done && !w.g.dead }

func (w *wait) finish(idx int) {
	w.done, w.idx = true, idx
	s.ready(w.g)
}

// Case is one arm of a select.
type Case interface {
	ready() bool
	fire()
	enqueue(w *wait, idx int)
	dequeue()
}

// RecvCase is a receive arm; V and OK hold the result.
type RecvCase[T any] struct {
	c   *Chan[T]
	V   T
	OK  bool
	w   *wait
	idx int
}

// SendCase is a send arm.
type SendCase[T any] struct {
	c   *Chan[T]
	v   T
	w   *wait
	idx int
}

func (c *Chan[T]) CaseRecv() *RecvCase[T]    { return &RecvCase[T]{c: c} }
func (c *Chan[T]) CaseSend(v T) *SendCase[T] { return &SendCase[T]{c: c, v: v} }

func (c *Chan[T]) receiver() *RecvCase[T] {
	for len(c.recvq) > 0 {
		if c.recvq[0].w.live() {
			return c.recvq[0]
		}
		c.recvq = c.recvq[1:]
	}
	return nil
}

func (c *Chan[T]) sender() *SendCase[T] {
	for len(c.sendq) > 0 {
		if c.sendq[0].w.live() {
			return c.sendq[0]
		}
		c.sendq = c.sendq[1:]
	}
	return nil
}

func (r *RecvCase[T]) ready() bool {
	c := r.c
	return c != nil && (len(c.buf) > 0 || c.closed || c.sender() != nil)
}

func (r *RecvCase[T]) fire() {
	c := r.c
	s.mix(c.id, 1)
	from := c.sender()
	switch {
	case len(c.buf) > 0:
		r.V, r.OK = c.buf[0], true
		c.buf = c.buf[1:]
		if from != nil {
			c.buf = append(c.buf, from.v)
			from.w.finish(from.idx)
		}
	case from != nil:
		r.V, r.OK = from.v, true
		from.w.finish(from.idx)
	}
}

func (r *RecvCase[T]) enqueue(w *wait, idx int) {
	r.w, r.idx = w, idx
	if r.c != nil {
		r.c.recvq = append(r.c.recvq, r)
	}
}

func (r *RecvCase[T]) dequeue() {
	if r.c != nil {
		r.c.recvq = without(r.c.recvq, r)
	}
}

func (x *SendCase[T]) ready() bool {
	c := x.c
	return c != nil && (c.closed || len(c.buf) < c.size || c.receiver() != nil)
}

func (x *SendCase[T]) fire() {
	c := x.c
	if c.closed {
		panic("send on closed channel")
	}
	s.mix(c.id, 2)
	if to := c.receiver(); to != nil {
		to.V, to.OK = x.v, true
		to.w.finish(to.idx)
		return
	}
	c.buf = append(c.buf, x.v)
}

func (x *SendCase[T]) enqueue(w *wait, idx int) {
	x.w, x.idx = w, idx
	if x.c != nil {
		x.c.sendq = append(x.c.sendq, x)
	}
}

func (x *SendCase[T]) dequeue() {
	if x.c != nil {
		x.c.sendq = without(x.c.sendq, x)
	}
}

func without[E comparable](q []E, e E) []E {
	for i := range q {
		if q[i] == e {
			return append(q[:i:i], q[i+1:]...)
		}
	}
	return q
}

// Select mirrors a select statement. It returns the index of the arm that ran,
// or -1 for the default arm.
func Select(hasDefault bool, cases ...Case) int {
	Yield()
	var ready []int
	for i, c := range cases {
		if c.ready() {
			ready = append(ready, i)
		}
	}
	if len(ready) > 0 {
		i := ready[0]
		if len(ready) > 1 {
			i = ready[s.rng.IntN(len(ready))]
		}
		cases[i].fire()
		return i
	}
	if hasDefault {
		return -1
	}
	w := &wait{g: s.cur}
	for i, c := range cases {
		c.enqueue(w, i)
	}
	s.park()
	for _, c := range cases {
		c.dequeue()
	}
	return w.idx
}

// Block mirrors select{}.
func Block() { s.park(); panic("detrt: woken from Block") }

func (c *Chan[T]) trySend(v T) {
	if x := c.CaseSend(v); x.ready() {
		x.fire()
	}
}

// Send mirrors c <- v.
func (c *Chan[T]) Send(v T) { Select(false, c.CaseSend(v)) }

// Recv mirrors <-c.
func (c *Chan[T]) Recv() T {
	r := c.CaseRecv()
	Select(false, r)
	return r.V
}

// Recv2 mirrors v, ok := <-c.
func (c *Chan[T]) Recv2() (T, bool) {
	r := c.CaseRecv()
	Select(false, r)
	return r.V, r.OK
}

// Close mirrors close(c).
func (c *Chan[T]) Close() {
	Yield()
	if c.closed {
		panic("close of closed channel")
	}
	c.closed = true
	for r := c.receiver(); r != nil; r = c.receiver() {
		r.w.finish(r.idx)
	}
	if c.sender() != nil {
		panic("detrt: close with blocked senders is not supported")
	}
}

// Len and Cap mirror the builtins.
func (c *Chan[T]) Len() int {
	if c == nil {
		return 0
	}
	return len(c.buf)
}

func (c *Chan[T]) Cap() int {
	if c == nil {
		return 0
	}
	return c.size
}

func (c *Chan[T]) detID() uint64 {
	if c == nil {
		return 0
	}
	return c.id
}
