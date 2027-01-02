package main

import (
	"cmp"
	"encoding/json"
	"errors"
	"net"
	"os"
	"time"
)

const (
	defaultPort  = "38899"
	replyTimeout = 3 * time.Second
)

type request struct {
	ID     int    `json:"id"`
	Method string `json:"method"`
	Params params `json:"params"`
}

type params struct {
	State *bool `json:"state,omitempty"`
}

type reply struct {
	Result struct {
		State *bool `json:"state"`
	} `json:"result"`
}

func isOn() (bool, error) {
	conn, err := dial()
	if err != nil {
		return false, err
	}
	defer conn.Close()

	if err := send(conn, "getPilot", params{}); err != nil {
		return false, err
	}

	if err := conn.SetReadDeadline(time.Now().Add(replyTimeout)); err != nil {
		return false, err
	}
	buf := make([]byte, 1024)
	n, err := conn.Read(buf)
	if err != nil {
		return false, err
	}

	var r reply
	if err := json.Unmarshal(buf[:n], &r); err != nil {
		return false, err
	}
	if r.Result.State == nil {
		return false, errors.New("bulb reply has no state")
	}
	return *r.Result.State, nil
}

func setOn(on bool) error {
	conn, err := dial()
	if err != nil {
		return err
	}
	defer conn.Close()

	return send(conn, "setState", params{State: &on})
}

func dial() (net.Conn, error) {
	host := os.Getenv("BULB_HOST")
	if host == "" {
		return nil, errors.New("set BULB_HOST before running bulb")
	}
	port := cmp.Or(os.Getenv("BULB_PORT"), defaultPort)
	return net.Dial("udp", net.JoinHostPort(host, port))
}

func send(conn net.Conn, method string, p params) error {
	data, err := json.Marshal(request{ID: 1, Method: method, Params: p})
	if err != nil {
		return err
	}
	_, err = conn.Write(data)
	return err
}
