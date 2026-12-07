package rabbitmq

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"unicode/utf8"

	"apvs/internal/domain"
)

func TestTaskMessage_MarshalExactFields(t *testing.T) {
	t.Parallel()

	msg := NewTaskMessage("0123456789abcdef", domain.FilterBlur, "/data/input/0123456789abcdef.png", "/data/output/0123456789abcdef.jpg")

	body, err := json.Marshal(msg)
	if err != nil {
		t.Fatalf("Marshal() error = %v", err)
	}

	var raw map[string]json.RawMessage
	if err := json.Unmarshal(body, &raw); err != nil {
		t.Fatalf("Unmarshal() error = %v", err)
	}

	wantKeys := []string{"task_id", "filter", "input_path", "output_path"}
	if len(raw) != len(wantKeys) {
		t.Fatalf("field count = %d, want %d; body = %s", len(raw), len(wantKeys), body)
	}
	for _, key := range wantKeys {
		if _, ok := raw[key]; !ok {
			t.Fatalf("missing field %q in %s", key, body)
		}
	}

	var filter string
	if err := json.Unmarshal(raw["filter"], &filter); err != nil {
		t.Fatalf("decode filter: %v", err)
	}
	if filter != "blur" {
		t.Fatalf("filter = %q, want %q", filter, "blur")
	}
}

func TestTaskMessage_Validate(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		message TaskMessage
		wantErr bool
	}{
		{
			name:    "valid",
			message: NewTaskMessage("0123456789abcdef", domain.FilterGrayscale, "/data/input/a.jpg", "/data/output/a.jpg"),
		},
		{
			name:    "empty task id",
			message: NewTaskMessage("", domain.FilterGrayscale, "/data/input/a.jpg", "/data/output/a.jpg"),
			wantErr: true,
		},
		{
			name:    "unknown filter",
			message: NewTaskMessage("0123456789abcdef", domain.Filter("sepia"), "/data/input/a.jpg", "/data/output/a.jpg"),
			wantErr: true,
		},
		{
			name:    "empty input path",
			message: NewTaskMessage("0123456789abcdef", domain.FilterInvert, "", "/data/output/a.jpg"),
			wantErr: true,
		},
		{
			name:    "empty output path",
			message: NewTaskMessage("0123456789abcdef", domain.FilterInvert, "/data/input/a.jpg", ""),
			wantErr: true,
		},
		{
			name:    "relative input path",
			message: NewTaskMessage("0123456789abcdef", domain.FilterInvert, "data/input/a.jpg", "/data/output/a.jpg"),
			wantErr: true,
		},
		{
			name:    "newline in output path",
			message: NewTaskMessage("0123456789abcdef", domain.FilterInvert, "/data/input/a.jpg", "/data/output/a.jpg\n"),
			wantErr: true,
		},
		{
			name:    "nul in input path",
			message: NewTaskMessage("0123456789abcdef", domain.FilterInvert, "/data/input/a\x00.jpg", "/data/output/a.jpg"),
			wantErr: true,
		},
		{
			name:    "unclean input path",
			message: NewTaskMessage("0123456789abcdef", domain.FilterInvert, "/data/input/../input/a.jpg", "/data/output/a.jpg"),
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			err := tt.message.Validate()
			if (err != nil) != tt.wantErr {
				t.Fatalf("Validate() error = %v, wantErr = %v", err, tt.wantErr)
			}
		})
	}
}

func TestDecodeResult(t *testing.T) {
	t.Parallel()

	errorText := "decode failed"
	tests := []struct {
		name    string
		body    string
		want    domain.Result
		wantErr bool
	}{
		{
			name: "done",
			body: `{"task_id":"0123456789abcdef","status":"done","worker_id":"cpp-worker-1","duration_ms":38,"error":null}`,
			want: domain.Result{
				TaskID:     "0123456789abcdef",
				Status:     domain.StatusDone,
				WorkerID:   "cpp-worker-1",
				DurationMS: 38,
			},
		},
		{
			name: "failed",
			body: `{"task_id":"0123456789abcdef","status":"failed","worker_id":"cpp-worker-2","duration_ms":5,"error":"decode failed"}`,
			want: domain.Result{
				TaskID:     "0123456789abcdef",
				Status:     domain.StatusFailed,
				WorkerID:   "cpp-worker-2",
				DurationMS: 5,
				Error:      &errorText,
			},
		},
		{
			name: "done with blank error",
			body: `{"task_id":"0123456789abcdef","status":"done","worker_id":"cpp-worker-1","duration_ms":38,"error":""}`,
			want: domain.Result{
				TaskID:     "0123456789abcdef",
				Status:     domain.StatusDone,
				WorkerID:   "cpp-worker-1",
				DurationMS: 38,
			},
		},
		{name: "broken json", body: `{"task_id":`, wantErr: true},
		{name: "done with error", body: `{"task_id":"0123456789abcdef","status":"done","worker_id":"w","duration_ms":1,"error":"boom"}`, wantErr: true},
		{name: "failed without error", body: `{"task_id":"0123456789abcdef","status":"failed","worker_id":"w","duration_ms":1}`, wantErr: true},
		{name: "failed with blank error", body: `{"task_id":"0123456789abcdef","status":"failed","worker_id":"w","duration_ms":1,"error":"  "}`, wantErr: true},
		{name: "unknown status", body: `{"task_id":"0123456789abcdef","status":"running","worker_id":"w","duration_ms":1}`, wantErr: true},
		{name: "pending status", body: `{"task_id":"0123456789abcdef","status":"pending","worker_id":"w","duration_ms":1}`, wantErr: true},
		{name: "empty task id", body: `{"status":"done","worker_id":"w","duration_ms":1}`, wantErr: true},
		{name: "empty worker id", body: `{"task_id":"0123456789abcdef","status":"done","duration_ms":1}`, wantErr: true},
		{name: "negative duration", body: `{"task_id":"0123456789abcdef","status":"done","worker_id":"w","duration_ms":-1}`, wantErr: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			got, err := DecodeResult([]byte(tt.body))
			if (err != nil) != tt.wantErr {
				t.Fatalf("DecodeResult() error = %v, wantErr = %v", err, tt.wantErr)
			}
			if tt.wantErr {
				return
			}
			if got.TaskID != tt.want.TaskID || got.Status != tt.want.Status || got.WorkerID != tt.want.WorkerID || got.DurationMS != tt.want.DurationMS {
				t.Fatalf("DecodeResult() = %+v, want %+v", got, tt.want)
			}
			if (got.Error == nil) != (tt.want.Error == nil) {
				t.Fatalf("Error = %v, want %v", got.Error, tt.want.Error)
			}
			if got.Error != nil && *got.Error != *tt.want.Error {
				t.Fatalf("Error = %q, want %q", *got.Error, *tt.want.Error)
			}
		})
	}
}

func TestDecodeResult_TruncatesLongError(t *testing.T) {
	t.Parallel()

	long := strings.Repeat("я", domain.MaxResultErrorRunes+50)
	body := fmt.Sprintf(
		`{"task_id":"0123456789abcdef","status":"failed","worker_id":"w","duration_ms":1,"error":%q}`,
		long,
	)

	result, err := DecodeResult([]byte(body))
	if err != nil {
		t.Fatalf("DecodeResult() error = %v", err)
	}
	if result.Error == nil {
		t.Fatal("Error = nil, want truncated text")
	}
	if got := utf8.RuneCountInString(*result.Error); got != domain.MaxResultErrorRunes {
		t.Fatalf("error length = %d runes, want %d", got, domain.MaxResultErrorRunes)
	}
}
