package deploy

import "testing"

func TestNormalizeRepoURL(t *testing.T) {
	cases := []struct {
		name string
		raw  string
		want string
	}{
		{name: "empty", raw: "   ", want: ""},
		{name: "bare owner/repo", raw: "ptkrisnaanggara/goploy", want: "https://github.com/ptkrisnaanggara/goploy.git"},
		{name: "bare owner/repo with .git", raw: "ptkrisnaanggara/goploy.git", want: "https://github.com/ptkrisnaanggara/goploy.git"},
		{name: "bare with whitespace and trailing slash", raw: "  ptkrisnaanggara/goploy/  ", want: "https://github.com/ptkrisnaanggara/goploy.git"},
		{name: "github.com shorthand", raw: "github.com/ptkrisnaanggara/goploy", want: "https://github.com/ptkrisnaanggara/goploy.git"},
		{name: "github.com shorthand with .git", raw: "github.com/ptkrisnaanggara/goploy.git", want: "https://github.com/ptkrisnaanggara/goploy.git"},
		{name: "gitlab.com shorthand", raw: "gitlab.com/group/repo", want: "https://gitlab.com/group/repo.git"},
		{name: "gitlab.com nested group", raw: "gitlab.com/org/sub/repo", want: "https://gitlab.com/org/sub/repo.git"},
		{name: "bitbucket.org shorthand", raw: "bitbucket.org/team/app", want: "https://bitbucket.org/team/app.git"},
		{name: "custom self-hosted git host", raw: "git.internal.example.com/team/service", want: "https://git.internal.example.com/team/service.git"},
		{name: "full https preserved", raw: "https://github.com/ptkrisnaanggara/goploy", want: "https://github.com/ptkrisnaanggara/goploy"},
		{name: "full https with .git preserved", raw: "https://github.com/ptkrisnaanggara/goploy.git", want: "https://github.com/ptkrisnaanggara/goploy.git"},
		{name: "full http preserved", raw: "http://git.local/team/app.git", want: "http://git.local/team/app.git"},
		{name: "ssh scheme preserved", raw: "ssh://git@github.com/ptkrisnaanggara/goploy.git", want: "ssh://git@github.com/ptkrisnaanggara/goploy.git"},
		{name: "scp git@ preserved", raw: "git@github.com:ptkrisnaanggara/goploy.git", want: "git@github.com:ptkrisnaanggara/goploy.git"},
		{name: "local absolute path untouched", raw: "/tmp/local-git-repo-123", want: "/tmp/local-git-repo-123"},
		{name: "local relative dot path untouched", raw: "./my-repo", want: "./my-repo"},
		{name: "local parent relative path untouched", raw: "../other/repo", want: "../other/repo"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := normalizeRepoURL(tc.raw); got != tc.want {
				t.Errorf("normalizeRepoURL(%q) = %q, want %q", tc.raw, got, tc.want)
			}
		})
	}
}
