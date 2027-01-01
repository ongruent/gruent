package deployments

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/ongruent/gruent/libs/engine/workers"
)

// HandleObservation records a runtime worker's observation message (workers.Observation).
//
// A replaced worker reports "stopped" for its old version after the new version is already desired, and
// possibly after the new worker reported "applied". Such stale reports are ignored, so they never
// overwrite the new version's state. Reports of sandboxes also move their session (observeSandbox).
func (s *Service) HandleObservation(ctx context.Context, data []byte) (State, error) {
	var observation workers.Observation
	if err := json.Unmarshal(data, &observation); err != nil {
		return State{}, &InvalidObservationError{Reason: fmt.Sprintf("decode: %v", err)}
	}
	if observation.Kind != workers.KindObservation || observation.DeploymentID == "" || observation.ChannelID == "" {
		return State{}, &InvalidObservationError{Reason: "not a runtime observation"}
	}
	state, err := s.Store.GetByID(ctx, observation.DeploymentID)
	if err != nil {
		return State{}, err
	}
	if state.ChannelID != observation.ChannelID {
		return State{}, &InvalidObservationError{Reason: fmt.Sprintf("deployment %s does not belong to channel %s", state.ID, observation.ChannelID)}
	}
	if state.Environment == EnvironmentSandbox {
		return s.observeSandbox(ctx, state, observation)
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
