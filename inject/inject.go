package inject

import (
	"bufio"
	"bytes"
	"errors"
	"io"
	"net/netip"
)

type ReplaceIPFunc func(addr netip.Addr) ([]byte, bool)

// isTokenByte reports whether c may be part of an address token:
// hex digits, '.' and ':'.
func isTokenByte(c byte) bool {
	return c >= '0' && c <= '9' ||
		c >= 'a' && c <= 'f' ||
		c >= 'A' && c <= 'F' ||
		c == '.' || c == ':'
}

// isWordByte reports whether c continues a word, so that an address
// next to it is part of something else, e.g. "std::vector" or "v1.2.3.4".
func isWordByte(c byte) bool {
	return isTokenByte(c) ||
		c >= 'a' && c <= 'z' ||
		c >= 'A' && c <= 'Z' ||
		c == '_' || c >= 0x80
}

// parseToken returns the address at the start of token, and how many bytes
// it takes. A trailing '.' or ':' (end of a sentence, "ip: ...") and an
// IPv4 port ("1.2.3.4:80") are not part of the address.
func parseToken(token []byte) (netip.Addr, int, bool) {
	// An address holds at least one digit, which rules out "::" or ".".
	if bytes.IndexFunc(token, func(r rune) bool { return r != '.' && r != ':' }) == -1 {
		return netip.Addr{}, 0, false
	}

	// "2001:db8::" ends with colons of its own.
	if addr, err := netip.ParseAddr(string(token)); err == nil {
		return addr, len(token), true
	}

	n := len(token)
	for n > 0 && (token[n-1] == '.' || token[n-1] == ':') {
		n--
	}
	s := string(token[:n])
	if addr, err := netip.ParseAddr(s); err == nil {
		return addr, n, true
	}

	// IPv4 with a port.
	if i := bytes.LastIndexByte(token[:n], ':'); i > 0 && bytes.IndexByte(token[:i], ':') == -1 {
		if addr, err := netip.ParseAddr(s[:i]); err == nil && addr.Is4() {
			return addr, i, true
		}
	}
	return netip.Addr{}, 0, false
}

// Replace replaces every IPv4 or IPv6 address in src that stands on its own
// with the result of repl.
func Replace(src []byte, repl ReplaceIPFunc) []byte {
	return replace(src, false, repl)
}

// replace is Replace for src that follows a word byte if afterWord is true.
func replace(src []byte, afterWord bool, repl ReplaceIPFunc) []byte {
	var out []byte
	last := 0
	for i := 0; i < len(src); {
		if !isTokenByte(src[i]) || (i > 0 && isWordByte(src[i-1])) || (i == 0 && afterWord) {
			i++
			continue
		}
		j := i
		for j < len(src) && isTokenByte(src[j]) {
			j++
		}
		if j < len(src) && isWordByte(src[j]) {
			// Glued to a word, e.g. "dead:beefy".
			i = j
			continue
		}
		addr, n, ok := parseToken(src[i:j])
		if ok {
			if r, ok := repl(addr); ok {
				out = append(out, src[last:i]...)
				out = append(out, r...)
				last = i + n
			}
		}
		i = j
	}
	if out == nil {
		return src
	}
	return append(out, src[last:]...)
}

// NewReader returns a reader that replaces the addresses read from r.
func NewReader(r io.Reader, repl ReplaceIPFunc) io.Reader {
	return &reader{
		repl: repl,
		r:    bufio.NewReader(r),
	}
}

type reader struct {
	repl ReplaceIPFunc
	r    *bufio.Reader
	// buf holds replaced data not read yet.
	buf []byte
	// carry holds the end of a long line that may be the start of an
	// address, to be processed with the rest of the line.
	carry []byte
	// afterWord is whether the data read so far ends inside a word.
	afterWord bool
	err       error
}

func (r *reader) fill() {
	for len(r.buf) == 0 && r.err == nil {
		line, err := r.r.ReadSlice('\n')
		// Copy: ReadSlice's result is overwritten by the next read.
		data := append(r.carry, line...)
		r.carry = nil
		if errors.Is(err, bufio.ErrBufferFull) {
			// A line longer than the buffer: keep the trailing word,
			// which may be a partial address, for the next round.
			i := len(data)
			for i > 0 && isWordByte(data[i-1]) {
				i--
			}
			if i > 0 {
				r.carry = append([]byte(nil), data[i:]...)
				data = data[:i]
			}
		} else if err != nil {
			r.err = err
		}
		if len(data) == 0 {
			continue
		}
		r.buf = replace(data, r.afterWord, r.repl)
		r.afterWord = isWordByte(data[len(data)-1])
	}
}

func (r *reader) Read(p []byte) (n int, err error) {
	r.fill()
	if len(r.buf) == 0 {
		return 0, r.err
	}
	n = copy(p, r.buf)
	r.buf = r.buf[n:]
	return n, nil
}
