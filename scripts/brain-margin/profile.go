package main

import (
	"bytes"
	"compress/gzip"
	"errors"
	"fmt"
	"io"
)

// The profile label bots set on their goroutines (internal/botclient,
// profileLabelBrain) and the bucket of samples without it.
const (
	profileLabelBrain = "brain"
	cpuUnlabelled     = "unlabelled"
	cpuOther          = "other value"
)

// cpuProfile is a CPU profile's time by the brain label. Nothing else of the
// profile (functions, other labels) is kept.
type cpuProfile struct {
	Seconds  map[string]float64 // brainPresent, brainNew, cpuOther, cpuUnlabelled
	Samples  map[string]int
	Duration float64 // seconds the profile covers, 0 when it does not say
}

// readProfile decodes a pprof profile (profile.proto, gzipped or not) with
// the standard library only: go.mod carries no protobuf or pprof package.
func readProfile(r io.Reader) (*cpuProfile, error) {
	data, err := io.ReadAll(r)
	if err != nil {
		return nil, fmt.Errorf("reading the profile: %w", err)
	}
	if len(data) >= 2 && data[0] == 0x1f && data[1] == 0x8b {
		zr, err := gzip.NewReader(bytes.NewReader(data))
		if err != nil {
			return nil, fmt.Errorf("profile: %w", err)
		}
		if data, err = io.ReadAll(zr); err != nil {
			return nil, fmt.Errorf("profile: %w", err)
		}
	}
	return decodeProfile(data)
}

// Field numbers of profile.proto.
const (
	profSampleType = 1
	profSample     = 2
	profStrings    = 6
	profDuration   = 10

	typeType = 1 // ValueType.type, an index into the string table

	sampleValue = 2
	sampleLabel = 3

	labelKey = 1
	labelStr = 2
)

type rawSample struct {
	values []int64
	labels [][2]int64 // key, str: string table indexes
}

func decodeProfile(data []byte) (*cpuProfile, error) {
	var (
		strs      []string
		typeIdx   []int64
		samples   []rawSample
		durationN int64
	)
	for b := (pbBuf{data}); len(b.data) > 0; {
		field, wire, v, sub, err := b.next()
		if err != nil {
			return nil, fmt.Errorf("profile: %w", err)
		}
		switch {
		case field == profSampleType && wire == wireBytes:
			t, err := decodeValueType(sub)
			if err != nil {
				return nil, err
			}
			typeIdx = append(typeIdx, t)
		case field == profSample && wire == wireBytes:
			s, err := decodeSample(sub)
			if err != nil {
				return nil, err
			}
			samples = append(samples, s)
		case field == profStrings && wire == wireBytes:
			strs = append(strs, string(sub))
		case field == profDuration && wire == wireVarint:
			durationN = int64(v)
		}
	}
	str := func(i int64) string {
		if i < 0 || i >= int64(len(strs)) {
			return ""
		}
		return strs[i]
	}
	// The value to add up is the one typed "cpu" (nanoseconds); a profile
	// without one is read by its last value.
	col := len(typeIdx) - 1
	for i, t := range typeIdx {
		if str(t) == "cpu" {
			col = i
		}
	}
	if col < 0 {
		return nil, errors.New("profile: no sample type")
	}
	p := &cpuProfile{
		Seconds:  map[string]float64{},
		Samples:  map[string]int{},
		Duration: float64(durationN) / 1e9,
	}
	for _, s := range samples {
		if col >= len(s.values) {
			return nil, errors.New("profile: a sample has fewer values than the sample types")
		}
		bucket := cpuUnlabelled
		for _, lb := range s.labels {
			if str(lb[0]) != profileLabelBrain {
				continue
			}
			switch v := str(lb[1]); v {
			case brainPresent, brainNew:
				bucket = v
			default:
				bucket = cpuOther
			}
		}
		p.Seconds[bucket] += float64(s.values[col]) / 1e9
		p.Samples[bucket]++
	}
	return p, nil
}

func decodeValueType(data []byte) (int64, error) {
	var t int64
	for b := (pbBuf{data}); len(b.data) > 0; {
		field, wire, v, _, err := b.next()
		if err != nil {
			return 0, fmt.Errorf("profile: %w", err)
		}
		if field == typeType && wire == wireVarint {
			t = int64(v)
		}
	}
	return t, nil
}

func decodeSample(data []byte) (rawSample, error) {
	var s rawSample
	for b := (pbBuf{data}); len(b.data) > 0; {
		field, wire, v, sub, err := b.next()
		if err != nil {
			return s, fmt.Errorf("profile: %w", err)
		}
		switch {
		case field == sampleValue && wire == wireVarint:
			s.values = append(s.values, int64(v))
		case field == sampleValue && wire == wireBytes: // packed
			for p := (pbBuf{sub}); len(p.data) > 0; {
				n, err := p.varint()
				if err != nil {
					return s, fmt.Errorf("profile: %w", err)
				}
				s.values = append(s.values, int64(n))
			}
		case field == sampleLabel && wire == wireBytes:
			var lb [2]int64
			for q := (pbBuf{sub}); len(q.data) > 0; {
				lf, lw, lv, _, err := q.next()
				if err != nil {
					return s, fmt.Errorf("profile: %w", err)
				}
				switch {
				case lf == labelKey && lw == wireVarint:
					lb[0] = int64(lv)
				case lf == labelStr && lw == wireVarint:
					lb[1] = int64(lv)
				}
			}
			s.labels = append(s.labels, lb)
		}
	}
	return s, nil
}

// The protobuf wire types a profile uses.
const (
	wireVarint = 0
	wire64     = 1
	wireBytes  = 2
	wire32     = 5
)

// pbBuf reads the fields of one protobuf message.
type pbBuf struct{ data []byte }

var errTruncated = errors.New("truncated message")

func (b *pbBuf) varint() (uint64, error) {
	var v uint64
	for shift := uint(0); shift < 64; shift += 7 {
		if len(b.data) == 0 {
			return 0, errTruncated
		}
		c := b.data[0]
		b.data = b.data[1:]
		v |= uint64(c&0x7f) << shift
		if c < 0x80 {
			return v, nil
		}
	}
	return 0, errors.New("varint too long")
}

// next reads one field: its number and wire type, the varint value or the
// length-delimited bytes. Fixed-width fields are skipped over.
func (b *pbBuf) next() (field, wire int, v uint64, sub []byte, err error) {
	key, err := b.varint()
	if err != nil {
		return 0, 0, 0, nil, err
	}
	field, wire = int(key>>3), int(key&7)
	switch wire {
	case wireVarint:
		v, err = b.varint()
	case wireBytes:
		var n uint64
		if n, err = b.varint(); err != nil {
			return
		}
		if n > uint64(len(b.data)) {
			return 0, 0, 0, nil, errTruncated
		}
		sub, b.data = b.data[:n], b.data[n:]
	case wire64, wire32:
		n := 8
		if wire == wire32 {
			n = 4
		}
		if len(b.data) < n {
			return 0, 0, 0, nil, errTruncated
		}
		b.data = b.data[n:]
	default:
		err = fmt.Errorf("unsupported wire type %d", wire)
	}
	return field, wire, v, sub, err
}

// cpuReport prints the profile's time by brain beside the bot-hours the
// meter counted for each.
func cpuReport(w io.Writer, p *cpuProfile, h *halves) {
	var total, labelled float64
	for bucket, s := range p.Seconds {
		total += s
		if bucket != cpuUnlabelled {
			labelled += s
		}
	}
	var hours float64
	for _, u := range h.Brain {
		hours += u.Hours
	}
	fmt.Fprintln(w, "\n== CPU by brain (profile label brain=) ==")
	if p.Duration > 0 {
		fmt.Fprintf(w, "profile covers %s s, %s CPU seconds in %s samples (%.2f cores on average)\n",
			thousands(p.Duration), thousands(total), thousands(float64(sumInts(p.Samples))), total/p.Duration)
	} else {
		fmt.Fprintf(w, "%s CPU seconds in %s samples\n", thousands(total), thousands(float64(sumInts(p.Samples))))
	}
	if labelled == 0 {
		fmt.Fprintln(w, "no sample carries a brain label (a profile from before the label, or of a run without it): CPU is not split by brain")
		return
	}
	fmt.Fprintf(w, "%-12s %11s %9s %10s %9s %7s %12s\n", "brain", "bot-hours", "of hours", "CPU s", "of CPU", "cores", "CPU/hours")
	for _, bucket := range []string{brainPresent, brainNew, cpuOther, cpuUnlabelled} {
		s := p.Seconds[bucket]
		if p.Samples[bucket] == 0 && h.Brain[bucket] == nil {
			continue
		}
		bh, hourShare, ratio, cores := "-", "-", "-", "-"
		if u := h.Brain[bucket]; u != nil {
			bh = thousands(u.Hours)
			hourShare = fmt.Sprintf("%.1f %%", u.Hours/hours*100)
			if u.Hours > 0 && bucket != cpuUnlabelled {
				ratio = fmt.Sprintf("%.2f", (s/labelled)/(u.Hours/hours))
			}
		}
		if p.Duration > 0 {
			cores = fmt.Sprintf("%.2f", s/p.Duration)
		}
		fmt.Fprintf(w, "%-12s %11s %9s %10s %8.1f %% %7s %12s\n", bucket, bh, hourShare, thousands(s), s/total*100, cores, ratio)
	}
	fmt.Fprintln(w, "CPU/hours: the brain's share of the labelled CPU over its share of the bot-hours (1.00 = the same CPU per bot-hour as the run's mean);")
	fmt.Fprintln(w, "the bot-hours are the whole run's, the CPU only the profile's window; unlabelled time is the process's own")
}

func sumInts(m map[string]int) int {
	var n int
	for _, v := range m {
		n += v
	}
	return n
}
