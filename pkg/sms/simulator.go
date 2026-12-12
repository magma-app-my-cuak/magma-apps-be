package sms

import (
	"fmt"

	"github.com/magma-apps/magma-apps-be/domain/contracts"
)

type simulator struct{ outcome string }

func NewSimulator(outcome string) (contracts.BroadcastSimulator, error) {
	switch outcome {
	case "", "success", "failure", "timeout", "partial":
		return simulator{outcome: outcome}, nil
	default:
		return nil, fmt.Errorf("BROADCAST_MOCK_OUTCOME must be success, failure, timeout, or partial")
	}
}

func (s simulator) SimulateSMS(index int) string {
	switch s.outcome {
	case "failure":
		return "failed"
	case "timeout":
		return "unknown"
	case "partial":
		if index%2 == 1 {
			return "failed"
		}
	}
	return "simulated"
}
