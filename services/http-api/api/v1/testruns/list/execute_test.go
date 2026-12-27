package testrunsList

import (
	"context"
	"testing"
	"time"

	gruenthttp "github.com/ongruent/gruent/libs/http"
	"github.com/ongruent/gruent/services/http-api/services/testreports"
	"go.opentelemetry.io/otel/trace"
)

type fakeLister struct {
	prefix string
}

func (f *fakeLister) List(_ context.Context, prefix string) ([]testreports.Report, error) {
	f.prefix = prefix
	return []testreports.Report{{RunID: "run-1", LastModified: time.Date(2026, 12, 24, 12, 0, 0, 0, time.UTC)}}, nil
}

func TestExecuteWithListerUsesChannelPrefix(t *testing.T) {
	lister := &fakeLister{}
	request := &gruenthttp.Request[Input]{
		Context: context.Background(), Span: trace.SpanFromContext(context.Background()),
		Input: Input{OrgId: "org-1", SpaceId: "space-1", ChannelId: "channel-1"},
	}
	output, err := executeWithLister(request, lister)
	if err != nil {
		t.Fatal(err)
	}
	if lister.prefix != "orgs/org-1/spaces/space-1/channels/channel-1/test-runs/" {
		t.Fatalf("unexpected prefix %q", lister.prefix)
	}
	if len(*output) != 1 || (*output)[0].RunID != "run-1" {
		t.Fatalf("unexpected output %+v", output)
	}
}
