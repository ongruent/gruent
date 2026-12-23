package execution

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"

	controller "github.com/ongruent/gruent/libs/protocols/controller"
	"github.com/ongruent/gruent/libs/protocols/testrunner"
	"github.com/ongruent/gruent/services/e2e/internal/lifecycle"
	"google.golang.org/grpc"
	"google.golang.org/grpc/status"
)

const inFlightPerRun = 256

// Controller resolves the public HTTP input contract of a published channel.
type Controller interface {
	InputTarget(context.Context, *controller.InputTargetRequest, ...grpc.CallOption) (*controller.InputTargetResponse, error)
}

// ExecutionResult contains measurements that are not part of the polling summary.
type ExecutionResult = lifecycle.ExecutionResult

// Executor submits inputs against the public channel trigger endpoint.
type Executor struct {
	controller  Controller
	baseURL     *url.URL
	client      *http.Client
	maxInFlight int
	now         func() time.Time
}

// New constructs an HTTP executor. maxConcurrentRuns bounds independent runs in the lifecycle and
// also bounds this executor's connection pool, so several runs cannot create unbounded in-flight work.
func New(controllerClient Controller, baseURL string, maxConcurrentRuns int) (*Executor, error) {
	if controllerClient == nil {
		return nil, errors.New("controller client is required")
	}
	parsed, err := url.Parse(baseURL)
	if err != nil {
		return nil, fmt.Errorf("parse HTTP API base URL: %w", err)
	}
	if (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Host == "" || parsed.User != nil || parsed.RawQuery != "" || parsed.Fragment != "" {
		return nil, errors.New("HTTP API base URL must be an absolute HTTP(S) origin without credentials, query, or fragment")
	}
	if maxConcurrentRuns <= 0 {
		return nil, errors.New("maximum concurrent runs must be positive")
	}
	transport := http.DefaultTransport.(*http.Transport).Clone()
	transport.MaxIdleConns = maxConcurrentRuns * inFlightPerRun
	transport.MaxIdleConnsPerHost = transport.MaxIdleConns
	return &Executor{
		controller: controllerClient, baseURL: parsed, maxInFlight: maxConcurrentRuns * inFlightPerRun, now: time.Now,
		client: &http.Client{Transport: transport, CheckRedirect: func(_ *http.Request, _ []*http.Request) error {
			return http.ErrUseLastResponse
		}},
	}, nil
}

// Execute dispatches each planned input when its curve's cumulative integral reaches the next ordinal.
// Slow responses do not shift subsequent deadlines. Cancellation stops new dispatches and waits for
// already-started requests to settle before returning their measurements.
func (e *Executor) Execute(ctx context.Context, request *testrunner.StartRunRequest, configuration *testrunner.RunConfiguration, progress lifecycle.ProgressFunc) (*ExecutionResult, error) {
	if request == nil || configuration == nil || progress == nil {
		return nil, errors.New("request, run configuration, and progress reporting are required")
	}
	if err := validateConfiguration(configuration); err != nil {
		return nil, err
	}
	if len(request.GetPayloads()) == 0 {
		return nil, errors.New("at least one input payload is required")
	}
	target, err := e.controller.InputTarget(ctx, &controller.InputTargetRequest{ChannelId: configuration.GetChannelId()})
	if err != nil {
		return nil, fmt.Errorf("resolve channel input target: %s", status.Convert(err).Message())
	}
	if target.GetChannelId() != configuration.GetChannelId() || target.GetPlanFingerprint() != configuration.GetPlanFingerprint() {
		return nil, errors.New("channel input target no longer matches the prepared plan")
	}
	if target.GetTimeoutMs() <= 0 || target.GetMaxConcurrentExecutions() <= 0 {
		return nil, errors.New("channel input target has invalid timeout or concurrency settings")
	}
	offsets, err := plannedOffsets(configuration.GetDuration().AsDuration(), configuration.GetMaxRequestsPerSecond(), configuration.GetLifecycleCurve(), configuration.GetPlannedInputs())
	if err != nil {
		return nil, err
	}
	startedAt := e.now()
	metrics := newMeasurements(configuration, startedAt, e.now)
	if err := progress(metrics.summary()); err != nil {
		return nil, err
	}
	result := metrics.result()
	limit := min(int(target.GetMaxConcurrentExecutions()), e.maxInFlight)
	slots := make(chan struct{}, limit)
	workers := &sync.WaitGroup{}
	defer func() {
		workers.Wait()
		*result = *metrics.result()
		result.Summary = metrics.summary()
	}()
	for index, offset := range offsets {
		if !waitUntil(ctx, startedAt.Add(offset)) {
			return result, nil
		}
		// Do not launch work after cancellation, even if the last deadline and cancellation coincide.
		if ctx.Err() != nil {
			return result, nil
		}
		select {
		case slots <- struct{}{}:
		case <-ctx.Done():
			return result, nil
		}
		if ctx.Err() != nil {
			<-slots
			return result, nil
		}
		payload := request.GetPayloads()[index%len(request.GetPayloads())]
		httpRequest, err := http.NewRequest(target.GetMethod(), e.targetURL(configuration.GetChannelId()), bytes.NewReader(payload.GetBody()))
		if err != nil {
			return result, fmt.Errorf("create input request: %w", err)
		}
		httpRequest.Header.Set("Content-Type", payload.GetContentType())
		bucket := metrics.dispatch(offset)
		if err := progress(metrics.summary()); err != nil {
			return result, err
		}
		workers.Add(1)
		go func() {
			defer workers.Done()
			defer func() { <-slots }()
			if ctx.Err() != nil {
				return
			}
			attemptContext, cancel := context.WithTimeout(ctx, time.Duration(target.GetTimeoutMs())*time.Millisecond)
			defer cancel()
			e.submit(attemptContext, httpRequest, metrics, bucket)
			_ = progress(metrics.summary())
		}()
	}
	return result, nil
}

func (e *Executor) submit(ctx context.Context, request *http.Request, metrics *measurements, bucket int) {
	metrics.start()
	startedAt := e.now()
	response, err := e.client.Do(request.WithContext(ctx))
	latency := e.now().Sub(startedAt)
	if latency < 0 {
		latency = 0
	}
	if err != nil {
		code := "SUBMISSION_ERROR"
		if errors.Is(ctx.Err(), context.Canceled) {
			code = "SUBMISSION_CANCELED"
		} else if errors.Is(ctx.Err(), context.DeadlineExceeded) {
			code = "SUBMISSION_TIMEOUT"
		}
		message := err.Error()
		if len(message) > 512 {
			message = message[:512]
		}
		metrics.finish(bucket, 0, latency, code, message)
		return
	}
	_, _ = io.Copy(io.Discard, io.LimitReader(response.Body, 64*1024))
	_ = response.Body.Close()
	metrics.finish(bucket, response.StatusCode, latency, "", "")
}

func (e *Executor) targetURL(channelID string) string {
	target := *e.baseURL
	target.Path = strings.TrimSuffix(target.Path, "/") + "/v1/trigger/http/" + url.PathEscape(channelID)
	return target.String()
}

func validateConfiguration(configuration *testrunner.RunConfiguration) error {
	duration := configuration.GetDuration()
	if duration == nil || !duration.IsValid() {
		return errors.New("a valid run duration is required")
	}
	planned, err := testrunner.PlannedInputs(duration.AsDuration(), configuration.GetMaxRequestsPerSecond(), configuration.GetLifecycleCurve())
	if err != nil {
		return err
	}
	if configuration.GetPlannedInputs() != planned {
		return errors.New("planned inputs do not match the lifecycle configuration")
	}
	if planned > configuration.GetMaxTotalInputs() {
		return fmt.Errorf("planned inputs %s exceed the total-input ceiling %d", strconv.FormatUint(planned, 10), configuration.GetMaxTotalInputs())
	}
	return nil
}

func waitUntil(ctx context.Context, deadline time.Time) bool {
	wait := time.Until(deadline)
	if wait <= 0 {
		return ctx.Err() == nil
	}
	timer := time.NewTimer(wait)
	defer timer.Stop()
	select {
	case <-timer.C:
		return ctx.Err() == nil
	case <-ctx.Done():
		return false
	}
}
