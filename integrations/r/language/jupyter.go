package main

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"time"

	"github.com/go-zeromq/zmq4"
)

// Ark offers its LSP at a loopback TCP port through a Jupyter comm. The
// debugger uses the same signed registration and the Jupyter debug protocol.
type session struct {
	id  string
	key []byte
}

type ports struct {
	Shell   uint16 `json:"shell_port"`
	IOPub   uint16 `json:"iopub_port"`
	Control uint16 `json:"control_port"`
	Stdin   uint16 `json:"stdin_port,omitempty"`
}

const delimiter = "<IDS|MSG>"

func (s session) sign(frames [][]byte) []byte {
	mac := hmac.New(sha256.New, s.key)
	for _, f := range frames {
		mac.Write(f)
	}
	return hex.AppendEncode(nil, mac.Sum(nil))
}

func (s session) send(sock zmq4.Socket, kind string, parent []byte, content any) error {
	return s.sendID(sock, rand.Text(), kind, parent, content)
}

func (s session) sendID(sock zmq4.Socket, id, kind string, parent []byte, content any) error {
	header, err := json.Marshal(map[string]string{
		"msg_id": id, "msg_type": kind, "session": s.id, "version": "5.3",
		"username": "openide", "date": time.Now().UTC().Format(time.RFC3339Nano),
	})
	if err != nil {
		return err
	}
	if parent == nil {
		parent = []byte("{}")
	}
	data, err := json.Marshal(content)
	if err != nil {
		return err
	}
	frames := [][]byte{[]byte(delimiter), nil, header, parent, []byte("{}"), data}
	frames[1] = s.sign(frames[2:])
	return sock.SendMulti(zmq4.NewMsgFrom(frames...))
}

type message struct {
	Kind    string `json:"msg_type"`
	header  []byte
	parent  []byte
	content []byte
}

func (m message) parentID() string {
	var parent struct {
		ID string `json:"msg_id"`
	}
	if json.Unmarshal(m.parent, &parent) != nil {
		return ""
	}
	return parent.ID
}

func (s session) receive(sock zmq4.Socket) (message, error) {
	raw, err := sock.Recv()
	if err != nil {
		return message{}, err
	}
	// Discard routing identities before the delimiter. Jupyter signs just the
	// four JSON frames, excluding the optional binary buffers that follow.
	f := raw.Frames
	for len(f) > 0 && string(f[0]) != delimiter {
		f = f[1:]
	}
	if len(f) < 6 || !hmac.Equal(f[1], s.sign(f[2:6])) {
		return message{}, errors.New("invalid Jupyter envelope or signature")
	}
	m := message{header: f[2], parent: f[3], content: f[5]}
	if err := json.Unmarshal(m.header, &m); err != nil {
		return message{}, err
	}
	return m, nil
}

func (s session) register(sock zmq4.Socket) (ports, error) {
	var p ports
	m, err := s.receive(sock)
	if err != nil {
		return p, err
	}
	if m.Kind != "handshake_request" || json.Unmarshal(m.content, &p) != nil || p.Shell == 0 || p.IOPub == 0 || p.Control == 0 {
		return p, errors.New("invalid Ark registration")
	}
	return p, s.send(sock, "handshake_reply", m.header, map[string]string{"status": "ok"})
}

func endpoint(port uint16) string {
	return fmt.Sprintf("tcp://127.0.0.1:%d", port)
}

// Wait for JEP 65 before asking for a service or the first debugger event.
func (s session) subscribe(events zmq4.Socket, port uint16) error {
	if err := events.Dial(endpoint(port)); err != nil {
		return err
	}
	if err := events.SetOption(zmq4.OptionSubscribe, ""); err != nil {
		return err
	}
	for {
		m, err := s.receive(events)
		if err != nil || m.Kind == "iopub_welcome" {
			return err
		}
	}
}

func (s session) connect(ctx context.Context, p ports, shared bool) (net.Conn, error) {
	events := zmq4.NewSub(ctx)
	defer events.Close()
	shell := zmq4.NewDealer(ctx)
	defer shell.Close()
	if err := shell.Dial(endpoint(p.Shell)); err != nil {
		return nil, err
	}
	if shared {
		if err := s.subscribeConsole(ctx, events, shell, p.IOPub); err != nil {
			return nil, err
		}
	} else if err := s.subscribe(events, p.IOPub); err != nil {
		return nil, err
	}
	commID := rand.Text()
	if err := s.send(shell, "comm_open", nil, map[string]any{
		"comm_id": commID, "target_name": "lsp", "data": map[string]string{"ip_address": "127.0.0.1"},
	}); err != nil {
		return nil, err
	}
	for {
		m, err := s.receive(events)
		if err != nil {
			return nil, err
		}
		if m.Kind != "comm_msg" && m.Kind != "comm_close" {
			continue
		}
		var reply struct {
			ID   string `json:"comm_id"`
			Data struct {
				Method string
				Params struct{ Port uint16 }
			}
		}
		if err := json.Unmarshal(m.content, &reply); err != nil {
			return nil, err
		}
		if reply.ID != commID {
			continue
		}
		if m.Kind == "comm_close" || reply.Data.Method != "server_started" || reply.Data.Params.Port == 0 {
			return nil, errors.New("Ark did not start the language server")
		}
		address := fmt.Sprintf("127.0.0.1:%d", reply.Data.Params.Port)
		return (&net.Dialer{}).DialContext(ctx, "tcp", address)
	}
}
