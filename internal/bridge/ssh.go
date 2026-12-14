package bridge

// NativeDrop SSH is a narrow RPC protocol, not an operating-system shell.
import (
	"bytes"
	"context"
	"crypto/subtle"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"time"

	"golang.org/x/crypto/ssh"
)

const SSHUser = "nativedrop"
const wireLimit = MaxBytes * 2

type SSHServer struct {
	Handler *Server
	Signer  ssh.Signer
	Stop    func()
	Report  func(string)
}

func (s *SSHServer) Serve(l net.Listener) error {
	sem := make(chan struct{}, 8)
	for {
		c, e := l.Accept()
		if e != nil {
			return e
		}
		host, _, e := net.SplitHostPort(c.RemoteAddr().String())
		if e != nil || s.Handler.Allow == nil || !s.Handler.Allow(net.ParseIP(host)) {
			c.Close()
			continue
		}
		select {
		case sem <- struct{}{}:
			go func() { defer func() { <-sem }(); s.connection(c) }()
		default:
			c.Close()
		}
	}
}
func (s *SSHServer) connection(c net.Conn) {
	defer c.Close()
	_ = c.SetDeadline(time.Now().Add(75 * time.Second))
	cfg := &ssh.ServerConfig{MaxAuthTries: 2, ServerVersion: "SSH-2.0-NativeDrop", PasswordCallback: func(m ssh.ConnMetadata, p []byte) (*ssh.Permissions, error) {
		if m.User() != SSHUser || subtle.ConstantTimeCompare(p, []byte(s.Handler.Token)) != 1 {
			return nil, fmt.Errorf("authentication failed")
		}
		return nil, nil
	}}
	cfg.AddHostKey(s.Signer)
	conn, chs, reqs, e := ssh.NewServerConn(c, cfg)
	if e != nil {
		return
	}
	defer conn.Close()
	if s.Report != nil {
		s.Report("SSH authenticated")
	}
	go ssh.DiscardRequests(reqs)
	// Exactly one session and one exec per connection; no shell, pty, subsystem, forwarding.
	for incoming := range chs {
		if incoming.ChannelType() != "session" {
			_ = incoming.Reject(ssh.UnknownChannelType, "not supported")
			continue
		}
		ch, rs, e := incoming.Accept()
		if e != nil {
			return
		}
		func() {
			defer ch.Close()
			for r := range rs {
				if r.Type != "exec" {
					_ = r.Reply(false, nil)
					continue
				}
				var m struct{ Command string }
				if ssh.Unmarshal(r.Payload, &m) != nil {
					_ = r.Reply(false, nil)
					return
				}
				op := strings.TrimSpace(m.Command)
				if s.Report != nil {
					fields := strings.Fields(op)
					label := "unknown"
					if len(fields) > 0 {
						switch fields[0] {
						case "nd-upload", "nd-download", "nd-receive-info", "nd-send-text", "nd-send-file", "nd-receive", "nd-receive-text", "nd-receive-file", "nd-ping", "nd-stop":
							label = fields[0]
						}
					}
					_, reason := inspectFileCommand(op)
					s.Report(fmt.Sprintf("SSH exec category=%s fields=%d command_bytes=%d binary_metadata_valid=%t", label, len(fields), len(op), reason == ""))
					if (label == "nd-upload" || label == "nd-download") && reason != "" {
						s.Report("Binary metadata rejected: " + reason)
					}
				}
				if command, ok := parseFileCommand(op); ok {
					_ = r.Reply(true, nil)
					status := s.fileCommand(ch, c, command)
					_, _ = ch.SendRequest("exit-status", false, ssh.Marshal(struct{ Status uint32 }{status}))
					return
				}
				switch op {
				case "nd-ping", "nd-send-text", "nd-receive-text", "nd-send-file", "nd-receive-file", "nd-receive":
				case "nd-stop":
					host, _, _ := net.SplitHostPort(c.RemoteAddr().String())
					if !net.ParseIP(host).IsLoopback() {
						_ = r.Reply(false, nil)
						return
					}
				default:
					_ = r.Reply(false, nil)
					return
				}
				_ = r.Reply(true, nil)
				status := s.execute(ch, op, c.RemoteAddr().String())
				_, _ = ch.SendRequest("exit-status", false, ssh.Marshal(struct{ Status uint32 }{status}))
				return
			}
		}()
		// Wait for the peer to consume the channel close and exit status.
		_ = c.SetDeadline(time.Now().Add(3 * time.Second))
		_ = conn.Wait()
		return
	}
}
func (s *SSHServer) execute(ch ssh.Channel, op, remote string) uint32 {
	if op == "nd-stop" {
		_, _ = io.WriteString(ch, "{\"ok\":true}\n")
		if s.Stop != nil {
			go s.Stop()
		}
		return 0
	}
	var body []byte
	if op == "nd-send-text" || op == "nd-send-file" {
		raw, e := io.ReadAll(io.LimitReader(ch, wireLimit+1))
		if e != nil || len(raw) > wireLimit {
			_, _ = io.WriteString(ch, "{\"ok\":false,\"message\":\"Entrada demasiado grande o invalida\"}")
			return 0
		}
		if op == "nd-send-text" {
			body, _ = json.Marshal(map[string]string{"text": string(raw)})
		} else {
			name, data, ok := strings.Cut(string(raw), "\n")
			if !ok {
				_, _ = io.WriteString(ch, "{\"ok\":false,\"message\":\"Archivo invalido\"}")
				return 0
			}
			body, _ = json.Marshal(map[string]string{"name": strings.TrimSuffix(name, "\r"), "data": strings.TrimSpace(data)})
		}
	}
	req := httptest.NewRequest(http.MethodPost, "/v1/"+s.Handler.Token+"/"+strings.TrimPrefix(op, "nd-"), bytes.NewReader(body))
	req.RemoteAddr = remote
	rec := httptest.NewRecorder()
	s.Handler.ServeHTTP(rec, req)
	if s.Report != nil {
		s.Report(fmt.Sprintf("SSH legacy result operation=%s http_status=%d", op, rec.Code))
	}
	_, e := ch.Write(rec.Body.Bytes())
	if e != nil {
		return 1
	}
	return 0
}
func SSHCall(ctx context.Context, addr, token string, key ssh.PublicKey, op string, input []byte) ([]byte, error) {
	dial := net.Dialer{Timeout: 2 * time.Second}
	c, e := dial.DialContext(ctx, "tcp", addr)
	if e != nil {
		return nil, e
	}
	defer c.Close()
	_ = c.SetDeadline(time.Now().Add(5 * time.Second))
	cfg := &ssh.ClientConfig{User: SSHUser, Auth: []ssh.AuthMethod{ssh.Password(token)}, HostKeyCallback: ssh.FixedHostKey(key), Timeout: 2 * time.Second}
	conn, chs, rs, e := ssh.NewClientConn(c, addr, cfg)
	if e != nil {
		return nil, e
	}
	client := ssh.NewClient(conn, chs, rs)
	defer client.Close()
	sess, e := client.NewSession()
	if e != nil {
		return nil, e
	}
	defer sess.Close()
	sess.Stdin = bytes.NewReader(input)
	return sess.Output(op)
}
