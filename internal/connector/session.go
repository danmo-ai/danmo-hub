package connector

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"log"
	"net/http"
	"sync"
	"sync/atomic"
	"time"

	"github.com/gorilla/websocket"

	"github.com/danmo-ai/danmo-hub/internal/tunnel"
)

type Session struct {
	DeviceID string
	conn     *websocket.Conn
	writeMu  sync.Mutex
	registry *Registry

	nextStream atomic.Uint32

	mu      sync.Mutex
	streams map[uint32]*proxyStream
	closed  atomic.Bool
}

type proxyStream struct {
	respStatus int
	respHeader http.Header
	body       chan bodyChunk
	headerOnce sync.Once
	headersCh  chan struct{}
	err        error
	done       chan struct{}
	doneOnce   sync.Once
}

type bodyChunk struct {
	data []byte
	fin  bool
}

func NewSession(deviceID string, conn *websocket.Conn, reg *Registry) *Session {
	s := &Session{
		DeviceID: deviceID,
		conn:     conn,
		registry: reg,
		streams:  make(map[uint32]*proxyStream),
	}
	s.nextStream.Store(1)
	return s
}

func (s *Session) Close() {
	if s.closed.Swap(true) {
		return
	}
	_ = s.conn.Close()
	s.mu.Lock()
	for id, st := range s.streams {
		st.close()
		delete(s.streams, id)
	}
	s.mu.Unlock()
	s.registry.Remove(s.DeviceID, s)
}

func (st *proxyStream) close() {
	st.doneOnce.Do(func() { close(st.done) })
}

func (s *Session) writeFrame(typ uint8, streamID uint32, payload []byte) error {
	s.writeMu.Lock()
	defer s.writeMu.Unlock()
	if s.closed.Load() {
		return fmt.Errorf("session closed")
	}
	var buf bytes.Buffer
	if err := tunnel.EncodeFrame(&buf, typ, streamID, payload); err != nil {
		return err
	}
	_ = s.conn.SetWriteDeadline(time.Now().Add(30 * time.Second))
	return s.conn.WriteMessage(websocket.BinaryMessage, buf.Bytes())
}

func (s *Session) Run(ctx context.Context) {
	defer s.Close()
	for {
		_ = s.conn.SetReadDeadline(time.Now().Add(time.Duration(tunnel.HeartbeatTimeoutSec) * time.Second))
		_, data, err := s.conn.ReadMessage()
		if err != nil {
			if ctx.Err() == nil {
				log.Printf("[hub] device %s read: %v", s.DeviceID, err)
			}
			return
		}
		f, err := tunnel.DecodeFrame(bytes.NewReader(data))
		if err != nil {
			log.Printf("[hub] bad frame from %s: %v", s.DeviceID, err)
			return
		}
		s.dispatch(f)
	}
}

func (s *Session) dispatch(f tunnel.Frame) {
	switch f.Type {
	case tunnel.TypeHeartbeat:
	case tunnel.TypeHTTPRespOpen:
		var resp tunnel.HTTPRespOpenPayload
		if err := tunnel.UnmarshalPayload(f.Payload, &resp); err != nil {
			return
		}
		s.mu.Lock()
		st := s.streams[f.StreamID]
		s.mu.Unlock()
		if st == nil {
			return
		}
		st.respStatus = resp.Status
		st.respHeader = http.Header{}
		for _, hv := range resp.Headers {
			st.respHeader.Add(hv[0], hv[1])
		}
		st.headerOnce.Do(func() { close(st.headersCh) })
	case tunnel.TypeHTTPBody:
		data, fin, err := tunnel.DecodeHTTPBody(f.Payload)
		if err != nil {
			return
		}
		s.mu.Lock()
		st := s.streams[f.StreamID]
		s.mu.Unlock()
		if st == nil {
			return
		}
		select {
		case st.body <- bodyChunk{data: append([]byte(nil), data...), fin: fin}:
		case <-st.done:
		}
	case tunnel.TypeStreamClose:
		s.mu.Lock()
		st := s.streams[f.StreamID]
		delete(s.streams, f.StreamID)
		s.mu.Unlock()
		if st != nil {
			st.close()
		}
	case tunnel.TypeError:
		var ep tunnel.ErrorPayload
		_ = tunnel.UnmarshalPayload(f.Payload, &ep)
		log.Printf("[hub] device %s error: %s %s", s.DeviceID, ep.Code, ep.Message)
		if ep.StreamID != 0 {
			s.mu.Lock()
			st := s.streams[ep.StreamID]
			if st != nil {
				st.err = fmt.Errorf("%s: %s", ep.Code, ep.Message)
				delete(s.streams, ep.StreamID)
			}
			s.mu.Unlock()
			if st != nil {
				st.close()
			}
		}
	}
}

// RoundTrip proxies one HTTP request through the PC tunnel.
func (s *Session) RoundTrip(ctx context.Context, req *http.Request) (*http.Response, error) {
	if s.closed.Load() {
		return nil, fmt.Errorf("device_offline")
	}
	streamID := s.nextStream.Add(1)
	st := &proxyStream{
		body:      make(chan bodyChunk, 64),
		headersCh: make(chan struct{}),
		done:      make(chan struct{}),
	}
	s.mu.Lock()
	s.streams[streamID] = st
	s.mu.Unlock()

	cleanup := func() {
		s.mu.Lock()
		delete(s.streams, streamID)
		s.mu.Unlock()
		payload, _ := tunnel.MarshalPayload(tunnel.StreamClosePayload{Code: 0, Reason: "client_done"})
		_ = s.writeFrame(tunnel.TypeStreamClose, streamID, payload)
	}

	path := req.URL.RequestURI()
	headers := make([][2]string, 0)
	for k, vals := range req.Header {
		for _, v := range vals {
			headers = append(headers, [2]string{k, v})
		}
	}
	open, _ := tunnel.MarshalPayload(tunnel.HTTPOpenPayload{
		Method: req.Method, Path: path, Headers: headers,
	})
	if err := s.writeFrame(tunnel.TypeHTTPOpen, streamID, open); err != nil {
		cleanup()
		return nil, err
	}

	if req.Body != nil {
		buf := make([]byte, 32*1024)
		for {
			n, err := req.Body.Read(buf)
			if n > 0 {
				if werr := s.writeFrame(tunnel.TypeHTTPBody, streamID, tunnel.EncodeHTTPBody(buf[:n], false)); werr != nil {
					cleanup()
					return nil, werr
				}
			}
			if err == io.EOF {
				break
			}
			if err != nil {
				cleanup()
				return nil, err
			}
		}
	}
	if err := s.writeFrame(tunnel.TypeHTTPBody, streamID, tunnel.EncodeHTTPBody(nil, true)); err != nil {
		cleanup()
		return nil, err
	}

	select {
	case <-ctx.Done():
		cleanup()
		return nil, ctx.Err()
	case <-st.headersCh:
	case <-st.done:
		cleanup()
		if st.err != nil {
			return nil, st.err
		}
		return nil, fmt.Errorf("stream closed before response headers")
	}

	pr, pw := io.Pipe()
	go func() {
		defer func() {
			_ = pw.Close()
			cleanup()
		}()
		for {
			select {
			case <-ctx.Done():
				_ = pw.CloseWithError(ctx.Err())
				return
			case <-st.done:
				// Flush anything left, then end.
				for {
					select {
					case ch := <-st.body:
						if len(ch.data) > 0 {
							if _, err := pw.Write(ch.data); err != nil {
								return
							}
						}
						if ch.fin {
							return
						}
					default:
						return
					}
				}
			case ch, ok := <-st.body:
				if !ok {
					return
				}
				if len(ch.data) > 0 {
					if _, err := pw.Write(ch.data); err != nil {
						return
					}
				}
				if ch.fin {
					return
				}
			}
		}
	}()

	status := st.respStatus
	if status == 0 {
		status = 502
	}
	return &http.Response{
		StatusCode: status,
		Header:     st.respHeader.Clone(),
		Body:       pr,
		Request:    req,
		Proto:      "HTTP/1.1",
		ProtoMajor: 1,
		ProtoMinor: 1,
	}, nil
}
