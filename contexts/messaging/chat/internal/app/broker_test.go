package app_test

import (
	"slices"
	"strconv"
	"testing"
	"time"

	"github.com/twmb/franz-go/pkg/kgo"
	"google.golang.org/protobuf/proto"

	"github.com/buidangphuc/agora/contexts/messaging/chat/internal/app"
	eventsv1 "github.com/buidangphuc/agora/packages/go/gen/platform/events/v1"
	"github.com/buidangphuc/agora/packages/go/pkg/testkit"
)

func TestTheRunningServicePublishesEachMessageOnceInSendOrder(t *testing.T) {
	url := migratedURL(t)
	brokers := testkit.Redpanda(t)
	s := chatSettings(testkit.FreePort(t), url)
	s.Kafka.Brokers = brokers
	testkit.Produce(t, brokers, s.Events.ChatTopic, "begin", nil)
	r := startWith(t, s, app.Options{})
	waitServing(t, r)

	busy := newThread(t, r, "seller-1", "listing-1")
	quiet := newThread(t, r, "seller-2", "listing-2")
	want := map[string][]string{quiet: {"other"}}
	for i := range 6 {
		content := "m" + strconv.Itoa(i)
		send(t, r, busy, content)
		want[busy] = append(want[busy], content)
	}
	send(t, r, quiet, "other")

	testkit.Eventually(t, 30*time.Second, func() bool {
		return countRows(t, url, "status = 'published'") == 7 && countRows(t, url, "status <> 'published'") == 0
	})
	r.stop(t)
	testkit.Produce(t, brokers, s.Events.ChatTopic, "end", nil)

	records := testkit.ReadAll(t, brokers, s.Events.ChatTopic, 9, 30*time.Second)
	if string(records[8].Key) != "end" {
		t.Fatal("the topic holds more than the 7 sent messages")
	}
	got, ids := map[string][]string{}, map[string]bool{}
	for _, rec := range records[1:8] {
		got[string(rec.Key)] = append(got[string(rec.Key)], contentOf(t, rec))
		ids[eventIDOf(t, rec)] = true
	}
	for thread, contents := range want {
		if !slices.Equal(got[thread], contents) {
			t.Errorf("messages keyed by thread %s = %v, want %v", thread, got[thread], contents)
		}
	}
	if len(ids) != 7 {
		t.Errorf("distinct event ids = %d, want 7", len(ids))
	}
}

func eventIDOf(t *testing.T, rec *kgo.Record) string {
	t.Helper()
	env := &eventsv1.EventEnvelope{}
	if err := proto.Unmarshal(rec.Value, env); err != nil {
		t.Fatal(err)
	}
	return env.GetEventId()
}
