package ralph

import (
	"os"
	"regexp"
	"strings"
	"testing"
)

// llmsRawPrefix is the URL prefix every doc link in llms.txt starts with.
const llmsRawPrefix = "https://raw.githubusercontent.com/mad01/ralph/main/"

// TestLLMSTxtLinksResolve keeps llms.txt honest: each link must name a file
// that exists in this repo, so a moved or deleted doc fails here.
func TestLLMSTxtLinksResolve(t *testing.T) {
	body, err := os.ReadFile("llms.txt")
	if err != nil {
		t.Fatalf("read llms.txt: %v", err)
	}
	links := regexp.MustCompile(`\]\((https?://[^)]+)\)`).FindAllStringSubmatch(string(body), -1)
	if len(links) == 0 {
		t.Fatal("llms.txt has no links")
	}
	for _, m := range links {
		url := m[1]
		path, ok := strings.CutPrefix(url, llmsRawPrefix)
		if !ok {
			t.Errorf("link %s does not start with %s", url, llmsRawPrefix)
			continue
		}
		if _, err := os.Stat(path); err != nil {
			t.Errorf("link %s: %v", url, err)
		}
	}
}
