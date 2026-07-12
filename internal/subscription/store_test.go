package subscription

import "testing"

func TestSaveSubPreservesUserRenamedSubscription(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	url := "https://example.com/sub/token"

	created, err := SaveSub("example.com", url, 3)
	if err != nil {
		t.Fatalf("SaveSub create error = %v", err)
	}
	if created.Name != "example.com" {
		t.Fatalf("created name = %q", created.Name)
	}

	if _, err := RenameSub(created.ID, "我的订阅"); err != nil {
		t.Fatalf("RenameSub error = %v", err)
	}
	updated, err := SaveSub("example.com", url, 4)
	if err != nil {
		t.Fatalf("SaveSub update error = %v", err)
	}
	if updated.Name != "我的订阅" {
		t.Fatalf("updated name = %q, want user rename preserved", updated.Name)
	}
	if updated.NodeCount != 4 {
		t.Fatalf("node count = %d", updated.NodeCount)
	}
}
