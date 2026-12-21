package evals

import "testing"

func TestCandidateLinksRequireUniqueLocalPair(t *testing.T) {
	issue, pr := linkedItem{Number: 7}, linkedItem{Number: 8}
	issue.Repository.NameWithOwner, pr.Repository.NameWithOwner = "a/b", "a/b"
	pr.Back.Nodes = []linkedItem{issue, {Number: 9}}
	issue.Links.Nodes = []linkedItem{pr}
	if issue.partner("a/b") != 0 {
		t.Fatal("paired a PR closing multiple issues")
	}
	issue.Links.Nodes[0].Back.Nodes = pr.Back.Nodes[:1]
	issue.Links.Nodes[0].Repository.NameWithOwner = "other/repo"
	if issue.partner("a/b") != 0 {
		t.Fatal("paired across repositories")
	}
}
