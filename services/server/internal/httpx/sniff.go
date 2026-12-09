package httpx

import (
	"bufio"
	"errors"
	"net"
	"sync"
	"time"
)

// Split 把一个 TCP 监听器按连接的第一个字节分成两路：0x16（TLS 握手）进 tlsL，其余进 plainL。
// 首字节在独立 goroutine 中读取并带超时，慢连接不会阻塞 Accept。
func Split(l net.Listener, peekTimeout time.Duration) (tlsL, plainL net.Listener) {
	s := &splitter{parent: l, done: make(chan struct{})}
	t := &childListener{s: s, ch: make(chan net.Conn)}
	p := &childListener{s: s, ch: make(chan net.Conn)}
	go s.run(t, p, peekTimeout)
	return t, p
}

type splitter struct {
	parent net.Listener
	done   chan struct{}
	once   sync.Once
	err    error
}

// close 只生效一次：cause 在 close(done) 之前写入，读取方在 done 关闭后读取，不会竞争。
func (s *splitter) close(cause error) error {
	var err error
	s.once.Do(func() {
		s.err = cause
		close(s.done)
		err = s.parent.Close()
	})
	return err
}

func (s *splitter) run(t, p *childListener, timeout time.Duration) {
	for {
		c, err := s.parent.Accept()
		if err != nil {
			var ne net.Error
			if errors.As(err, &ne) && ne.Timeout() {
				time.Sleep(50 * time.Millisecond)
				continue
			}
			s.close(err)
			return
		}
		go func() {
			_ = c.SetReadDeadline(time.Now().Add(timeout))
			br := bufio.NewReader(c)
			b, err := br.Peek(1)
			if err != nil {
				c.Close()
				return
			}
			_ = c.SetReadDeadline(time.Time{})
			pc := &peekedConn{Conn: c, r: br}
			dst := p
			if b[0] == 0x16 {
				dst = t
			}
			select {
			case dst.ch <- pc:
			case <-s.done:
				c.Close()
			}
		}()
	}
}

type childListener struct {
	s  *splitter
	ch chan net.Conn
}

func (l *childListener) Accept() (net.Conn, error) {
	select {
	case c := <-l.ch:
		return c, nil
	case <-l.s.done:
		if l.s.err != nil {
			return nil, l.s.err
		}
		return nil, net.ErrClosed
	}
}

func (l *childListener) Close() error   { return l.s.close(nil) }
func (l *childListener) Addr() net.Addr { return l.s.parent.Addr() }

type peekedConn struct {
	net.Conn
	r *bufio.Reader
}

func (c *peekedConn) Read(b []byte) (int, error) { return c.r.Read(b) }
