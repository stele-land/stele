package stele

import (
    "strings"
    "testing"
)

func TestRender(t *testing.T) {
    if !strings.Contains(Render(""), "Stele") {
	t.Fatal("home page should mention Stele")
    } 
}
