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

const (
	statusTimeoutSeconds = 10
	testTimeoutSeconds   = 60
)

func isChromiumInstalled() bool {
	for _, executableName := range []string{"chromium", "chromium-browser", "google-chrome", "google-chrome-stable", "headless_shell"} {
		if _, err := exec.LookPath(executableName); err == nil {
			return true
		}
	}
	return false
}

func TestBrowserClientsReachCountdown(t *testing.T) {
	if !isChromiumInstalled() {
		t.Skip("no Chromium found")
	}

	_, thisFile, _, _ := goruntime.Caller(0)
	webDirectory := filepath.Join(filepath.Dir(thisFile), "..", "..", "web")
	screenshotPath := filepath.Join(filepath.Dir(thisFile), "..", "..", ".bin", "smoke.png")

	testContext, cancelTest := context.WithTimeout(context.Background(), testTimeoutSeconds*time.Second)
	defer cancelTest()
	matchContext, stopMatch := context.WithCancel(testContext)
	defer stopMatch()
	matchRunner := server.NewMatchRunner()
	go matchRunner.RunTicks(matchContext)

	serveMux := http.NewServeMux()
	serveMux.Handle("/", http.FileServer(http.Dir(webDirectory)))
	serveMux.Handle("/ws", server.NewWebSocketHandler(matchRunner, server.ConnectionLatencyOptions{}))
	httpServer := httptest.NewServer(serveMux)
	defer httpServer.Close()

	allocatorOptions := append(chromedp.DefaultExecAllocatorOptions[:], chromedp.Headless)
	allocatorContext, cancelAllocator := chromedp.NewExecAllocator(testContext, allocatorOptions...)
	defer cancelAllocator()
	firstTabContext, cancelFirstTab := chromedp.NewContext(allocatorContext)
	defer cancelFirstTab()

	pageErrors := make(chan string, 16)
	listenForPageErrors(t, firstTabContext, pageErrors)

	runInTab(t, firstTabContext, chromedp.Navigate(httpServer.URL))
	waitForStatus(t, pageErrors, firstTabContext, "waiting")

	secondTabContext, cancelSecondTab := chromedp.NewContext(firstTabContext)
	defer cancelSecondTab()
	listenForPageErrors(t, secondTabContext, pageErrors)
	runInTab(t, secondTabContext, chromedp.Navigate(httpServer.URL))
	waitForStatus(t, pageErrors, secondTabContext, "countdown")
	waitForStatus(t, pageErrors, firstTabContext, "countdown")

	screenshotBytes := runInTab(t, firstTabContext, chromedp.CaptureScreenshot())
	if err := os.MkdirAll(filepath.Dir(screenshotPath), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(screenshotPath, screenshotBytes, 0o644); err != nil {
		t.Fatal(err)
	}
	t.Logf("screenshot saved to %s", screenshotPath)

	if collectedPageErrors := drainPageErrors(pageErrors); len(collectedPageErrors) > 0 {
		t.Fatalf("browser reported errors: %q", collectedPageErrors)
	}
}

func listenForPageErrors(t *testing.T, tabContext context.Context, pageErrors chan<- string) {
	if err := chromedp.Listen(tabContext, func(event any) {
		var text string
		switch typedEvent := event.(type) {
		case *runtime.EventExceptionThrown:
			text = "exception: " + typedEvent.ExceptionDetails.Text
			if exceptionRemoteObject := typedEvent.ExceptionDetails.Exception; exceptionRemoteObject != nil {
				text += " " + exceptionRemoteObject.Description
			}
		case *runtime.EventConsoleAPICalled:
			if typedEvent.Type != runtime.ConsoleAPICalledTypeError {
				return
			}
			text = "console.error"
			for _, argumentRemoteObject := range typedEvent.Args {
				text += " " + argumentRemoteObject.Description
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

func drainPageErrors(pageErrors <-chan string) []string {
	var collectedPageErrors []string
	for {
		select {
		case pageError := <-pageErrors:
			collectedPageErrors = append(collectedPageErrors, pageError)
		default:
			return collectedPageErrors
		}
	}
}

func waitForStatus(t *testing.T, pageErrors <-chan string, tabContext context.Context, wantedStatus string) {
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
	t.Fatalf("status did not reach %q within %d s, last status %q, page errors %q", wantedStatus, statusTimeoutSeconds, lastStatus, drainPageErrors(pageErrors))
}
