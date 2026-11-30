package fake

import (
	"context"
	"errors"
	"testing"

	"github.com/google/go-cmp/cmp"

	"github.com/MikePors/strigidae/internal/github"
)

func TestAddLabel(test *testing.T) {
	repository := github.Repository{Owner: "acme", Name: "widgets"}
	tests := []struct {
		name       string
		identifier string
		label      string
		wantErr    error
		wantAnyErr bool
		want       []github.Label
	}{
		{"adds", "PR_1", "bug", nil, false, []github.Label{{Name: "docs"}, {Name: "bug", Color: "d73a4a"}}},
		{"matches without regard to case, keeps the repository's spelling", "PR_1", "BUG", nil, false, []github.Label{{Name: "docs"}, {Name: "bug", Color: "d73a4a"}}},
		{"already on the pull request", "PR_1", "docs", nil, false, []github.Label{{Name: "docs"}}},
		{"unknown label", "PR_1", "nope", github.ErrNotFound, false, []github.Label{{Name: "docs"}}},
		{"wrong identifier", "PR_other", "bug", nil, true, []github.Label{{Name: "docs"}}},
	}
	for _, testCase := range tests {
		test.Run(testCase.name, func(test *testing.T) {
			client := New()
			client.SetLabels(repository, []github.Label{{Name: "bug", Color: "d73a4a"}, {Name: "docs"}})
			client.SetPullRequest(github.PullRequestDetail{
				PullRequest: github.PullRequest{Identifier: "PR_1", Repository: repository, Number: 1},
				Labels:      []github.Label{{Name: "docs"}},
			})
			err := client.AddLabel(context.Background(), github.AddLabelInput{Repository: repository, Number: 1, PullRequestIdentifier: testCase.identifier, Name: testCase.label})
			switch {
			case testCase.wantErr != nil && !errors.Is(err, testCase.wantErr):
				test.Errorf("error = %v, want %v", err, testCase.wantErr)
			case testCase.wantAnyErr && err == nil:
				test.Error("no error")
			case testCase.wantErr == nil && !testCase.wantAnyErr && err != nil:
				test.Errorf("error = %v", err)
			}
			detail, _ := client.GetPullRequest(context.Background(), repository, 1)
			if diff := cmp.Diff(testCase.want, detail.Labels); diff != "" {
				test.Errorf("labels (-want +got):\n%s", diff)
			}
			wantRecorded := err == nil
			if got := len(client.LabelAdditions()) == 1; got != wantRecorded {
				test.Errorf("recorded = %v, want %v", got, wantRecorded)
			}
		})
	}
}
