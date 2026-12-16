package main

import (
	"path/filepath"
	"reflect"
	"testing"
)

func TestServiceArgs(t *testing.T) {
	programData := filepath.Join("C:", "ProgramData")
	config := filepath.Join(programData, "Styli", "config")
	data := filepath.Join(programData, "Styli", "data")
	cases := []struct {
		name    string
		args    []string
		want    []string
		wantErr bool
	}{
		{
			name: "vault and its own folders",
			args: []string{"--vault", filepath.Join("D:", "notes")},
			want: []string{"serve", "--config", config, "--data", data, "--vault", filepath.Join("D:", "notes")},
		},
		{
			name: "vault joined with =",
			args: []string{"--vault=" + filepath.Join("D:", "notes")},
			want: []string{"serve", "--config", config, "--data", data, "--vault=" + filepath.Join("D:", "notes")},
		},
		{
			name:    "no vault",
			args:    []string{"--addr", "0.0.0.0"},
			wantErr: true,
		},
		{
			name:    "no arguments",
			args:    nil,
			wantErr: true,
		},
		{
			name: "config given keeps theirs and still adds data",
			args: []string{"--vault", filepath.Join("D:", "notes"), "--config", filepath.Join("D:", "cfg")},
			want: []string{"serve", "--data", data, "--vault", filepath.Join("D:", "notes"), "--config", filepath.Join("D:", "cfg")},
		},
		{
			name: "other options pass through in order",
			args: []string{"--vault", filepath.Join("D:", "notes"), "--addr", "0.0.0.0", "--no-announce"},
			want: []string{"serve", "--config", config, "--data", data, "--vault", filepath.Join("D:", "notes"), "--addr", "0.0.0.0", "--no-announce"},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := serviceArgs(programData, tc.args)
			if tc.wantErr {
				if err == nil {
					t.Fatalf("serviceArgs(%v) expected an error, got %v", tc.args, got)
				}
				return
			}
			if err != nil {
				t.Fatalf("serviceArgs(%v): %v", tc.args, err)
			}
			if !reflect.DeepEqual(got, tc.want) {
				t.Fatalf("serviceArgs(%v) = %v, want %v", tc.args, got, tc.want)
			}
		})
	}
}

func TestServiceCmdNoVerb(t *testing.T) {
	if got := serviceCmd(nil, nopWriter{}, nopWriter{}); got != 2 {
		t.Fatalf("serviceCmd(nil) = %d, want 2", got)
	}
}

type nopWriter struct{}

func (nopWriter) Write(p []byte) (int, error) { return len(p), nil }
