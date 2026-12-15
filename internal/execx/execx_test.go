package execx

import (
	"context"
	"os"
	"runtime"
	"strings"
	"testing"
	"time"
)

func TestOSRunStreamsLines(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("uses sh")
	}
	var got []string
	err := OS{}.Run(context.Background(), Cmd{Name: "sh", Args: []string{"-c", "echo a; echo b 1>&2; echo c"}}, func(l Line) {
		got = append(got, l.Text)
	})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Join(got, ",") == "" || len(got) != 3 {
		t.Fatalf("got %v", got)
	}
}

func TestOSRunCancel(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("uses sleep")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
	defer cancel()
	start := time.Now()
	err := OS{}.Run(ctx, Cmd{Name: "sh", Args: []string{"-c", "sleep 10"}}, nil)
	if err == nil {
		t.Fatal("expected cancellation error")
	}
	if time.Since(start) > 3*time.Second {
		t.Fatal("cancel did not kill process promptly")
	}
}

func TestExitError(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("uses sh")
	}
	err := OS{}.Run(context.Background(), Cmd{Name: "sh", Args: []string{"-c", "exit 3"}}, nil)
	ee, ok := err.(*ExitError)
	if !ok || ee.Code != 3 {
		t.Fatalf("got %v", err)
	}
}

func TestCmdString(t *testing.T) {
	c := Cmd{Name: "yosys", Args: []string{"-e", "(.*)is implicitly", "-s", "x.ys"}, Dir: "/a b"}
	s := c.String()
	if !strings.Contains(s, "'(.*)is implicitly'") || !strings.Contains(s, "cd '/a b'") {
		t.Fatal(s)
	}
}

func TestDisplay(t *testing.T) {
	home, _ := os.UserHomeDir()
	c := Cmd{Name: home + "/Library/Python/3.9/bin/mpremote", Args: []string{"exec", "import shrike\nshrike.flash(\"x.bin\")\n", home + "/p/a.bin"}}
	got := c.Display()
	want := `mpremote exec 'import shrike; shrike.flash("x.bin")' ~/p/a.bin`
	if got != want {
		t.Fatalf("got  %s\nwant %s", got, want)
	}
}
