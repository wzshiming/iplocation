package iplocation

import (
	"bufio"
	"encoding/csv"
	"errors"
	"io"
	"net/netip"
	"slices"
	"strings"
)

// CIDRCSVToRawRange is a Transform for CSV files whose first column is a CIDR
// prefix (or a single IP address). Prefixes may be unsorted and nested: the
// result holds sorted, non-overlapping ranges in which the most specific
// prefix wins, so it can be binary searched with RawRange and '\t'.
//
// Each output line is "start\tend\tcolumn2\tcolumn3...", without quoting.
// Lines whose first column is not a prefix, such as a header, are dropped.
func CIDRCSVToRawRange(r io.Reader, w io.Writer) error {
	cr := csv.NewReader(bufio.NewReader(r))
	cr.FieldsPerRecord = -1
	cr.LazyQuotes = true
	cr.ReuseRecord = true

	var rows []cidrRow
	for {
		record, err := cr.Read()
		if err != nil {
			if errors.Is(err, io.EOF) {
				break
			}
			return err
		}
		if len(record) == 0 {
			continue
		}
		prefix, ok := parsePrefixOrAddr(record[0])
		if !ok {
			continue
		}
		rows = append(rows, cidrRow{
			start: prefix.Addr(),
			end:   lastAddr(prefix),
			bits:  prefix.Bits(),
			value: joinTSV(record[1:]),
		})
	}

	// Wider prefixes come first so that nested prefixes follow their parent.
	slices.SortStableFunc(rows, func(a, b cidrRow) int {
		if c := a.start.Compare(b.start); c != 0 {
			return c
		}
		return a.bits - b.bits
	})

	out := &rangeWriter{w: w}
	var (
		stack []cidrRow
		cur   netip.Addr // first address not written yet
	)
	// pop writes the rest of the innermost open prefix and closes it.
	pop := func() {
		top := stack[len(stack)-1]
		out.add(cur, top.end, top.value)
		cur = top.end.Next()
		stack = stack[:len(stack)-1]
	}
	for _, row := range rows {
		for len(stack) > 0 && stack[len(stack)-1].end.Compare(row.start) < 0 {
			pop()
		}
		if len(stack) > 0 && cur.IsValid() && cur.Compare(row.start) < 0 {
			out.add(cur, row.start.Prev(), stack[len(stack)-1].value)
		}
		cur = row.start
		stack = append(stack, row)
	}
	for len(stack) > 0 {
		pop()
	}
	return out.flush()
}

type cidrRow struct {
	start, end netip.Addr
	bits       int
	value      string
}

func parsePrefixOrAddr(s string) (netip.Prefix, bool) {
	if strings.IndexByte(s, '/') != -1 {
		p, err := netip.ParsePrefix(s)
		if err != nil {
			return netip.Prefix{}, false
		}
		return p.Masked(), true
	}
	a, err := netip.ParseAddr(s)
	if err != nil {
		return netip.Prefix{}, false
	}
	a = a.Unmap()
	return netip.PrefixFrom(a, a.BitLen()), true
}

// lastAddr returns the last address in the prefix.
func lastAddr(p netip.Prefix) netip.Addr {
	b := p.Masked().Addr().AsSlice()
	for i := p.Bits(); i < len(b)*8; i++ {
		b[i/8] |= 1 << (7 - i%8)
	}
	a, _ := netip.AddrFromSlice(b)
	return a
}

var tsvReplacer = strings.NewReplacer("\t", " ", "\r", " ", "\n", " ")

func joinTSV(fields []string) string {
	var sb strings.Builder
	for i, f := range fields {
		if i != 0 {
			sb.WriteByte('\t')
		}
		sb.WriteString(tsvReplacer.Replace(f))
	}
	return sb.String()
}

// rangeWriter writes ranges in ascending order and merges adjacent
// ranges that hold the same value.
type rangeWriter struct {
	w          io.Writer
	start, end netip.Addr
	value      string
	pending    bool
	err        error
}

func (rw *rangeWriter) add(start, end netip.Addr, value string) {
	if !start.IsValid() || start.Compare(end) > 0 {
		return
	}
	if rw.pending && rw.value == value && rw.end.Next() == start {
		rw.end = end
		return
	}
	rw.write()
	rw.start, rw.end, rw.value, rw.pending = start, end, value, true
}

func (rw *rangeWriter) write() {
	if !rw.pending || rw.err != nil {
		return
	}
	_, rw.err = io.WriteString(rw.w, rw.start.String()+"\t"+rw.end.String()+"\t"+rw.value+"\n")
	rw.pending = false
}

func (rw *rangeWriter) flush() error {
	rw.write()
	return rw.err
}
