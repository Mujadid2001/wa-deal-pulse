package main

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"reflect"
	"testing"
)

type recordingHTTP struct {
	order *[]string
	err   error
}

func (r recordingHTTP) Shutdown(context.Context) error {
	*r.order = append(*r.order, "http")
	return r.err
}

type recordingRiver struct {
	order *[]string
	err   error
}

func (r recordingRiver) Stop(context.Context) error {
	*r.order = append(*r.order, "river")
	return r.err
}

func TestShutdownAllStopsInOrder(t *testing.T) {
	var order []string
	targets := shutdownTargets{
		HTTP:  recordingHTTP{order: &order},
		River: recordingRiver{order: &order},
		Redis: func() error {
			order = append(order, "redis")
			return nil
		},
		Postgres: func() { order = append(order, "postgres") },
	}
	shutdownAll(context.Background(), targets, slog.New(slog.NewTextHandler(io.Discard, nil)))
	want := []string{"http", "river", "redis", "postgres"}
	if !reflect.DeepEqual(order, want) {
		t.Fatalf("shutdown order = %v, want %v", order, want)
	}
}

func TestShutdownAllContinuesAfterErrors(t *testing.T) {
	var order []string
	targets := shutdownTargets{
		HTTP:  recordingHTTP{order: &order, err: errors.New("http failed")},
		River: recordingRiver{order: &order, err: errors.New("river failed")},
		Redis: func() error {
			order = append(order, "redis")
			return errors.New("redis failed")
		},
		Postgres: func() { order = append(order, "postgres") },
	}
	shutdownAll(context.Background(), targets, slog.New(slog.NewTextHandler(io.Discard, nil)))
	want := []string{"http", "river", "redis", "postgres"}
	if !reflect.DeepEqual(order, want) {
		t.Fatalf("shutdown order = %v, want %v", order, want)
	}
}
