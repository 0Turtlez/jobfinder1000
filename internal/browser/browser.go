package browser

import (
	"context"
	"fmt"
	"jobfinder1000/internal/logger"
	"time"

	"github.com/mxschmitt/playwright-go"
)

const (
	navigationTimeout     = 30 * time.Second
	playwrightStepTimeout = 15000
)

func SetUpEngine() (*playwright.Playwright, playwright.Browser, playwright.Page, error) {
	pw, err := playwright.Run()
	if err != nil {
		logger.Log.Error("could not start playwright: %v", err)
		return nil, nil, nil, err
	}

	browser, err := pw.Chromium.Launch(playwright.BrowserTypeLaunchOptions{
		Headless: playwright.Bool(true),
	})
	if err != nil {
		_ = pw.Stop()
		logger.Log.Error("could not setup headless browser: %v", err)
		return nil, nil, nil, err
	}

	page, err := browser.NewPage()
	if err != nil {
		_ = pw.Stop()
		_ = browser.Close()
		logger.Log.Error("could not create blank page: %v", err)
		return nil, nil, nil, err
	}

	return pw, browser, page, nil
}

// Navigate safely routes the page to the target URL, trying networkidle first,
// and falling back to domcontentloaded if the site is slow or keeps connections open.
func Navigate(page playwright.Page, targetURL string) error {
	ctx, cancel := context.WithTimeout(context.Background(), navigationTimeout)
	defer cancel()

	logger.Log.Info("Navigating to %s...", targetURL)

	errChan := make(chan error, 1)

	go timeoutContext(errChan, page, targetURL)
	select {
	case <-ctx.Done():
		_, _ = page.Evaluate("() => window.stop()")
		logger.Log.Error("navigation to %s timed out after %v", targetURL, navigationTimeout)
		return fmt.Errorf("navigation timed out after %v: %w", navigationTimeout, ctx.Err())

	case err := <-errChan:
		if err != nil {
			logger.Log.Error("navigation to %s failed: %v", targetURL, err)
			return err
		}
	}
	return nil
}

func timeoutContext(errChan chan error, page playwright.Page, targetURL string) {
	timeoutMs := playwright.Float(float64(playwrightStepTimeout))

	_, err := page.Goto(targetURL, playwright.PageGotoOptions{
		WaitUntil: playwright.WaitUntilStateNetworkidle,
		Timeout:   timeoutMs,
	})
	if err != nil {
		logger.Log.Warn("network-idle navigation failed for %s: %v; retrying after DOM content loads", targetURL, err)
		_, err = page.Goto(targetURL, playwright.PageGotoOptions{
			WaitUntil: playwright.WaitUntilStateDomcontentloaded,
			Timeout:   timeoutMs,
		})
	}
	errChan <- err
}

// GetElements retrieves all locators matching the provided CSS selector.
func GetElements(page playwright.Page, selector string) ([]playwright.Locator, error) {
	elements, err := page.Locator(selector).All()
	if err != nil {
		logger.Log.Error("failed to get elements for selector %q: %v", selector, err)
		return nil, err
	}

	return elements, nil
}
