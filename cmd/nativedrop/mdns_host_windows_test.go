//go:build windows

package main

import (
	"github.com/miekg/dns"
	"testing"
)

func TestHostAnswer(t *testing.T) {
	host := "nativedrop-test.local."
	for _, tc := range []struct {
		name string
		typ  uint16
		want int
	}{
		{host, dns.TypeA, 1}, {"NATIVEDROP-TEST.local.", dns.TypeA, 1}, {host, dns.TypeANY, 1}, {host, dns.TypeAAAA, 0}, {"other.local.", dns.TypeA, 0},
		{serviceName, dns.TypePTR, 1}, {serviceEnumeration, dns.TypePTR, 1}, {"nativedrop-test." + serviceName, dns.TypeSRV, 1},
	} {
		q := new(dns.Msg)
		q.SetQuestion(tc.name, tc.typ)
		a := hostAnswer(q, host, []string{"172.20.10.2"})
		if len(a.Answer) != tc.want {
			t.Fatalf("%s %d: %v", tc.name, tc.typ, a.Answer)
		}
		if tc.want > 0 {
			wire, e := a.Pack()
			if e != nil {
				t.Fatal(e)
			}
			var decoded dns.Msg
			if e = decoded.Unpack(wire); e != nil {
				t.Fatal(e)
			}
			if rr, ok := decoded.Answer[0].(*dns.A); ok && rr.A.String() != "172.20.10.2" {
				t.Fatal(rr)
			}
		}
	}
}
func TestMDNSResponseModes(t *testing.T) {
	q := new(dns.Msg)
	q.SetQuestion("nativedrop-test.local.", dns.TypeA)
	q.Id = 4321
	a := hostAnswer(q, "nativedrop-test.local.", []string{"10.0.0.7"})
	if !prepareResponse(q, a, 45678) || a.Id != 4321 || len(a.Question) != 1 || a.Answer[0].Header().Class != dns.ClassINET || a.Answer[0].Header().Ttl != 10 {
		t.Fatal(a)
	}
	a = hostAnswer(q, "nativedrop-test.local.", []string{"10.0.0.7"})
	if prepareResponse(q, a, 5353) || a.Id != 0 || len(a.Question) != 0 || a.Answer[0].Header().Class != dns.ClassINET|0x8000 {
		t.Fatal(a)
	}
	q.Question[0].Qclass |= 0x8000
	a = hostAnswer(q, "nativedrop-test.local.", []string{"10.0.0.7"})
	if !prepareResponse(q, a, 5353) {
		t.Fatal("QU query must receive unicast response")
	}
	q.Question = append(q.Question, dns.Question{Name: "other.local.", Qtype: dns.TypeA, Qclass: dns.ClassINET})
	if prepareResponse(q, a, 5353) {
		t.Fatal("mixed query should multicast")
	}
}
