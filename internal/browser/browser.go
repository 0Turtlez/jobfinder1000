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

// TODO: These need to be reorganized and setup in a more efficient way
// These almost share capibillities and could possibly be 1 function
// states can and should be
// - playwright.WaitUntilStateNetworkidle
// - playwright.WaitUntilStateDomcontentloaded
func GotoURLDomLoaded(page playwright.Page, url string, state playwright.WaitUntilState) error {

	fmt.Printf("\nsearching: %s\n", url)

	_, err := page.Goto(url, playwright.PageGotoOptions{
		WaitUntil: &state,
	})
	if err != nil {
		log.Printf("failed to navigate to page: %v", err)
	}
	return err
}

func GotoURLNetIdle(page playwright.Page, targetURL string, eleType string) ([]playwright.Locator, error) {
	fmt.Printf("Navigating to %s... \n\n", targetURL)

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
			return nil, err
		}
	}

	links := page.Locator(eleType)

	elements, err := links.All()
	if err != nil {
		log.Printf("failed to get elements of type %v: %v", eleType, err)
		return nil, err
	}

	return elements, nil
}
