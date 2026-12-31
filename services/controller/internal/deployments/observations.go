package deployments

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/ongruent/gruent/libs/engine/workers"
	"github.com/ongruent/gruent/services/controller/internal/runtimes"
)

// HandleObservation records a runtime worker's observation message (workers.Observation).
//
// A replaced worker reports "stopped" for its old version after the new version is already desired, and
// possibly after the new worker reported "applied". Such stale reports are ignored, so they never
// overwrite the new version's state.
//
// Workers deployed before deployments had IDs only name their channel. They run its production deployment,
// until publishing replaces them. Their reports are ignored from then on, because the replacement may run
// the same version.
func (s *Service) HandleObservation(ctx context.Context, data []byte) (State, error) {
	var observation workers.Observation
	if err := json.Unmarshal(data, &observation); err != nil {
		return State{}, &InvalidObservationError{Reason: fmt.Sprintf("decode: %v", err)}
	}
	if observation.Kind != workers.KindObservation || observation.ChannelID == "" {
		return State{}, &InvalidObservationError{Reason: "not a runtime observation"}
	}
	var state State
	var err error
	if observation.DeploymentID == "" {
		state, err = s.Store.Get(ctx, observation.ChannelID, EnvironmentProduction)
	} else {
		state, err = s.Store.GetByID(ctx, observation.DeploymentID)
	}
	if err != nil {
		return State{}, err
	}
	if state.ChannelID != observation.ChannelID {
		return State{}, &InvalidObservationError{Reason: fmt.Sprintf("deployment %s does not belong to channel %s", state.ID, observation.ChannelID)}
	}
	if observation.DeploymentID == "" && !runtimes.IsLegacyWorker(state.Worker) {
		return state, nil
	}
	if observation.Status == workers.StatusStopped && state.DesiredState == DesiredPublished && state.DesiredVersion() != observation.PlanVersion {
		return state, nil
	}
	return s.RecordObserved(ctx, Observation{
		DeploymentID: state.ID,
		Status:       observation.Status,
		Version:      observation.PlanVersion,
		Message:      observation.Message,
	})
}
