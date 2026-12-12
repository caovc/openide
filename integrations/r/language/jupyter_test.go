package main

import (
	"bytes"
	"encoding/json"
	"os"
	"runtime"
	"testing"

	"github.com/go-zeromq/zmq4"
)

type envelope struct {
	zmq4.Socket
	packet zmq4.Msg
}

func (e *envelope) SendMulti(packet zmq4.Msg) error {
	e.packet = packet
	return nil
}

func (e *envelope) Recv() (zmq4.Msg, error) { return e.packet, nil }

func TestRegistrationAuthenticatesKernelAndRepliesToRequest(t *testing.T) {
	s := session{"client", []byte("test key")}
	socket := new(envelope)
	want := ports{Shell: 1234, IOPub: 1235, Control: 1236}
	if err := s.send(socket, "handshake_request", nil, want); err != nil {
		t.Fatal(err)
	}
	request := socket.packet.Frames
	socket.packet.Frames = append([][]byte{[]byte("routing identity")}, request...)
	got, err := s.register(socket)
	if err != nil || got != want {
		t.Fatalf("register: got %+v, %v", got, err)
	}
	reply, err := s.receive(socket)
	if err != nil || reply.Kind != "handshake_reply" || !bytes.Equal(socket.packet.Frames[3], request[2]) {
		t.Fatalf("reply to wrong request: %v", err)
	}
	socket.packet.Frames = request
	request[5] = []byte(`{"shell_port":4444,"iopub_port":4445,"control_port":4446}`)
	if _, err := s.register(socket); err == nil {
		t.Fatal("accepted tampered ports")
	}
	for i := 0; i < len(request); i++ {
		socket.packet.Frames = request[:i]
		if _, err := s.receive(socket); err == nil {
			t.Fatalf("accepted %d frames", i)
		}
	}
}

func TestConnectionFileIsPrivateAndLoopbackOnly(t *testing.T) {
	s := session{"client", []byte("test key")}
	name, err := s.connectionFile(t.TempDir(), 1234)
	if err != nil {
		t.Fatal(err)
	}
	st, err := os.Stat(name)
	if err != nil {
		t.Fatal(err)
	}
	if runtime.GOOS != "windows" && st.Mode().Perm()&0077 != 0 {
		t.Fatalf("file readable by another account: %v", st.Mode())
	}
	raw, err := os.ReadFile(name)
	if err != nil {
		t.Fatal(err)
	}
	var config map[string]any
	if err := json.Unmarshal(raw, &config); err != nil || config["ip"] != "127.0.0.1" || config["registration_port"] != float64(1234) || config["key"] != "test key" {
		t.Fatalf("unexpected registration: %v", err)
	}
}
