package main

import (
	"path/filepath"
	"strings"
	"testing"
)

func TestStepLabRecipes(t *testing.T) {
	lab := filepath.Join("..", "..", "examples", "step-lab")
	recipes, err := filepath.Glob(filepath.Join(lab, "*.recipe.yaml"))
	if err != nil || len(recipes) == 0 {
		t.Fatalf("could not discover step-lab recipes: %v", err)
	}
	for _, recipe := range recipes {
		lesson := strings.TrimSuffix(filepath.Base(recipe), ".recipe.yaml")
		t.Run(lesson, func(t *testing.T) {
			cases := filepath.Join(lab, "cases", lesson)
			if code := dispatch([]string{"test", "--recipe", recipe, "--cases", cases}); code != exitOK {
				t.Fatalf("lesson cases: exit %d", code)
			}
		})
	}
}
