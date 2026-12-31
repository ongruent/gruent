package ingress_test

import (
	"testing"

	"github.com/gofiber/fiber/v2"
	"github.com/ongruent/gruent/libs/engine/routing"
	"github.com/ongruent/gruent/libs/engine/signing"
	"github.com/ongruent/gruent/services/http-api/services/ingress"
)

func TestSandboxTriggersOnlyReachTheSandbox(t *testing.T) {
	signer, err := signing.NewSigner("local-dev-1", seed)
	if err != nil {
		t.Fatal(err)
	}
	keyring, err := ingress.ParseKeyring("local-dev-1=" + signer.PublicKey())
	if err != nil {
		t.Fatal(err)
	}
	routes := storage{}
	routes.publish(t, signer, "c1")
	routes.publishTo(t, signer, routing.Target{ChannelID: "c1", DeploymentID: "d2", Environment: routing.EnvironmentSandbox})
	reconciler := &routing.Reconciler{Reader: routes, Keyring: keyring, Table: routing.NewTable()}
	if changes, err := reconciler.Reconcile(t.Context()); err != nil || len(changes.Failed) > 0 {
		t.Fatalf("unexpected reconciliation %+v, %v", changes, err)
	}
	worker := &runtime{}
	ingress.Use(ingress.New(reconciler, worker))
	t.Cleanup(func() { ingress.Use(nil) })

	server := fiber.New()
	server.Post("/v1/trigger/http/:channelId", ingress.Trigger(func(ctx *fiber.Ctx) error { return ctx.SendStatus(fiber.StatusTeapot) }))
	server.Post("/v1/trigger/http/sandbox/:deploymentId", ingress.SandboxTrigger())

	for path, subject := range map[string]string{
		"/v1/trigger/http/c1":         "gruent.v1.invocations.c1",
		"/v1/trigger/http/sandbox/d2": "gruent.v1.invocations.sandbox.d2",
	} {
		if response, _ := send(t, server, "POST", path, "application/json", `{"deviceId":"d1"}`); response.StatusCode != 200 || worker.subject != subject {
			t.Fatalf("%s: %d on %s, want 200 on %s", path, response.StatusCode, worker.subject, subject)
		}
	}
	// A sandbox without a route never falls through to the legacy trigger.
	if response, _ := send(t, server, "POST", "/v1/trigger/http/sandbox/d9", "application/json", `{}`); response.StatusCode != fiber.StatusNotFound {
		t.Fatalf("unknown sandbox: %d", response.StatusCode)
	}
}
