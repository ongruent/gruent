package deployments

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/ongruent/gruent/libs/engine/workers"
	"github.com/ongruent/gruent/services/controller/internal/artifacts"
	"github.com/ongruent/gruent/services/controller/internal/compiler"
	"github.com/ongruent/gruent/services/controller/internal/plan"
	"github.com/ongruent/gruent/services/controller/internal/runtimes"
	"github.com/rs/zerolog/log"
)

// Session statuses. SessionEnded and SessionFailed are final.
const (
	SessionStarting = "starting"
	SessionRunning  = "running"
	SessionEnded    = "ended"
	SessionFailed   = "failed"
)

// Reasons why a session ended.
const (
	EndReasonStopped = "stopped"
	EndReasonExpired = "expired"
)

var (
	// ErrSandboxActive is returned when a channel's sandbox can't start because it has one already.
	ErrSandboxActive = errors.New("the channel's sandbox is already starting or running")
	// ErrSandboxCleanup is returned while the worker and route of the last session still have to be removed.
	ErrSandboxCleanup = errors.New("the channel's last sandbox is still being removed, try again in a moment")
	// ErrSandboxUnavailable is returned when the controller has no cluster to run sandboxes in.
	ErrSandboxUnavailable = errors.New("sandboxes are not available: no cluster is configured to run them")
	// ErrNoVersion is returned when the draft can't be tested because it was never recorded as a version.
	ErrNoVersion = errors.New("the channel's draft has no version yet, save the channel first")
	// ErrSandboxSession is returned when a sandbox is published or unpublished without a session.
	ErrSandboxSession = errors.New("a sandbox runs in a session: start or stop its session instead")
)

// Time limits of the controller's own work on a session. The lock outlasts the work, so that no other
// controller touches the worker and route in the meantime, and passes if the controller stopped halfway.
const (
	sessionLock        = 2 * time.Minute
	sessionWorkTimeout = time.Minute
)

// Bounds of SessionPolicy.
const (
	maxSessionDuration = 7 * 24 * time.Hour
	maxStartTimeout    = time.Hour
)

// SessionPolicy is the operator's time limits for sandbox sessions. Changes apply to new sessions.
type SessionPolicy struct {
	// Duration is how long a session runs once its worker is ready. Zero means no limit.
	Duration time.Duration
	// StartTimeout is how long a worker may take to get ready.
	StartTimeout time.Duration
}

// DefaultSessionPolicy returns the time limits that apply unless the operator changes them.
func DefaultSessionPolicy() SessionPolicy {
	return SessionPolicy{Duration: 10 * time.Minute, StartTimeout: 5 * time.Minute}
}

// Validate reports every time limit that is out of range.
func (p SessionPolicy) Validate() error {
	var problems []error
	if p.Duration < 0 || p.Duration > maxSessionDuration {
		problems = append(problems, fmt.Errorf("sandbox session duration must be between 0 (no limit) and %d seconds, got %d", int(maxSessionDuration.Seconds()), int(p.Duration.Seconds())))
	}
	if p.StartTimeout < time.Second || p.StartTimeout > maxStartTimeout {
		problems = append(problems, fmt.Errorf("sandbox start timeout must be between 1 and %d seconds, got %d", int(maxStartTimeout.Seconds()), int(p.StartTimeout.Seconds())))
	}
	return errors.Join(problems...)
}

// Session is one run of a channel version in the channel's sandbox. See SANDBOXES.md for its states.
type Session struct {
	ID           string
	DeploymentID string
	ChannelID    string
	// ChannelVersion is the tested version.
	ChannelVersion int
	// PlanVersion is the plan that the sandbox runs.
	PlanVersion string
	// Production holds the versions of the artifacts compiled for production from the same inputs.
	Production ProductionArtifacts

	Status string
	// EndReason is set for ended sessions, and FailureReason, which is written for the user, for failed ones.
	EndReason     string
	FailureReason string

	StartedAt time.Time
	// ReadyAt is when the worker was ready, or nil if it never was. The countdown to ExpiresAt starts here.
	ReadyAt *time.Time
	// ExpiresAt is nil until the worker is ready, and for sessions without a time limit.
	ExpiresAt *time.Time
	EndedAt   *time.Time

	// CleanedUp means that the worker and route were removed.
	CleanedUp bool
}

// ProductionArtifacts are the versions of the artifacts that promoting a session deploys.
type ProductionArtifacts struct {
	Plan             string
	DependencyBundle string
	Routing          string
}

// Active reports whether the session is starting or running.
func (s Session) Active() bool {
	return s.Status == SessionStarting || s.Status == SessionRunning
}

// OpenSession is a session that is not over or not cleaned up, compared with the store's clock.
type OpenSession struct {
	Session
	// Expired means that the session's time is up.
	Expired bool
	// StartTimedOut means that the worker should have been ready by now.
	StartTimedOut bool
	// Locked means that a controller is deploying or removing the worker and route.
	Locked bool
}

// NewSession is a session to create, with the prepared versions it uses.
type NewSession struct {
	DeploymentID   string
	ChannelVersion int
	// Sandbox becomes the desired version of the sandbox deployment.
	Sandbox Prepared
	// Production is recorded, but not deployed.
	Production Prepared
	Policy     SessionPolicy
	// Lock is how long the session is locked for its deployment.
	Lock time.Duration
}

// Outcome is how a session finishes.
type Outcome struct {
	Status        string
	EndReason     string
	FailureReason string
}

func ended(reason string) Outcome  { return Outcome{Status: SessionEnded, EndReason: reason} }
func failed(reason string) Outcome { return Outcome{Status: SessionFailed, FailureReason: reason} }

// SessionStore persists sandbox sessions. Every change is conditional, so that several controllers, requests
// and observations can work on the same session.
type SessionStore interface {
	// CreateSession records a starting session, locks it, and makes its plan the desired version of the
	// sandbox deployment, all at once. It returns ErrSandboxActive if the channel has an open session.
	CreateSession(ctx context.Context, session NewSession) (Session, error)
	// GetSession returns a session, or ErrNotFound.
	GetSession(ctx context.Context, id string) (Session, error)
	// LatestSession returns the channel's last started session, or ErrNotFound.
	LatestSession(ctx context.Context, channelID string) (Session, error)
	// ListOpenSessions returns the sessions of all channels that are not over or not cleaned up.
	ListOpenSessions(ctx context.Context) ([]OpenSession, error)
	// SetSessionRunning starts the countdown of a starting session. It does nothing in any other status.
	SetSessionRunning(ctx context.Context, id string) error
	// FinishSession finishes a session that has one of the statuses, and sets its deployment to unpublished.
	// It reports whether it did.
	FinishSession(ctx context.Context, id string, outcome Outcome, from ...string) (bool, error)
	// LockSession locks a session for its cleanup. It reports false if the session isn't over, is cleaned
	// up, or is locked.
	LockSession(ctx context.Context, id string, lock time.Duration) (bool, error)
	UnlockSession(ctx context.Context, id string) error
	// SetSessionCleanedUp records that the worker and route are removed, which lets the next session start.
	SetSessionCleanedUp(ctx context.Context, id string) error
}

// StartSandbox starts a session that runs the channel's draft in its sandbox. It compiles and stores the
// sandbox plan and the production plan from the same inputs, and returns once the worker is deployed. If
// either plan can't be prepared, no session is created and a *PreparationError is returned. A session whose
// worker can't be deployed is returned as failed, without an error. Production is never changed.
func (s *Service) StartSandbox(ctx context.Context, channelID string) (Session, error) {
	if s.Runtimes == nil {
		return Session{}, ErrSandboxUnavailable
	}
	draft, err := s.Channels.Draft(ctx, channelID)
	if errors.Is(err, ErrNotFound) {
		return Session{}, err
	}
	if err != nil {
		return Session{}, &PreparationError{Stage: StageLoad, Err: err}
	}
	if draft.Version == 0 {
		return Session{}, ErrNoVersion
	}
	if err := s.finishLastSandbox(ctx, channelID); err != nil {
		return Session{}, err
	}

	input := draft.Input
	reserved, err := s.Store.Reserve(ctx, input.ChannelID, EnvironmentSandbox, input.SpaceID)
	if err != nil {
		return Session{}, fmt.Errorf("reserve sandbox: %w", err)
	}
	// Both plans use the same revision of every model and connection.
	resolver := &snapshotResolver{resolver: s.Resolver}
	input.SandboxLimits = s.SandboxLimits
	input.Environment = EnvironmentProduction
	production, _, err := s.prepare(ctx, input, resolver)
	if err != nil {
		return Session{}, err
	}
	// The sandbox's path and subject are derived from its deployment ID.
	input.Environment, input.DeploymentID = EnvironmentSandbox, reserved.ID
	sandbox, compiled, err := s.prepare(ctx, input, resolver)
	if err != nil {
		return Session{}, err
	}

	session, err := s.Sessions.CreateSession(ctx, NewSession{
		DeploymentID:   reserved.ID,
		ChannelVersion: draft.Version,
		Sandbox:        sandbox,
		Production:     production,
		Policy:         s.SessionPolicy,
		Lock:           sessionLock,
	})
	if err != nil {
		return Session{}, err
	}

	// The session exists, so a caller that goes away no longer cancels its start.
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), sessionWorkTimeout)
	defer cancel()
	if err := s.deploySandbox(ctx, session, compiled); err != nil {
		log.Error().Err(err).Str("channelId", channelID).Str("sessionId", session.ID).Msg("could not deploy sandbox")
		if _, err := s.Sessions.FinishSession(ctx, session.ID, failed("the sandbox's worker could not be deployed"), SessionStarting, SessionRunning); err != nil {
			return Session{}, fmt.Errorf("record failed start: %w", err)
		}
	}
	if err := s.Sessions.UnlockSession(ctx, session.ID); err != nil {
		return Session{}, err
	}
	session, err = s.Sessions.GetSession(ctx, session.ID)
	if err != nil {
		return Session{}, err
	}
	// It failed, or was stopped while it was being deployed.
	if !session.Active() {
		s.tryCleanUp(ctx, session)
	}
	return session, nil
}

// finishLastSandbox makes sure that the channel's last session is over and cleaned up.
func (s *Service) finishLastSandbox(ctx context.Context, channelID string) error {
	last, err := s.Sessions.LatestSession(ctx, channelID)
	if errors.Is(err, ErrNotFound) || (err == nil && last.CleanedUp) {
		return nil
	}
	if err != nil {
		return err
	}
	if last.Active() {
		return ErrSandboxActive
	}
	return s.cleanUp(ctx, last)
}

// deploySandbox routes and deploys a session's plan.
func (s *Service) deploySandbox(ctx context.Context, session Session, compiled *compiler.Artifacts) error {
	state, err := s.Store.GetByID(ctx, session.DeploymentID)
	if err != nil {
		return err
	}
	if err := s.putRoute(ctx, state, compiled); err != nil {
		return err
	}
	_, err = s.deploy(ctx, state, runtimes.SandboxWorkerName(session.ID), session.ID)
	return err
}

// StopSandbox ends the channel's session early. If the last session is already over, it is returned as it
// is. It returns ErrSandboxNotRunning if the channel never had one.
func (s *Service) StopSandbox(ctx context.Context, channelID string) (Session, error) {
	session, err := s.Sessions.LatestSession(ctx, channelID)
	if errors.Is(err, ErrNotFound) {
		return Session{}, ErrSandboxNotRunning
	}
	if err != nil {
		return Session{}, err
	}
	if session.Active() {
		if _, err := s.Sessions.FinishSession(ctx, session.ID, ended(EndReasonStopped), SessionStarting, SessionRunning); err != nil {
			return Session{}, err
		}
		if session, err = s.Sessions.GetSession(ctx, session.ID); err != nil {
			return Session{}, err
		}
	}
	if !session.CleanedUp && s.Runtimes != nil {
		s.tryCleanUp(ctx, session)
	}
	return session, nil
}

// Sandbox returns the channel's latest session, or ErrNotFound if it never had one.
func (s *Service) Sandbox(ctx context.Context, channelID string) (Session, error) {
	return s.Sessions.LatestSession(ctx, channelID)
}

// RunSessions reconciles sandbox sessions until the context is canceled. It starts right away, which
// finishes the sessions that expired while no controller was running.
func (s *Service) RunSessions(ctx context.Context, interval time.Duration) {
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		if err := s.ReconcileSessions(ctx); err != nil && ctx.Err() == nil {
			log.Error().Err(err).Msg("could not reconcile every sandbox session")
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

// ReconcileSessions ends expired sessions, fails sessions whose worker is gone or didn't get ready in time,
// and removes the workers and routes of sessions that are over. A failed removal is retried the next time.
func (s *Service) ReconcileSessions(ctx context.Context) error {
	sessions, err := s.Sessions.ListOpenSessions(ctx)
	if err != nil {
		return err
	}
	var problems []error
	// Expired sessions end first, so that a slow cluster doesn't extend them.
	for i, session := range sessions {
		if session.Active() && session.Expired {
			problems = append(problems, s.finish(ctx, &sessions[i].Session, ended(EndReasonExpired), SessionRunning))
		}
	}
	clusterAvailable := true
	for i, session := range sessions {
		// While a session is locked for its deployment, its worker may not exist yet.
		if !session.Active() || session.Locked {
			continue
		}
		var worker runtimes.WorkerStatus
		if clusterAvailable {
			if worker, err = s.Runtimes.SandboxStatus(ctx, runtimes.SandboxWorkerName(session.ID)); err != nil {
				// Don't wait for the same error for every session.
				problems = append(problems, err)
				clusterAvailable, worker = false, runtimes.WorkerStatus{}
			}
		}
		switch {
		case worker.Stopped != "":
			problems = append(problems, s.finish(ctx, &sessions[i].Session, failed(worker.Stopped), SessionStarting, SessionRunning))
		case session.Status == SessionStarting && session.StartTimedOut:
			reason := "the sandbox's worker took too long to start"
			if worker.Waiting != "" {
				reason += " (" + worker.Waiting + ")"
			}
			problems = append(problems, s.finish(ctx, &sessions[i].Session, failed(reason), SessionStarting))
		}
	}
	for _, session := range sessions {
		if session.Active() {
			continue
		}
		if err := s.cleanUp(ctx, session.Session); err != nil && !errors.Is(err, ErrSandboxCleanup) {
			problems = append(problems, err)
		}
	}
	return errors.Join(problems...)
}

// finish finishes a session and updates it, unless its status changed in the meantime.
func (s *Service) finish(ctx context.Context, session *Session, outcome Outcome, from ...string) error {
	finished, err := s.Sessions.FinishSession(ctx, session.ID, outcome, from...)
	if err != nil {
		return fmt.Errorf("finish sandbox session %s: %w", session.ID, err)
	}
	if finished {
		session.Status = outcome.Status
		log.Info().Str("channelId", session.ChannelID).Str("sessionId", session.ID).Str("status", outcome.Status).
			Str("reason", outcome.EndReason+outcome.FailureReason).Msg("sandbox session finished")
	}
	return nil
}

// cleanUp removes the worker and route of a session that is over. Its executions, plans and other artifacts
// are kept. It returns ErrSandboxCleanup if another cleanup, or the session's own start, is still in
// progress. After any other failure it can be called again right away.
func (s *Service) cleanUp(ctx context.Context, session Session) error {
	ctx, cancel := context.WithTimeout(ctx, sessionWorkTimeout)
	defer cancel()
	locked, err := s.Sessions.LockSession(ctx, session.ID, sessionLock)
	if err != nil {
		return err
	}
	if !locked {
		current, err := s.Sessions.GetSession(ctx, session.ID)
		if err != nil {
			return err
		}
		if current.CleanedUp {
			return nil
		}
		return ErrSandboxCleanup
	}

	err = func() error {
		state, err := s.Store.GetByID(ctx, session.DeploymentID)
		if err != nil {
			return err
		}
		// Triggers stop first.
		if err := artifacts.DeleteRouteEntry(ctx, s.Artifacts, state.Target()); err != nil {
			return err
		}
		if err := s.Runtimes.Remove(ctx, runtimes.SandboxWorkerName(session.ID)); err != nil {
			return err
		}
		return s.Sessions.SetSessionCleanedUp(ctx, session.ID)
	}()
	if err != nil {
		err = fmt.Errorf("clean up sandbox session %s: %w", session.ID, err)
		unlockCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 10*time.Second)
		defer cancel()
		return errors.Join(err, s.Sessions.UnlockSession(unlockCtx, session.ID))
	}
	return nil
}

// tryCleanUp cleans up a session right away. If that fails, ReconcileSessions retries it.
func (s *Service) tryCleanUp(ctx context.Context, session Session) {
	if err := s.cleanUp(ctx, session); err != nil && !errors.Is(err, ErrSandboxCleanup) {
		log.Error().Err(err).Str("channelId", session.ChannelID).Msg("could not remove sandbox, retrying later")
	}
}

// removeSandbox ends the channel's session, if it has one, and removes its worker and route.
func (s *Service) removeSandbox(ctx context.Context, channelID string) error {
	session, err := s.Sessions.LatestSession(ctx, channelID)
	if errors.Is(err, ErrNotFound) || (err == nil && session.CleanedUp) {
		return nil
	}
	if err != nil {
		return err
	}
	if s.Runtimes == nil {
		return ErrSandboxUnavailable
	}
	if session.Active() {
		if err := s.finish(ctx, &session, ended(EndReasonStopped), SessionStarting, SessionRunning); err != nil {
			return err
		}
	}
	return s.cleanUp(ctx, session)
}

// observeSandbox records the report of a sandbox's worker, and moves its session to the reported status.
// Reports from the worker of another session, or for a session that is over, are ignored: two sessions can
// run the same plan version, so only the session ID tells their workers apart.
func (s *Service) observeSandbox(ctx context.Context, state State, observation workers.Observation) (State, error) {
	session, err := s.Sessions.LatestSession(ctx, state.ChannelID)
	if errors.Is(err, ErrNotFound) {
		return state, nil
	}
	if err != nil {
		return State{}, err
	}
	if session.ID != observation.SessionID || !session.Active() {
		return state, nil
	}
	// Workers repeat that they are ready, in case no controller was running the first time.
	if session.Status == SessionRunning && observation.Status == workers.StatusApplied {
		return state, nil
	}
	state, err = s.RecordObserved(ctx, Observation{
		DeploymentID: state.ID,
		Status:       observation.Status,
		Version:      observation.PlanVersion,
		Message:      observation.Message,
	})
	if err != nil {
		return State{}, err
	}
	switch observation.Status {
	case workers.StatusApplied:
		return state, s.Sessions.SetSessionRunning(ctx, session.ID)
	case workers.StatusFailed:
		reason := observation.Message
		if reason == "" {
			reason = "the sandbox's worker failed"
		}
		return state, s.finish(ctx, &session, failed(reason), SessionStarting, SessionRunning)
	case workers.StatusStopped:
		// The controller only stops workers of sessions that are over.
		return state, s.finish(ctx, &session, failed("the sandbox's worker stopped unexpectedly"), SessionStarting, SessionRunning)
	}
	return state, nil
}

// snapshotResolver resolves every model and connection once, so that compilations that share it use the same
// revisions. It is not safe for concurrent use.
type snapshotResolver struct {
	resolver    compiler.Resolver
	models      map[[2]string]compiler.ModelRecord
	connections map[[2]string]compiler.ConnectionRecord
}

// Model implements compiler.Resolver.
func (r *snapshotResolver) Model(ctx context.Context, spaceID, modelID string) (compiler.ModelRecord, error) {
	return resolveOnce(ctx, &r.models, r.resolver.Model, spaceID, modelID)
}

// Connection implements compiler.Resolver.
func (r *snapshotResolver) Connection(ctx context.Context, spaceID, connectionID string) (compiler.ConnectionRecord, error) {
	return resolveOnce(ctx, &r.connections, r.resolver.Connection, spaceID, connectionID)
}

func resolveOnce[T any](ctx context.Context, resolved *map[[2]string]T, resolve func(context.Context, string, string) (T, error), spaceID, id string) (T, error) {
	key := [2]string{spaceID, id}
	if record, ok := (*resolved)[key]; ok {
		return record, nil
	}
	record, err := resolve(ctx, spaceID, id)
	if err != nil {
		return record, err
	}
	if *resolved == nil {
		*resolved = map[[2]string]T{}
	}
	(*resolved)[key] = record
	return record, nil
}

func productionArtifacts(prepared Prepared) ProductionArtifacts {
	return ProductionArtifacts{
		Plan:             prepared.artifact(plan.ArtifactPlan).Version,
		DependencyBundle: prepared.artifact(plan.ArtifactDependencyBundle).Version,
		Routing:          prepared.artifact(plan.ArtifactRouting).Version,
	}
}
