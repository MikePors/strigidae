package github

import "testing"

func TestCheckResultGroups(test *testing.T) {
	tests := []struct {
		result CheckResult
		want   CheckGroup
	}{
		{CheckFailed, CheckGroupFailing},
		{CheckTimedOut, CheckGroupFailing},
		{CheckActionRequired, CheckGroupFailing},
		{CheckRunning, CheckGroupPending},
		{CheckPassed, CheckGroupPassing},
		{CheckCancelled, CheckGroupInactive},
		{CheckSkipped, CheckGroupInactive},
		{CheckNeutral, CheckGroupInactive},
	}
	for _, testCase := range tests {
		if got := testCase.result.Group(); got != testCase.want {
			test.Errorf("%s group = %d, want %d", testCase.result, got, testCase.want)
		}
	}
}

func TestCheckStateFromChecks(test *testing.T) {
	tests := []struct {
		name    string
		results []CheckResult
		want    CheckState
	}{
		{"no checks", nil, ChecksNone},
		{"all passed", []CheckResult{CheckPassed, CheckPassed}, ChecksPassing},
		{"failed beats running", []CheckResult{CheckPassed, CheckRunning, CheckFailed}, ChecksFailing},
		{"timed out fails", []CheckResult{CheckPassed, CheckTimedOut}, ChecksFailing},
		{"running beats passed", []CheckResult{CheckPassed, CheckQueued}, ChecksRunning},
		{"skipped and neutral checks do not count", []CheckResult{CheckPassed, CheckSkipped, CheckNeutral}, ChecksPassing},
		{"only skipped checks pass", []CheckResult{CheckSkipped}, ChecksPassing},
		{"a cancelled check fails", []CheckResult{CheckPassed, CheckCancelled}, ChecksFailing},
		{"a cancelled check beats a running one", []CheckResult{CheckRunning, CheckCancelled}, ChecksFailing},
		{"action required fails", []CheckResult{CheckPassed, CheckActionRequired}, ChecksFailing},
		{"only a cancelled check fails", []CheckResult{CheckCancelled}, ChecksFailing},
	}
	for _, testCase := range tests {
		test.Run(testCase.name, func(test *testing.T) {
			var checks []Check
			for _, result := range testCase.results {
				checks = append(checks, Check{Name: "check", Result: result})
			}
			if got := CheckStateFromChecks(checks); got != testCase.want {
				test.Errorf("CheckStateFromChecks = %q, want %q", got, testCase.want)
			}
		})
	}
}
