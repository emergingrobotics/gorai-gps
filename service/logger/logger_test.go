package logger

import (
	"context"
	"testing"

	"github.com/emergingrobotics/gorai/pkg/registry"
	"github.com/emergingrobotics/gorai/pkg/resource"
)

func TestLoggerRegistration(t *testing.T) {
	_, err := registry.LookupService("gps", "logger")
	if err != nil {
		t.Fatalf("expected gps/logger to be registered: %v", err)
	}
}

func newTestLogger(t *testing.T) *Service {
	t.Helper()
	conf := registry.Config{
		"name":       "test-logger",
		"robot_name": "test-robot",
		"gps_name":   "main-gps",
		"verbose":    true,
	}

	raw, err := New(context.Background(), nil, conf)
	if err != nil {
		t.Fatalf("New() failed: %v", err)
	}

	svc, ok := raw.(*Service)
	if !ok {
		t.Fatalf("New() returned %T, want *Service", raw)
	}
	return svc
}

func TestLoggerName(t *testing.T) {
	svc := newTestLogger(t)
	name := svc.Name()

	if name.Namespace != "gorai" {
		t.Errorf("Namespace = %q, want %q", name.Namespace, "gorai")
	}
	if name.Type != "service" {
		t.Errorf("Type = %q, want %q", name.Type, "service")
	}
	if name.Subtype != "gps" {
		t.Errorf("Subtype = %q, want %q", name.Subtype, "gps")
	}
}

func TestLoggerDoCommandPing(t *testing.T) {
	svc := newTestLogger(t)
	result, err := svc.DoCommand(context.Background(), map[string]any{"command": "ping"})
	if err != nil {
		t.Fatalf("DoCommand(ping) failed: %v", err)
	}
	if result["response"] != "pong" {
		t.Errorf("response = %v, want %q", result["response"], "pong")
	}
}

func TestLoggerDoCommandStatus(t *testing.T) {
	svc := newTestLogger(t)
	result, err := svc.DoCommand(context.Background(), map[string]any{"command": "status"})
	if err != nil {
		t.Fatalf("DoCommand(status) failed: %v", err)
	}
	if result["running"] != false {
		t.Errorf("running = %v, want false", result["running"])
	}
}

func TestLoggerDoCommandUnknown(t *testing.T) {
	svc := newTestLogger(t)
	_, err := svc.DoCommand(context.Background(), map[string]any{"command": "nonexistent"})
	if err == nil {
		t.Fatal("expected error for unknown command")
	}
}

func TestLoggerCloseIdempotent(t *testing.T) {
	svc := newTestLogger(t)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	if err := svc.Start(ctx); err != nil {
		t.Fatalf("Start() failed: %v", err)
	}

	if err := svc.Close(context.Background()); err != nil {
		t.Fatalf("first Close() failed: %v", err)
	}
	if err := svc.Close(context.Background()); err != nil {
		t.Fatalf("second Close() failed: %v", err)
	}
}

func TestLoggerResourceInterface(t *testing.T) {
	svc := newTestLogger(t)
	var _ resource.Resource = svc
}
