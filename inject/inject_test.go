package inject

import (
	"bytes"
	"fmt"
	"io"
	"net/netip"
	"strings"
	"testing"
)

func TestReader(t *testing.T) {
	data := []byte(`111.111.111.111
0011:2233:4455:6677:8899:aabb:ccdd:eeff
1.1.1.1`)
	netip.IPv6Loopback()
	got, _ := io.ReadAll(NewReader(bytes.NewReader(data), func(addr netip.Addr) ([]byte, bool) {
		return []byte(fmt.Sprintf(">%s<", addr.String())), true
	}))
	want := `>111.111.111.111<
>11:2233:4455:6677:8899:aabb:ccdd:eeff<
>1.1.1.1<`

	if !strings.EqualFold(string(got), want) {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestReplace(t *testing.T) {
	repl := func(addr netip.Addr) ([]byte, bool) {
		return []byte("<" + addr.String() + ">"), true
	}
	tests := []struct{ in, want string }{
		{"from 1.2.3.4 to ::1", "from <1.2.3.4> to <::1>"},
		{"std::vector a :: b", "std::vector a :: b"},
		{"1.2.3.4567 v1.2.3.4 1.2.3.4x", "1.2.3.4567 v1.2.3.4 1.2.3.4x"},
		{"at 12:30, dead:beef", "at 12:30, dead:beef"},
		{"host 8.8.8.8.", "host <8.8.8.8>."},
		{"ip: 1.1.1.1:53", "ip: <1.1.1.1>:53"},
		{"net 2001:db8:: end", "net <2001:db8::> end"},
		{"[2001:db8::1]:443", "[<2001:db8::1>]:443"},
		{"a,10.0.0.1,b", "a,<10.0.0.1>,b"},
	}
	for _, tt := range tests {
		if got := string(Replace([]byte(tt.in), repl)); got != tt.want {
			t.Errorf("Replace(%q) = %q; want %q", tt.in, got, tt.want)
		}
	}
}

func TestReaderLongLine(t *testing.T) {
	repl := func(addr netip.Addr) ([]byte, bool) {
		return []byte("<" + addr.String() + ">"), true
	}
	for _, pad := range []int{0, 1, 4090, 4093, 4095, 4096, 10000} {
		in := strings.Repeat("x ", pad/2) + strings.Repeat("y", pad%2) + " 10.20.30.40 tail" +
			strings.Repeat("z", 9000) + " 1.2.3.4\nnext 5.6.7.8"
		want := strings.Repeat("x ", pad/2) + strings.Repeat("y", pad%2) + " <10.20.30.40> tail" +
			strings.Repeat("z", 9000) + " <1.2.3.4>\nnext <5.6.7.8>"
		got, err := io.ReadAll(NewReader(strings.NewReader(in), repl))
		if err != nil {
			t.Fatalf("pad %d: %v", pad, err)
		}
		if string(got) != want {
			t.Errorf("pad %d: output differs", pad)
		}
	}
}

func TestReaderLongWord(t *testing.T) {
	repl := func(addr netip.Addr) ([]byte, bool) {
		return []byte("<" + addr.String() + ">"), true
	}
	// A word longer than the read buffer ending in something that looks
	// like an address must be left alone.
	in := strings.Repeat("z", 4096) + "1.2.3.4 5.6.7.8"
	want := strings.Repeat("z", 4096) + "1.2.3.4 <5.6.7.8>"
	got, err := io.ReadAll(NewReader(strings.NewReader(in), repl))
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != want {
		t.Errorf("got %q", got[4090:])
	}
}
