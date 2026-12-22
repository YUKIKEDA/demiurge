package main

import "testing"

func TestShouldRunStartupLiveVerification(t *testing.T) {
	cases := []struct {
		env  string
		want bool
	}{
		{"", false},
		{"0", false},
		{"true", false},
		{"1", true},
		{" 1 ", true},
	}
	for _, tc := range cases {
		if got := shouldRunStartupLiveVerification(tc.env); got != tc.want {
			t.Errorf("shouldRunStartupLiveVerification(%q) = %v, want %v", tc.env, got, tc.want)
		}
	}
}

func TestIsPlaceholderGitHubRepo(t *testing.T) {
	cases := []struct {
		owner string
		repo  string
		want  bool
	}{
		{"your-org", "your-repo", true},
		{"YOUR-ORG", "real-repo", true},
		{"real-org", "your-repo", true},
		{"YUKIKEDA", "demiurge", false},
	}
	for _, tc := range cases {
		if got := isPlaceholderGitHubRepo(tc.owner, tc.repo); got != tc.want {
			t.Errorf("isPlaceholderGitHubRepo(%q, %q) = %v, want %v", tc.owner, tc.repo, got, tc.want)
		}
	}
}
