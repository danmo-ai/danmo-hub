package main

import (
	"bytes"
	"flag"
	"log"
	"net/http"
	"strings"
	"sync"

	"github.com/gorilla/websocket"

	"github.com/danmo-ai/danmo-hub/internal/tunnel"
)

func main() {
	hub := flag.String("hub", "ws://127.0.0.1:8443/v1/connector", "hub connector websocket")
	local := flag.String("local", "http://127.0.0.1:7801", "local Danmo Work API")
	device := flag.String("device", "ios-contract-device", "device id")
	secret := flag.String("secret", "ios-contract-secret", "device secret")
	flag.Parse()

	conn, _, err := websocket.DefaultDialer.Dial(*hub, nil)
	if err != nil {
		log.Fatal(err)
	}
	defer conn.Close()

	reg, _ := tunnel.MarshalPayload(tunnel.RegisterPayload{
		DeviceID: *device, DeviceSecret: *secret, AppVersion: "ios-contract",
	})
	if err := writeFrame(conn, tunnel.TypeRegister, 0, reg); err != nil {
		log.Fatal(err)
	}
	_, data, err := conn.ReadMessage()
	if err != nil {
		log.Fatal(err)
	}
	frame, err := tunnel.DecodeFrame(bytes.NewReader(data))
	if err != nil || frame.Type != tunnel.TypeRegisterOK {
		log.Fatalf("register failed type=%d err=%v", frame.Type, err)
	}
	log.Printf("connector online")

	var writeMu sync.Mutex
	bodies := map[uint32]*bytes.Buffer{}
	opens := map[uint32]tunnel.HTTPOpenPayload{}

	for {
		_, data, err := conn.ReadMessage()
		if err != nil {
			log.Fatal(err)
		}
		frame, err := tunnel.DecodeFrame(bytes.NewReader(data))
		if err != nil {
			log.Fatal(err)
		}
		switch frame.Type {
		case tunnel.TypeHeartbeat:
			writeMu.Lock()
			_ = writeFrame(conn, tunnel.TypeHeartbeat, 0, frame.Payload)
			writeMu.Unlock()
		case tunnel.TypeHTTPOpen:
			var open tunnel.HTTPOpenPayload
			_ = tunnel.UnmarshalPayload(frame.Payload, &open)
			opens[frame.StreamID] = open
			bodies[frame.StreamID] = &bytes.Buffer{}
		case tunnel.TypeHTTPBody:
			chunk, fin, err := tunnel.DecodeHTTPBody(frame.Payload)
			if err != nil {
				continue
			}
			if buf := bodies[frame.StreamID]; buf != nil {
				_, _ = buf.Write(chunk)
			}
			if !fin {
				continue
			}
			open := opens[frame.StreamID]
			body := bodies[frame.StreamID].Bytes()
			delete(opens, frame.StreamID)
			delete(bodies, frame.StreamID)
			go proxy(&writeMu, conn, *local, frame.StreamID, open, body)
		}
	}
}

func proxy(mu *sync.Mutex, conn *websocket.Conn, local string, streamID uint32, open tunnel.HTTPOpenPayload, body []byte) {
	url := strings.TrimRight(local, "/") + open.Path
	req, err := http.NewRequest(open.Method, url, bytes.NewReader(body))
	if err != nil {
		return
	}
	for _, header := range open.Headers {
		if strings.EqualFold(header[0], "Host") || strings.EqualFold(header[0], "Content-Length") {
			continue
		}
		req.Header.Add(header[0], header[1])
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		log.Printf("local %s: %v", url, err)
		return
	}
	defer resp.Body.Close()
	headers := make([][2]string, 0)
	for key, vals := range resp.Header {
		for _, val := range vals {
			headers = append(headers, [2]string{key, val})
		}
	}
	payload, _ := tunnel.MarshalPayload(tunnel.HTTPRespOpenPayload{Status: resp.StatusCode, Headers: headers})
	mu.Lock()
	_ = writeFrame(conn, tunnel.TypeHTTPRespOpen, streamID, payload)
	mu.Unlock()
	buf := make([]byte, 4096)
	for {
		n, err := resp.Body.Read(buf)
		if n > 0 {
			mu.Lock()
			_ = writeFrame(conn, tunnel.TypeHTTPBody, streamID, tunnel.EncodeHTTPBody(buf[:n], false))
			mu.Unlock()
		}
		if err != nil {
			mu.Lock()
			_ = writeFrame(conn, tunnel.TypeHTTPBody, streamID, tunnel.EncodeHTTPBody(nil, true))
			closePayload, _ := tunnel.MarshalPayload(tunnel.StreamClosePayload{Code: 0, Reason: "ok"})
			_ = writeFrame(conn, tunnel.TypeStreamClose, streamID, closePayload)
			mu.Unlock()
			return
		}
	}
}

func writeFrame(conn *websocket.Conn, typ uint8, streamID uint32, payload []byte) error {
	var buf bytes.Buffer
	if err := tunnel.EncodeFrame(&buf, typ, streamID, payload); err != nil {
		return err
	}
	return conn.WriteMessage(websocket.BinaryMessage, buf.Bytes())
}
