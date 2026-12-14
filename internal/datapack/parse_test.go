package datapack

import "testing"

func TestDecodeInt32(t *testing.T) {
	tests := []struct {
		in      string
		want    int32
		wantErr bool
	}{
		{in: "0", want: 0},
		{in: "20001", want: 20001},
		{in: "-182829", want: -182829},
		{in: "+7", want: 7},
		{in: "0x4E85", want: 20101},
		{in: "#ff", want: 255},
		{in: "017", want: 15},
		{in: "2147483647", want: 2147483647},
		{in: "-2147483648", want: -2147483648},
		{in: "2147483648", wantErr: true},
		{in: "-2147483649", wantErr: true},
		{in: "", wantErr: true},
		{in: "-", wantErr: true},
		{in: "--1", wantErr: true},
		{in: "0x", wantErr: true},
		{in: "1_000", wantErr: true},
		{in: "08", wantErr: true},
		{in: " 1", wantErr: true},
	}
	for _, tt := range tests {
		got, err := decodeInt32(tt.in)
		if (err != nil) != tt.wantErr || got != tt.want {
			t.Errorf("decodeInt32(%q) = %d, %v; want %d, error %v", tt.in, got, err, tt.want, tt.wantErr)
		}
	}
}
