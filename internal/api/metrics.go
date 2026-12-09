package api

import (
	"errors"

	"github.com/prometheus/client_golang/prometheus"
)

const (
	namespace = "ghep"
)

type metrics struct {
	eventsReceivedTotal      prometheus.Counter
	eventsHandledTotal       prometheus.Counter
	eventsHandledFailedTotal prometheus.Counter
}

func newCounter(opts prometheus.CounterOpts) prometheus.Counter {
	counter := prometheus.NewCounter(opts)
	if err := prometheus.Register(counter); err != nil {
		if alreadyRegistered, ok := errors.AsType[prometheus.AlreadyRegisteredError](err); ok {
			return alreadyRegistered.ExistingCollector.(prometheus.Counter)
		}

		panic(err)
	}

	return counter
}

func newMetrics() *metrics {
	m := &metrics{
		eventsReceivedTotal: newCounter(prometheus.CounterOpts{
			Name:      "events_received_total",
			Help:      "every valid webhook that hits POST /events",
			Namespace: namespace,
		}),
		eventsHandledTotal: newCounter(prometheus.CounterOpts{
			Namespace:   namespace,
			Name:        "events_handled_total",
			Help:        "events actually routed to a team",
			ConstLabels: prometheus.Labels{},
		}),
		eventsHandledFailedTotal: newCounter(prometheus.CounterOpts{
			Namespace:   namespace,
			Name:        "events_handled_failed_total",
			Help:        "events actually routed to a team, but failed",
			ConstLabels: prometheus.Labels{},
		}),
	}

	return m
}
