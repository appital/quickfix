// Copyright (c) quickfixengine.org  All rights reserved.
//
// This file may be distributed under the terms of the quickfixengine.org
// license as defined by quickfixengine.org and appearing in the file
// LICENSE included in the packaging of this file.
//
// This file is provided AS IS with NO WARRANTY OF ANY KIND, INCLUDING
// THE WARRANTY OF DESIGN, MERCHANTABILITY AND FITNESS FOR A
// PARTICULAR PURPOSE.
//
// See http://www.quickfixengine.org/LICENSE for licensing information.
//
// Contact ask@quickfixengine.org if any conditions of this licensing
// are not clear to you.

package quickfix

import (
	"crypto/tls"
	"fmt"
	"net"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/quickfixgo/quickfix/config"
	"github.com/stretchr/testify/require"
)

func TestInitiatorLogsNegotiatedTLSKeyExchange(t *testing.T) {
	cert, err := tls.LoadX509KeyPair("_test_data/localhost.crt", "_test_data/localhost.key")
	require.NoError(t, err)

	listener, err := tls.Listen("tcp", "127.0.0.1:0", &tls.Config{Certificates: []tls.Certificate{cert}})
	require.NoError(t, err)
	defer listener.Close()

	go func() {
		conn, err := listener.Accept()
		if err != nil {
			return
		}
		defer conn.Close()
		_ = conn.(*tls.Conn).Handshake()
		_, _ = conn.Read(make([]byte, 1024))
	}()

	settings := NewSettings()
	global := settings.GlobalSettings()
	global.Set(config.SocketConnectHost, "127.0.0.1")
	global.Set(config.SocketConnectPort, strconv.Itoa(listener.Addr().(*net.TCPAddr).Port))
	global.Set(config.SocketInsecureSkipVerify, "Y")
	global.Set(config.SocketUseSSL, "Y")
	global.Set(config.HeartBtInt, "30")
	global.Set(config.ReconnectInterval, "30")

	sessionSettings := NewSessionSettings()
	sessionSettings.Set(config.BeginString, BeginStringFIX42)
	sessionSettings.Set(config.SenderCompID, "sender")
	sessionSettings.Set(config.TargetCompID, "target")
	_, err = settings.AddSession(sessionSettings)
	require.NoError(t, err)

	events := make(chan string, 100)
	initiator, err := NewInitiator(nopApplication{}, NewMemoryStoreFactory(), settings, eventLogFactory{events})
	require.NoError(t, err)
	require.NoError(t, initiator.Start())
	defer initiator.Stop()

	timeout := time.After(5 * time.Second)
	for {
		select {
		case event := <-events:
			t.Log(event)
			if strings.HasPrefix(event, "TLS handshake complete") {
				require.Contains(t, event, "version TLS 1.3")
				require.Contains(t, event, "key exchange X25519MLKEM768")
				return
			}
		case <-timeout:
			t.Fatal("no TLS handshake event logged")
		}
	}
}

type nopApplication struct{}

func (nopApplication) OnCreate(SessionID)                               {}
func (nopApplication) OnLogon(SessionID)                                {}
func (nopApplication) OnLogout(SessionID)                               {}
func (nopApplication) ToAdmin(*Message, SessionID)                      {}
func (nopApplication) ToApp(*Message, SessionID) error                  { return nil }
func (nopApplication) FromAdmin(*Message, SessionID) MessageRejectError { return nil }
func (nopApplication) FromApp(*Message, SessionID) MessageRejectError   { return nil }

type eventLogFactory struct{ events chan string }

func (f eventLogFactory) Create() (Log, error)                    { return eventLog(f), nil }
func (f eventLogFactory) CreateSessionLog(SessionID) (Log, error) { return eventLog(f), nil }

type eventLog struct{ events chan string }

func (eventLog) OnIncoming([]byte) {}
func (eventLog) OnOutgoing([]byte) {}
func (l eventLog) OnEvent(s string) {
	select {
	case l.events <- s:
	default:
	}
}
func (l eventLog) OnEventf(format string, a ...interface{}) { l.OnEvent(fmt.Sprintf(format, a...)) }
