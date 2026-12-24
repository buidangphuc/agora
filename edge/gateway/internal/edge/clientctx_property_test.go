package edge

import (
	"net/http"
	"net/netip"
	"strings"
	"testing"

	"pgregory.net/rapid"
)

const trustedForProperties = "10.0.0.0/8, 192.168.7.0/24, fd00::/8"

func addrIn(prefix string) *rapid.Generator[netip.Addr] {
	p := netip.MustParsePrefix(prefix)
	return rapid.Custom(func(t *rapid.T) netip.Addr {
		raw := p.Addr().AsSlice()
		random := rapid.SliceOfN(rapid.Byte(), len(raw), len(raw)).Draw(t, "bytes")
		for i := range raw {
			keep := min(max(p.Bits()-8*i, 0), 8)
			raw[i] |= random[i] & (0xff >> keep)
		}
		addr, _ := netip.AddrFromSlice(raw)
		return addr
	})
}

func trustedAddr() *rapid.Generator[netip.Addr] {
	return rapid.OneOf(addrIn("10.0.0.0/8"), addrIn("192.168.7.0/24"), addrIn("fd00::/8"))
}

func untrustedAddr() *rapid.Generator[netip.Addr] {
	return rapid.OneOf(addrIn("203.0.113.0/24"), addrIn("11.0.0.0/8"), addrIn("192.168.6.0/24"), addrIn("2001:db8::/32"))
}

func written(addr *rapid.Generator[netip.Addr]) *rapid.Generator[string] {
	return rapid.Custom(func(t *rapid.T) string {
		return spelling(t, addr.Draw(t, "addr"))
	})
}

func spelling(t *rapid.T, a netip.Addr) string {
	port := rapid.Uint16().Draw(t, "port")
	forms := []string{a.String(), netip.AddrPortFrom(a, port).String(), " " + a.String() + " "}
	if a.Is4() {
		forms = append(forms, "::ffff:"+a.String())
	} else {
		forms = append(forms, "["+a.String()+"]")
	}
	return rapid.SampledFrom(forms).Draw(t, "spelling")
}

func attackerEntries() *rapid.Generator[[]string] {
	return rapid.SliceOfN(rapid.OneOf(
		written(untrustedAddr()),
		written(trustedAddr()),
		rapid.SampledFrom([]string{"", " ", "unknown", "not-an-ip", "999.1.1.1", "10.0.0.1:", "[", "%", "_hidden"}),
		rapid.StringMatching(`[ -~]{0,20}`),
	), 0, 6)
}

func forwardedHeader(t *rapid.T, entries []string) http.Header {
	header := http.Header{}
	line := []string{}
	for i, entry := range entries {
		line = append(line, entry)
		if i == len(entries)-1 || rapid.Bool().Draw(t, "new header line") {
			header.Add("X-Forwarded-For", strings.Join(line, ","))
			line = nil
		}
	}
	return header
}

func edgeTrusting(t *testing.T) *Edge {
	t.Helper()
	trusted, err := ParseTrustedProxies(trustedForProperties, nil)
	if err != nil {
		t.Fatal(err)
	}
	return (&Edge{}).WithTrustedProxies(trusted)
}

func TestClientIPIsTheFirstUntrustedHopFromTheRightWhateverStandsLeftOfIt(t *testing.T) {
	e := edgeTrusting(t)
	rapid.Check(t, func(t *rapid.T) {
		peer := netip.AddrPortFrom(trustedAddr().Draw(t, "peer"), 4711).String()
		client := untrustedAddr().Draw(t, "client")
		honest := append([]string{spelling(t, client)}, rapid.SliceOfN(written(trustedAddr()), 0, 5).Draw(t, "trusted hops")...)
		for _, label := range []string{"attacker", "another attacker"} {
			entries := append(attackerEntries().Draw(t, label), honest...)
			header := forwardedHeader(t, entries)
			if got := e.clientInfoFor(peer, header).ip; got != client.String() {
				t.Fatalf("X-Forwarded-For %q gives client %s, want %s", header.Values("X-Forwarded-For"), got, client)
			}
		}
	})
}

func TestAnUntrustedPeerIsAlwaysItsOwnClient(t *testing.T) {
	e := edgeTrusting(t)
	rapid.Check(t, func(t *rapid.T) {
		peer := untrustedAddr().Draw(t, "peer")
		header := forwardedHeader(t, attackerEntries().Draw(t, "attacker"))
		if got := e.clientInfoFor(netip.AddrPortFrom(peer, 4711).String(), header).ip; got != peer.String() {
			t.Fatalf("X-Forwarded-For %q from the untrusted peer %s gives client %s", header.Values("X-Forwarded-For"), peer, got)
		}
	})
}

func TestAnUnreadableHopHidesEverythingLeftOfIt(t *testing.T) {
	e := edgeTrusting(t)
	rapid.Check(t, func(t *rapid.T) {
		peer := trustedAddr().Draw(t, "peer")
		hops := rapid.SliceOfN(trustedAddr(), 0, 5).Draw(t, "trusted hops")
		want := peer
		entries := append(attackerEntries().Draw(t, "attacker"), rapid.SampledFrom([]string{"", "unknown", "999.1.1.1", "_hidden"}).Draw(t, "unreadable"))
		for i, hop := range hops {
			if i == 0 {
				want = hop
			}
			entries = append(entries, spelling(t, hop))
		}
		header := forwardedHeader(t, entries)
		if got := e.clientInfoFor(netip.AddrPortFrom(peer, 4711).String(), header).ip; got != want.String() {
			t.Fatalf("X-Forwarded-For %q gives client %s, want the last readable hop %s", header.Values("X-Forwarded-For"), got, want)
		}
	})
}
