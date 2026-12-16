package main

import (
	"bytes"
	"io/fs"
	"os"
	"strings"
	"testing"
)

// The commands the framework brings (migrations, queues, scheduler, generators) are not Rubrel's: each is
// refused like any unknown word, prints nothing and writes no file.
func TestTheFrameworksCommandsAreNotOffered(t *testing.T) {
	t.Chdir(t.TempDir())
	for _, name := range []string{"migrate", "migrate:status", "queue:work", "schedule:run", "list", "route:list", "make:job", "key:generate"} {
		var out bytes.Buffer
		err := run(t.Context(), []string{name}, env(nil), &out)
		if err == nil || !strings.HasPrefix(err.Error(), `unknown command "`+name+`"`) || out.Len() != 0 {
			t.Errorf("rubrel %s = %v, %q", name, err, out.String())
		}
	}
	if err := run(t.Context(), []string{"openapi"}, env(nil), &bytes.Buffer{}); err != nil {
		t.Fatal(err)
	}
	files, err := fs.ReadDir(os.DirFS("."), ".")
	if err != nil || len(files) != 0 {
		t.Errorf("the commands left files: %v, %v", files, err)
	}
}
