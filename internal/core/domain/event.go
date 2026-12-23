package domain

import (
	"encoding/json"
	"fmt"
	"time"

	"github.com/google/uuid"
	"go.opentelemetry.io/otel/propagation"
)

type Event struct {
	Id           uuid.UUID              `json:"id"`
	Type         string                 `json:"type"`
	AggregateId  uuid.UUID              `json:"aggregateId"`
	OccurredAt   time.Time              `json:"occurredAt"`
	Payload      json.RawMessage        `json:"payload"`
	TraceContent propagation.MapCarrier `json:"traceContext"`
}

func NewEvent[P any](aggregateId uuid.UUID, t string, payload P) (Event, error) {
	data, err := json.Marshal(payload)
	if err != nil {
		return Event{}, fmt.Errorf("marshal: %w", err)
	}

	return Event{
		Id:          uuid.Must(uuid.NewV7()),
		AggregateId: aggregateId,
		Type:        t,
		Payload:     data,
	}, nil
}

func (e Event) Encode() ([]byte, error) {
	return json.Marshal(e)
}

func DecodeEvent(data []byte) (Event, error) {
	var e Event
	if err := json.Unmarshal(data, &e); err != nil {
		return Event{}, err
	}
	return e, nil
}
