package web

import (
	"io/fs"
	"testing"
)

func TestEmbeddedAssetsContainApp(t *testing.T) {
	required := []string{
		"index.html",
		"styles.css",
		"favicon.svg",
		"js/kernel.js",
		"js/coordinator.js",
		"js/keyboard.js",
		"js/lab.js",
		"js/seed.js",
		"js/app.js",
	}
	for _, name := range required {
		if _, err := fs.Stat(Assets(), name); err != nil {
			t.Errorf("内嵌资源缺少 %s: %v", name, err)
		}
	}
}
