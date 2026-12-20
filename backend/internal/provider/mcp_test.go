package provider

import (
	"context"
	"testing"
)

func TestMCPSession(t *testing.T) {
	p, err := NewMCP(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	defer p.Close()
	r, err := p.SearchRestaurants(context.Background(), "pizza")
	if err != nil || len(r) != 1 || r[0].ID != "pizza-house" {
		t.Fatalf("search: %v %v", r, err)
	}
	m, err := p.GetMenu(context.Background(), r[0].ID)
	if err != nil || len(m.Categories) == 0 {
		t.Fatalf("menu: %v %v", m, err)
	}
	if len(p.Integration().Tools) != 2 || p.Integration().Calls != 2 {
		t.Fatalf("integration: %+v", p.Integration())
	}
	if _, err = p.GetMenu(context.Background(), "unknown"); err == nil {
		t.Fatal("expected tool error")
	}
}
