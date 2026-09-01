package browser

import (
	"fmt"
	"log"

	"github.com/mxschmitt/playwright-go"
)

func SetUpEngine() (*playwright.Playwright, playwright.Browser, playwright.Page, error) {
	pw, err := playwright.Run()
	if err != nil {
		log.Printf("could not start playwright: %v", err)
		return nil, nil, nil, err
	}

	browser, err := pw.Chromium.Launch(playwright.BrowserTypeLaunchOptions{
		Headless: playwright.Bool(true),
	})
	if err != nil {
		_ = pw.Stop()
		log.Printf("could not setup headless browser: %v", err)
		return nil, nil, nil, err
	}

	page, err := browser.NewPage()
	if err != nil {
		_ = pw.Stop()
		_ = browser.Close()
		log.Printf("could not create blank page: %v", err)
		return nil, nil, nil, err
	}

	return pw, browser, page, nil
}

// Navigate safely routes the page to the target URL, trying networkidle first,
// and falling back to domcontentloaded if the site is slow or keeps connections open.
func Navigate(page playwright.Page, targetURL string) error {
	fmt.Printf("Navigating to %s...\n", targetURL)

	_, err := page.Goto(targetURL, playwright.PageGotoOptions{
		WaitUntil: playwright.WaitUntilStateNetworkidle,
	})

	if err != nil {
		log.Printf("network-idle navigation failed for %s: %v; retrying after DOM content loads", targetURL, err)
		_, err = page.Goto(targetURL, playwright.PageGotoOptions{
			WaitUntil: playwright.WaitUntilStateDomcontentloaded,
		})
		if err != nil {
			log.Printf("failed to navigate to page after fallback: %v", err)
			return err
		}
	}

	return nil
}

// GetElements retrieves all locators matching the provided CSS selector.
func GetElements(page playwright.Page, selector string) ([]playwright.Locator, error) {
	elements, err := page.Locator(selector).All()
	if err != nil {
		log.Printf("failed to get elements for selector %q: %v", selector, err)
		return nil, err
	}

	return elements, nil
}
