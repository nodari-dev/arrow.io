//go:build smoke

// Package smoketest drives the real client in headless Chromium against the real server.
package smoketest

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	goruntime "runtime"
	"testing"
	"time"

	"github.com/chromedp/cdproto/runtime"
	"github.com/chromedp/chromedp"

	"arrowio/internal/server"
)

const statusTimeoutSeconds = 10

func TestBrowserClientsReachCountdown(t *testing.T) {
	if _, err := exec.LookPath("chromium"); err != nil {
		if _, err := exec.LookPath("google-chrome"); err != nil {
			t.Skip("no Chromium found")
		}
	}

	_, thisFile, _, _ := goruntime.Caller(0)
	webDirectory := filepath.Join(filepath.Dir(thisFile), "..", "..", "web")
	screenshotPath := filepath.Join(filepath.Dir(thisFile), "..", "..", ".bin", "smoke.png")

	matchContext, stopMatch := context.WithCancel(context.Background())
	defer stopMatch()
	matchRunner := server.NewMatchRunner()
	go matchRunner.RunTicks(matchContext)

	serveMux := http.NewServeMux()
	serveMux.Handle("/", http.FileServer(http.Dir(webDirectory)))
	serveMux.Handle("/ws", server.NewWebSocketHandler(matchRunner, server.ConnectionLatencyOptions{}))
	httpServer := httptest.NewServer(serveMux)
	defer httpServer.Close()

	allocatorOptions := append(chromedp.DefaultExecAllocatorOptions[:], chromedp.Headless)
	allocatorContext, cancelAllocator := chromedp.NewExecAllocator(context.Background(), allocatorOptions...)
	defer cancelAllocator()
	firstTabContext, cancelFirstTab := chromedp.NewContext(allocatorContext)
	defer cancelFirstTab()

	pageErrors := make(chan string, 16)
	listenForPageErrors(t, firstTabContext, pageErrors)

	runInTab(t, firstTabContext, chromedp.Navigate(httpServer.URL))
	waitForStatus(t, firstTabContext, "waiting")

	secondTabContext, cancelSecondTab := chromedp.NewContext(firstTabContext)
	defer cancelSecondTab()
	listenForPageErrors(t, secondTabContext, pageErrors)
	runInTab(t, secondTabContext, chromedp.Navigate(httpServer.URL))
	waitForStatus(t, secondTabContext, "countdown")
	waitForStatus(t, firstTabContext, "countdown")

	screenshotBytes := runInTab(t, firstTabContext, chromedp.CaptureScreenshot())
	if err := os.MkdirAll(filepath.Dir(screenshotPath), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(screenshotPath, screenshotBytes, 0o644); err != nil {
		t.Fatal(err)
	}
	t.Logf("screenshot saved to %s", screenshotPath)

	select {
	case pageError := <-pageErrors:
		t.Fatalf("browser reported an error: %s", pageError)
	default:
	}
}

func listenForPageErrors(t *testing.T, tabContext context.Context, pageErrors chan<- string) {
	if err := chromedp.Listen(tabContext, func(event any) {
		var text string
		switch typedEvent := event.(type) {
		case *runtime.EventExceptionThrown:
			text = "exception: " + typedEvent.ExceptionDetails.Text
		case *runtime.EventConsoleAPICalled:
			if typedEvent.Type != runtime.ConsoleAPICalledTypeError {
				return
			}
			text = "console.error"
			for _, argument := range typedEvent.Args {
				text += " " + argument.Description
			}
		default:
			return
		}
		select {
		case pageErrors <- text:
		default:
		}
	}); err != nil {
		t.Fatal(err)
	}
}

func runInTab[T any](t *testing.T, tabContext context.Context, action chromedp.Action[T]) T {
	t.Helper()
	result, err := chromedp.Run(tabContext, action)
	if err != nil {
		t.Fatal(err)
	}
	return result
}

func waitForStatus(t *testing.T, tabContext context.Context, wantedStatus string) {
	t.Helper()
	deadline := time.Now().Add(statusTimeoutSeconds * time.Second)
	lastStatus := ""
	for time.Now().Before(deadline) {
		lastStatus = runInTab(t, tabContext, chromedp.Evaluate[string](`globalThis.arrowioStatus || ""`))
		if lastStatus == wantedStatus {
			return
		}
		time.Sleep(100 * time.Millisecond)
	}
	t.Fatalf("status did not reach %q within %d s, last status %q", wantedStatus, statusTimeoutSeconds, lastStatus)
}
