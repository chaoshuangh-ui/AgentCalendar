package main

import "testing"

func TestPanelLayoutFitsInsideCard(t *testing.T) {
	if todoInputY+todoInputH > winH-12 {
		t.Errorf("todo input bottom %.0f exceeds safe card bottom %.0f (winH=%.0f)",
			todoInputY+todoInputH, winH-12, winH)
	}
	if panelContentBottom >= todoInputY {
		t.Errorf("scrollable viewport bottom %.0f overlaps todo input top %.0f",
			panelContentBottom, todoInputY)
	}
	if todoCardY+todoMinCardH > panelContentBottom {
		t.Errorf("empty todo card bottom %.0f exceeds viewport bottom %.0f",
			todoCardY+todoMinCardH, panelContentBottom)
	}
}
