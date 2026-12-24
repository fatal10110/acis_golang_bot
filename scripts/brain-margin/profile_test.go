package main

import (
	"bytes"
	"compress/gzip"
	"strings"
	"testing"
)

// A hand encoder for the part of profile.proto the script reads.
type pbOut struct{ b []byte }

func (o *pbOut) varint(v uint64) {
	for v >= 0x80 {
		o.b = append(o.b, byte(v)|0x80)
		v >>= 7
	}
	o.b = append(o.b, byte(v))
}

func (o *pbOut) key(field, wire int) { o.varint(uint64(field<<3 | wire)) }

func (o *pbOut) num(field int, v int64) {
	o.key(field, wireVarint)
	o.varint(uint64(v))
}

func (o *pbOut) bytes(field int, data []byte) {
	o.key(field, wireBytes)
	o.varint(uint64(len(data)))
	o.b = append(o.b, data...)
}

func (o *pbOut) str(field int, s string) { o.bytes(field, []byte(s)) }

type sampleSpec struct {
	label    string // brain label value, "" for none
	extra    bool   // another label before the brain one
	values   []int64
	unpacked bool
}

// profileOf encodes a profile with the string table
// "", samples, count, cpu, nanoseconds, brain, present, new, thread, odd.
func profileOf(duration int64, samples ...sampleSpec) []byte {
	strs := []string{"", "samples", "count", "cpu", "nanoseconds", "brain", "present", "new", "thread", "odd"}
	idx := map[string]int64{}
	for i, s := range strs {
		idx[s] = int64(i)
	}
	var p pbOut
	for _, t := range [][2]string{{"samples", "count"}, {"cpu", "nanoseconds"}} {
		var vt pbOut
		vt.num(1, idx[t[0]])
		vt.num(2, idx[t[1]])
		p.bytes(profSampleType, vt.b)
	}
	for _, s := range samples {
		var sm pbOut
		sm.num(1, 7) // a location id, unread
		if s.unpacked {
			for _, v := range s.values {
				sm.num(sampleValue, v)
			}
		} else {
			var packed pbOut
			for _, v := range s.values {
				packed.varint(uint64(v))
			}
			sm.bytes(sampleValue, packed.b)
		}
		if s.extra {
			var lb pbOut
			lb.num(labelKey, idx["thread"])
			lb.num(labelStr, idx["present"])
			sm.bytes(sampleLabel, lb.b)
		}
		if s.label != "" {
			var lb pbOut
			lb.num(labelKey, idx["brain"])
			lb.num(labelStr, idx[s.label])
			sm.bytes(sampleLabel, lb.b)
		}
		p.bytes(profSample, sm.b)
	}
	for _, s := range strs {
		p.str(profStrings, s)
	}
	p.num(profDuration, duration)
	p.key(12, wire64) // a fixed-width field of no interest
	p.b = append(p.b, make([]byte, 8)...)
	return p.b
}

func gz(t *testing.T, data []byte) []byte {
	t.Helper()
	var buf bytes.Buffer
	w := gzip.NewWriter(&buf)
	if _, err := w.Write(data); err != nil {
		t.Fatal(err)
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

var testSamples = []sampleSpec{
	{label: "present", values: []int64{3, 2_000_000_000}},
	{label: "new", values: []int64{1, 1_000_000_000}, unpacked: true},
	{label: "new", extra: true, values: []int64{1, 500_000_000}},
	{label: "odd", values: []int64{1, 250_000_000}},
	{values: []int64{9, 4_000_000_000}},
	{extra: true, values: []int64{1, 500_000_000}}, // a label that is not the brain's
}

func TestReadProfile(t *testing.T) {
	raw := profileOf(30_000_000_000, testSamples...)
	for name, data := range map[string][]byte{"plain": raw, "gzip": gz(t, raw)} {
		t.Run(name, func(t *testing.T) {
			p, err := readProfile(bytes.NewReader(data))
			if err != nil {
				t.Fatal(err)
			}
			wantSec := map[string]float64{brainPresent: 2, brainNew: 1.5, cpuOther: 0.25, cpuUnlabelled: 4.5}
			wantN := map[string]int{brainPresent: 1, brainNew: 2, cpuOther: 1, cpuUnlabelled: 2}
			for k, w := range wantSec {
				if p.Seconds[k] != w || p.Samples[k] != wantN[k] {
					t.Errorf("%s: %v s in %d samples, want %v and %d", k, p.Seconds[k], p.Samples[k], w, wantN[k])
				}
			}
			if p.Duration != 30 {
				t.Errorf("duration = %v, want 30", p.Duration)
			}
		})
	}
}

func TestReadProfileLastValueWithoutCPUType(t *testing.T) {
	// A profile whose types are not named cpu is read by its last value.
	var vt, p pbOut
	vt.num(1, 1)
	p.bytes(profSampleType, vt.b)
	var sm pbOut
	sm.bytes(sampleValue, []byte{5})
	p.bytes(profSample, sm.b)
	p.str(profStrings, "")
	p.str(profStrings, "samples")
	got, err := decodeProfile(p.b)
	if err != nil {
		t.Fatal(err)
	}
	if got.Samples[cpuUnlabelled] != 1 || got.Seconds[cpuUnlabelled] != 5e-9 {
		t.Errorf("got %+v", got)
	}
}

func TestReadProfileErrors(t *testing.T) {
	raw := profileOf(1, testSamples...)
	tests := []struct {
		name string
		data []byte
	}{
		{"truncated message", raw[:len(raw)-20]},
		{"truncated gzip", gz(t, raw)[:30]},
		{"no sample type", func() []byte { var p pbOut; p.str(profStrings, ""); return p.b }()},
		{"too few values", func() []byte {
			var vt, p, sm pbOut
			vt.num(1, 0)
			p.bytes(profSampleType, vt.b)
			p.bytes(profSampleType, vt.b)
			sm.bytes(sampleValue, []byte{1})
			p.bytes(profSample, sm.b)
			return p.b
		}()},
		{"varint too long", bytes.Repeat([]byte{0xff}, 12)},
		{"a group", []byte{0x0b}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if _, err := readProfile(bytes.NewReader(tt.data)); err == nil {
				t.Fatal("no error")
			}
		})
	}
}

func TestCPUReport(t *testing.T) {
	h := groupByBrain(mustParse(t, unevenLog)) // present 4 bot-hours, new 6
	p, err := decodeProfile(profileOf(30_000_000_000, testSamples...))
	if err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	cpuReport(&out, p, h)
	got := out.String()
	// Labelled CPU 3.75 s: present 2 (53.3 %) over 4 of 10 hours (40 %) = 1.33;
	// new 1.5 (40 %) over 6 of 10 (60 %) = 0.67.
	for _, want := range []string{
		"profile covers 30 s, 8 CPU seconds in 6 samples",
		"1.33",
		"0.67",
		"unlabelled",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("report lacks %q:\n%s", want, got)
		}
	}
}

func TestCPUReportWithoutLabel(t *testing.T) {
	h := groupByBrain(mustParse(t, unevenLog))
	p, err := decodeProfile(profileOf(30_000_000_000, sampleSpec{values: []int64{1, 1_000_000_000}}))
	if err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	cpuReport(&out, p, h)
	if !strings.Contains(out.String(), "no sample carries a brain label") || strings.Contains(out.String(), "CPU/hours") {
		t.Errorf("report:\n%s", out.String())
	}
}

func TestRunWithProfile(t *testing.T) {
	p, err := decodeProfile(profileOf(30_000_000_000, testSamples...))
	if err != nil {
		t.Fatal(err)
	}
	out, err := runText(t, unevenLog, p)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out, "== CPU by brain") {
		t.Errorf("no CPU section:\n%s", out)
	}
	out, err = runText(t, unevenLog, nil)
	if err != nil || strings.Contains(out, "== CPU by brain") {
		t.Errorf("a CPU section without a profile (%v)", err)
	}
}
