//go:build windows

package main

import (
	"context"
	"net"
	"strings"
	"time"

	"github.com/miekg/dns"
	"golang.org/x/net/ipv4"
	"nativedrop/internal/bridge"
)

const mdnsTTL = 30
const serviceName = "_nativedrop._tcp.local."
const serviceEnumeration = "_services._dns-sd._udp.local."

var mdnsGroup = &net.UDPAddr{IP: net.IPv4(224, 0, 0, 251), Port: 5353}

func discoveryRecords(host string, ips []string) []dns.RR {
	instance := strings.TrimSuffix(host, ".local.") + "." + serviceName
	header := func(name string, typ uint16, unique bool) dns.RR_Header {
		class := uint16(dns.ClassINET)
		if unique {
			class |= 0x8000
		}
		return dns.RR_Header{Name: name, Rrtype: typ, Class: class, Ttl: mdnsTTL}
	}
	records := []dns.RR{
		&dns.PTR{Hdr: header(serviceEnumeration, dns.TypePTR, false), Ptr: serviceName},
		&dns.PTR{Hdr: header(serviceName, dns.TypePTR, false), Ptr: instance},
		&dns.SRV{Hdr: header(instance, dns.TypeSRV, true), Port: bridge.Port, Target: host},
		&dns.TXT{Hdr: header(instance, dns.TypeTXT, true), Txt: []string{"version=1"}},
	}
	for _, ip := range ips {
		if v := net.ParseIP(ip).To4(); v != nil {
			records = append(records, &dns.A{Hdr: header(host, dns.TypeA, true), A: v})
		}
	}
	return records
}

func hostAnswer(q *dns.Msg, host string, ips []string) *dns.Msg {
	response := &dns.Msg{MsgHdr: dns.MsgHdr{Response: true, Authoritative: true}}
	if q.Response || q.Opcode != dns.OpcodeQuery {
		return response
	}
	records := discoveryRecords(host, ips)
	added := map[int]bool{}
	for _, question := range q.Question {
		if question.Qclass&0x7fff != dns.ClassINET && question.Qclass&0x7fff != dns.ClassANY {
			continue
		}
		for i, rr := range records {
			h := rr.Header()
			if !strings.EqualFold(question.Name, h.Name) || (question.Qtype != h.Rrtype && question.Qtype != dns.TypeANY) || added[i] {
				continue
			}
			response.Answer = append(response.Answer, rr)
			added[i] = true
		}
	}
	// DNS-SD browsers may resolve service and target in a single exchange.
	for _, rr := range response.Answer {
		if rr.Header().Rrtype == dns.TypePTR && strings.EqualFold(rr.Header().Name, serviceName) || rr.Header().Rrtype == dns.TypeSRV {
			for i, extra := range records {
				if !added[i] && (extra.Header().Rrtype == dns.TypeSRV || extra.Header().Rrtype == dns.TypeTXT || extra.Header().Rrtype == dns.TypeA) {
					response.Extra = append(response.Extra, extra)
					added[i] = true
				}
			}
		}
	}
	return response
}

// Legacy unicast queries use the request ID and question and no cache-flush
// bit. Standard mDNS answers use zero ID and the multicast/QU destination.
func prepareResponse(q, a *dns.Msg, sourcePort int) bool {
	if sourcePort != 5353 {
		a.Id = q.Id
		a.Question = q.Question
		for _, rr := range append(a.Answer, a.Extra...) {
			rr.Header().Class &= 0x7fff
			if rr.Header().Ttl > 10 {
				rr.Header().Ttl = 10
			}
		}
		return true
	}
	// With mixed QM/QU questions, multicast also satisfies the QM requester.
	unicast := len(q.Question) > 0
	for _, question := range q.Question {
		if question.Qclass&0x8000 == 0 {
			unicast = false
			break
		}
	}
	return unicast
}

func serveHost(ctx context.Context, iface net.Interface, host string, ips []string) (<-chan struct{}, error) {
	conn, err := net.ListenMulticastUDP("udp4", &iface, mdnsGroup)
	if err != nil {
		return nil, err
	}
	packet := ipv4.NewPacketConn(conn)
	if err = packet.SetMulticastInterface(&iface); err != nil {
		conn.Close()
		return nil, err
	}
	if err = packet.SetMulticastTTL(255); err != nil {
		conn.Close()
		return nil, err
	}
	_ = packet.SetTTL(255)
	_ = packet.SetMulticastLoopback(true)
	// A socket may observe packets from another adapter on Windows.
	// Never advertise this adapter's addresses to a requester on another subnet.
	raw, _ := iface.Addrs()
	var networks []*net.IPNet
	for _, a := range raw {
		if n, ok := a.(*net.IPNet); ok && n.IP.To4() != nil && n.IP.IsPrivate() {
			networks = append(networks, n)
		}
	}
	onLink := func(ip net.IP) bool {
		for _, n := range networks {
			if n.Contains(ip) {
				return true
			}
		}
		return false
	}
	done := make(chan struct{})
	send := func(msg *dns.Msg, dst *net.UDPAddr) {
		wire, err := msg.Pack()
		if err == nil {
			_, _ = conn.WriteToUDP(wire, dst)
		}
	}
	announce := func(ttl uint32) {
		records := discoveryRecords(host, ips)
		for _, rr := range records {
			rr.Header().Ttl = ttl
		}
		send(&dns.Msg{MsgHdr: dns.MsgHdr{Response: true, Authoritative: true}, Answer: records}, mdnsGroup)
	}
	go func() {
		defer close(done)
		defer conn.Close()
		defer announce(0)
		announce(mdnsTTL)
		next := time.Now().Add(12 * time.Second)
		buf := make([]byte, 9000)
		for ctx.Err() == nil {
			if time.Now().After(next) {
				announce(mdnsTTL)
				next = time.Now().Add(12 * time.Second)
			}
			_ = conn.SetReadDeadline(time.Now().Add(500 * time.Millisecond))
			n, src, e := conn.ReadFromUDP(buf)
			if e != nil {
				if ne, ok := e.(net.Error); ok && ne.Timeout() {
					continue
				}
				return
			}
			if !onLink(src.IP) {
				continue
			}
			q := new(dns.Msg)
			if q.Unpack(buf[:n]) != nil || q.Response {
				continue
			}
			answer := hostAnswer(q, host, ips)
			if len(answer.Answer) == 0 {
				continue
			}
			dst := mdnsGroup
			if prepareResponse(q, answer, src.Port) {
				dst = src
			}
			send(answer, dst)
		}
	}()
	return done, nil
}
