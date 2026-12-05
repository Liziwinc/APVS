package domain

import (
	"errors"
	"testing"
)

func TestParseFilter(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		input   string
		want    Filter
		wantErr bool
	}{
		{name: "grayscale", input: "grayscale", want: FilterGrayscale},
		{name: "blur", input: "blur", want: FilterBlur},
		{name: "invert", input: "invert", want: FilterInvert},
		{name: "case insensitive", input: "  INVERT ", want: FilterInvert},
		{name: "empty", input: "", wantErr: true},
		{name: "unknown", input: "sepia", wantErr: true},
	}

	for _, tt := range tests {
		tt := tt
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			got, err := ParseFilter(tt.input)
			if tt.wantErr {
				if !errors.Is(err, ErrInvalidFilter) {
					t.Fatalf("ParseFilter(%q) error = %v, want ErrInvalidFilter", tt.input, err)
				}
				return
			}
			if err != nil {
				t.Fatalf("ParseFilter(%q) error = %v", tt.input, err)
			}
			if got != tt.want {
				t.Fatalf("ParseFilter(%q) = %q, want %q", tt.input, got, tt.want)
			}
		})
	}
}

func TestParseStatus(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		input   string
		want    Status
		wantErr bool
	}{
		{name: "pending", input: "pending", want: StatusPending},
		{name: "done", input: "done", want: StatusDone},
		{name: "failed", input: "failed", want: StatusFailed},
		{name: "case insensitive", input: " DONE ", want: StatusDone},
		{name: "empty", input: "", wantErr: true},
		{name: "unknown", input: "running", wantErr: true},
	}

	for _, tt := range tests {
		tt := tt
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			got, err := ParseStatus(tt.input)
			if tt.wantErr {
				if !errors.Is(err, ErrInvalidStatus) {
					t.Fatalf("ParseStatus(%q) error = %v, want ErrInvalidStatus", tt.input, err)
				}
				return
			}
			if err != nil {
				t.Fatalf("ParseStatus(%q) error = %v", tt.input, err)
			}
			if got != tt.want {
				t.Fatalf("ParseStatus(%q) = %q, want %q", tt.input, got, tt.want)
			}
		})
	}
}

func TestStatusTerminal(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name   string
		status Status
		want   bool
	}{
		{name: "pending", status: StatusPending, want: false},
		{name: "done", status: StatusDone, want: true},
		{name: "failed", status: StatusFailed, want: true},
		{name: "unknown", status: Status("running"), want: false},
	}

	for _, tt := range tests {
		tt := tt
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			if got := tt.status.Terminal(); got != tt.want {
				t.Fatalf("%q.Terminal() = %v, want %v", tt.status, got, tt.want)
			}
		})
	}
}

func TestResultValidate(t *testing.T) {
	t.Parallel()

	errorText := "decode failed"
	tests := []struct {
		name    string
		result  Result
		wantErr bool
	}{
		{
			name:   "done",
			result: Result{TaskID: "0123456789abcdef", Status: StatusDone, WorkerID: "worker-1", DurationMS: 12},
		},
		{
			name:   "failed",
			result: Result{TaskID: "0123456789abcdef", Status: StatusFailed, WorkerID: "worker-1", DurationMS: 12, Error: &errorText},
		},
		{
			name:    "done with error",
			result:  Result{TaskID: "0123456789abcdef", Status: StatusDone, WorkerID: "worker-1", DurationMS: 12, Error: &errorText},
			wantErr: true,
		},
		{
			name:    "failed without error",
			result:  Result{TaskID: "0123456789abcdef", Status: StatusFailed, WorkerID: "worker-1", DurationMS: 12},
			wantErr: true,
		},
		{
			name:    "empty task id",
			result:  Result{Status: StatusDone, WorkerID: "worker-1"},
			wantErr: true,
		},
		{
			name:    "non-terminal status",
			result:  Result{TaskID: "0123456789abcdef", Status: StatusPending, WorkerID: "worker-1"},
			wantErr: true,
		},
		{
			name:    "empty worker id",
			result:  Result{TaskID: "0123456789abcdef", Status: StatusDone},
			wantErr: true,
		},
		{
			name:    "negative duration",
			result:  Result{TaskID: "0123456789abcdef", Status: StatusDone, WorkerID: "worker-1", DurationMS: -1},
			wantErr: true,
		},
	}

	for _, tt := range tests {
		tt := tt
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			err := tt.result.Validate()
			if (err != nil) != tt.wantErr {
				t.Fatalf("Validate() error = %v, wantErr = %v", err, tt.wantErr)
			}
		})
	}
}
