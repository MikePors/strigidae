package fake

import (
	"context"
	"errors"
	"testing"

	"github.com/google/go-cmp/cmp"

	"github.com/MikePors/strigidae/internal/github"
)

func TestAddLabels(test *testing.T) {
	repository := github.Repository{Owner: "acme", Name: "widgets"}
	labels := []github.Label{{Identifier: "LA_1", Name: "bug", Color: "d73a4a"}, {Identifier: "LA_2", Name: "docs", Color: "0075ca"}}
	tests := []struct {
		name       string
		identifier string
		labels     []string
		wantErr    bool
		wantNames  []string
	}{
		{"adds a label", "PR_1", []string{"LA_2"}, false, []string{"bug", "docs"}},
		{"adding one the pull request has changes nothing", "PR_1", []string{"LA_1"}, false, []string{"bug"}},
		{"wrong pull request identifier", "PR_other", []string{"LA_2"}, true, []string{"bug"}},
		{"unknown label", "PR_1", []string{"LA_9"}, true, []string{"bug"}},
	}
	for _, testCase := range tests {
		test.Run(testCase.name, func(test *testing.T) {
			client := New()
			client.SetLabels(repository, labels)
			client.SetPullRequest(github.PullRequestDetail{
				PullRequest: github.PullRequest{Identifier: "PR_1", Repository: repository, Number: 1},
				Labels:      []github.Label{{Name: "bug", Color: "d73a4a"}},
			})
			err := client.AddLabels(context.Background(), github.AddLabelsInput{Repository: repository, Number: 1, PullRequestIdentifier: testCase.identifier, LabelIdentifiers: testCase.labels})
			if (err != nil) != testCase.wantErr {
				test.Fatalf("err = %v, want error: %v", err, testCase.wantErr)
			}
			detail, err := client.GetPullRequest(context.Background(), repository, 1)
			if err != nil {
				test.Fatal(err)
			}
			var names []string
			for _, label := range detail.Labels {
				names = append(names, label.Name)
			}
			if diff := cmp.Diff(testCase.wantNames, names); diff != "" {
				test.Errorf("labels (-want +got):\n%s", diff)
			}
			if recorded := len(client.LabelAdditions()); recorded != map[bool]int{false: 1, true: 0}[testCase.wantErr] {
				test.Errorf("%d additions recorded", recorded)
			}
		})
	}
}

func TestListLabelsPagesAndRefusesUnknownRepositories(test *testing.T) {
	repository := github.Repository{Owner: "acme", Name: "widgets"}
	client := New()
	client.SetLabels(repository, []github.Label{{Identifier: "LA_1", Name: "a"}, {Identifier: "LA_2", Name: "b"}, {Identifier: "LA_3", Name: "c"}})
	page, err := client.ListLabels(context.Background(), repository, github.PageRequest{Limit: 2})
	if err != nil || len(page.Items) != 2 || !page.HasMore() {
		test.Fatalf("first page = %+v, %v", page, err)
	}
	page, err = client.ListLabels(context.Background(), repository, github.PageRequest{Limit: 2, After: page.Next})
	if err != nil || len(page.Items) != 1 || page.HasMore() {
		test.Fatalf("second page = %+v, %v", page, err)
	}
	if _, err := client.ListLabels(context.Background(), github.Repository{Owner: "acme", Name: "none"}, github.PageRequest{}); !errors.Is(err, github.ErrNotFound) {
		test.Errorf("err = %v, want ErrNotFound", err)
	}
}

func TestListLabelsOfAKnownRepositoryWithoutLabelsIsEmpty(test *testing.T) {
	repository := github.Repository{Owner: "acme", Name: "widgets"}
	client := New()
	client.SetPullRequest(github.PullRequestDetail{PullRequest: github.PullRequest{Repository: repository, Number: 1}})
	page, err := client.ListLabels(context.Background(), repository, github.PageRequest{})
	if err != nil || len(page.Items) != 0 || page.HasMore() {
		test.Errorf("page = %+v, err = %v; GitHub answers an empty list for a repository without labels", page, err)
	}
	other := New()
	other.SetPullRequests(repository, nil)
	if page, err := other.ListLabels(context.Background(), repository, github.PageRequest{}); err != nil || len(page.Items) != 0 {
		test.Errorf("page = %+v, err = %v for a repository with a pull request list", page, err)
	}
}

func TestListLabelsKnowsARepositoryFromSearchResultsAndPendingReviews(test *testing.T) {
	repository := github.Repository{Owner: "acme", Name: "widgets"}
	searched := New()
	searched.SetSearchResults("review-requested:@me", []github.PullRequest{{Repository: repository, Number: 7}})
	pending := New()
	pending.SetPendingReview(repository, 3, &github.PendingReview{})
	for name, client := range map[string]*Client{"search results": searched, "a pending review": pending} {
		if page, err := client.ListLabels(context.Background(), repository, github.PageRequest{}); err != nil || len(page.Items) != 0 {
			test.Errorf("%s: page = %+v, err = %v", name, page, err)
		}
	}
	other := github.Repository{Owner: "acme", Name: "other"}
	if _, err := searched.ListLabels(context.Background(), other, github.PageRequest{}); !errors.Is(err, github.ErrNotFound) {
		test.Errorf("an unknown repository: err = %v, want not found", err)
	}
}

func TestAddLabelsDoesNotDuplicateALabelByCase(test *testing.T) {
	repository := github.Repository{Owner: "acme", Name: "widgets"}
	client := New()
	client.SetPullRequest(github.PullRequestDetail{
		PullRequest: github.PullRequest{Repository: repository, Number: 1, Identifier: "PR_1"},
		Labels:      []github.Label{{Name: "Bug"}},
	})
	client.SetLabels(repository, []github.Label{{Identifier: "LA_bug", Name: "bug"}})
	if err := client.AddLabels(context.Background(), github.AddLabelsInput{Repository: repository, Number: 1, PullRequestIdentifier: "PR_1", LabelIdentifiers: []string{"LA_bug"}}); err != nil {
		test.Fatal(err)
	}
	detail, err := client.GetPullRequest(context.Background(), repository, 1)
	if err != nil || len(detail.Labels) != 1 {
		test.Errorf("labels = %+v, err = %v; the same label in another case was added twice", detail.Labels, err)
	}
}
