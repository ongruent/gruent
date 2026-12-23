package testruns

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gofiber/fiber/v2"
	gruenthttp "github.com/ongruent/gruent/libs/http"
	gruentpermissions "github.com/ongruent/gruent/libs/http/permissions"
	"github.com/ongruent/gruent/libs/id"
	"github.com/ongruent/gruent/libs/protocols/testrunner"
	"github.com/ongruent/gruent/services/http-api/config"
)

const validStartBody = `{
	"payloads":[{"id":"payload-1","contentType":"application/json","body":"{\"value\":1}"}],
	"durationSeconds":60,
	"maxRequestsPerSecond":10,
	"lifecycleCurve":"LIFECYCLE_CURVE_LINEAR"
}`

func testApp() *fiber.App {
	app := fiber.New()
	app.Post("/channels/:channelId/test-runs", StartHandler)
	app.Get("/channels/:channelId/test-runs/:runId", GetHandler)
	return app
}

func setupHandlerTest(t *testing.T) {
	t.Helper()
	oldConfig := config.VaultConf
	oldAuthorize := authorizeRequest
	oldLookup := lookupChannelOrganization
	oldStart := startRun
	oldGet := getRun
	oldGenerator := id.Generator
	config.VaultConf = &config.VaultConfig{E2EMaxTotalInputs: 10000}
	id.Generator = &id.MockStandardIdGenerator{}
	authorizeRequest = func(*gruenthttp.Request[input], gruentpermissions.Action) error { return nil }
	lookupChannelOrganization = func(_ context.Context, channelID, spaceID string) (string, error) {
		if channelID != "channel-1" || spaceID != "space-1" {
			t.Fatalf("unexpected channel scope %s/%s", spaceID, channelID)
		}
		return "org-1", nil
	}
	t.Cleanup(func() {
		config.VaultConf = oldConfig
		authorizeRequest = oldAuthorize
		lookupChannelOrganization = oldLookup
		startRun = oldStart
		getRun = oldGet
		id.Generator = oldGenerator
	})
}

func queuedRun() *testrunner.Run {
	return &testrunner.Run{
		RunId: "rgruentidstub", Status: testrunner.RunStatus_RUN_STATUS_QUEUED,
		Configuration: &testrunner.RunConfiguration{OrgId: "org-1", SpaceId: "space-1", ChannelId: "channel-1"},
	}
}

func request(t *testing.T, app *fiber.App, method, target, body string) *http.Response {
	t.Helper()
	req := httptest.NewRequest(method, target, strings.NewReader(body))
	req.Header.Set("Authorization", "Bearer test-token")
	req.Header.Set("Content-Type", "application/json")
	response, err := app.Test(req)
	if err != nil {
		t.Fatal(err)
	}
	return response
}

func TestStartHandler(t *testing.T) {
	setupHandlerTest(t)
	startRun = func(_ context.Context, request *testrunner.StartRunRequest) (*testrunner.Run, error) {
		if request.OrgId != "org-1" || request.SpaceId != "space-1" || request.ChannelId != "channel-1" {
			t.Fatalf("run scope was not resolved from channel: %+v", request)
		}
		if request.RunId != "rgruentidstub" || request.Duration.AsDuration().Seconds() != 60 ||
			request.LifecycleCurve != testrunner.LifecycleCurve_LIFECYCLE_CURVE_LINEAR ||
			len(request.Payloads) != 1 || string(request.Payloads[0].Body) != `{"value":1}` {
			t.Fatalf("unexpected start request: %+v", request)
		}
		return queuedRun(), nil
	}
	response := request(t, testApp(), http.MethodPost, "/channels/channel-1/test-runs?spaceId=space-1", validStartBody)
	if response.StatusCode != http.StatusAccepted {
		t.Fatalf("status = %d; want %d", response.StatusCode, http.StatusAccepted)
	}
	var body struct {
		Data struct {
			RunID  string `json:"runId"`
			Status string `json:"status"`
		} `json:"data"`
	}
	if err := json.NewDecoder(response.Body).Decode(&body); err != nil {
		t.Fatal(err)
	}
	if body.Data.RunID != "rgruentidstub" || body.Data.Status != "RUN_STATUS_QUEUED" {
		t.Fatalf("unexpected response: %+v", body)
	}
}

func TestStartHandlerEnforcesPlannedInputCeiling(t *testing.T) {
	setupHandlerTest(t)
	config.VaultConf.E2EMaxTotalInputs = 100
	called := false
	startRun = func(context.Context, *testrunner.StartRunRequest) (*testrunner.Run, error) {
		called = true
		return nil, nil
	}
	response := request(t, testApp(), http.MethodPost, "/channels/channel-1/test-runs?spaceId=space-1", validStartBody)
	if response.StatusCode != http.StatusBadRequest || called {
		t.Fatalf("status = %d, runner called = %v; want 400, false", response.StatusCode, called)
	}
}

func TestGetHandler(t *testing.T) {
	setupHandlerTest(t)
	getRun = func(_ context.Context, runID string) (*testrunner.Run, error) {
		if runID != "rgruentidstub" {
			t.Fatalf("run ID = %q", runID)
		}
		return queuedRun(), nil
	}
	response := request(t, testApp(), http.MethodGet, "/channels/channel-1/test-runs/rgruentidstub?spaceId=space-1", "")
	if response.StatusCode != http.StatusOK {
		t.Fatalf("status = %d; want %d", response.StatusCode, http.StatusOK)
	}
}

func TestGetHandlerRejectsRunOutsideChannel(t *testing.T) {
	setupHandlerTest(t)
	getRun = func(context.Context, string) (*testrunner.Run, error) {
		run := queuedRun()
		run.Configuration.ChannelId = "channel-2"
		return run, nil
	}
	response := request(t, testApp(), http.MethodGet, "/channels/channel-1/test-runs/rgruentidstub?spaceId=space-1", "")
	if response.StatusCode != http.StatusNotFound {
		t.Fatalf("status = %d; want %d", response.StatusCode, http.StatusNotFound)
	}
}

func TestHandlersUseChannelPermissions(t *testing.T) {
	setupHandlerTest(t)
	var actions []gruentpermissions.Action
	authorizeRequest = func(request *gruenthttp.Request[input], action gruentpermissions.Action) error {
		if request.Input.SpaceID != "space-1" {
			t.Fatalf("authorization scope = %q", request.Input.SpaceID)
		}
		actions = append(actions, action)
		return fiber.NewError(fiber.StatusForbidden)
	}
	startResponse := request(t, testApp(), http.MethodPost, "/channels/channel-1/test-runs?spaceId=space-1", validStartBody)
	getResponse := request(t, testApp(), http.MethodGet, "/channels/channel-1/test-runs/rgruentidstub?spaceId=space-1", "")
	if startResponse.StatusCode != http.StatusForbidden || getResponse.StatusCode != http.StatusForbidden {
		t.Fatalf("statuses = %d, %d; want 403, 403", startResponse.StatusCode, getResponse.StatusCode)
	}
	if len(actions) != 2 || actions[0] != gruentpermissions.ActionUpdate || actions[1] != gruentpermissions.ActionGet {
		t.Fatalf("authorization actions = %v", actions)
	}
}
