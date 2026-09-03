package filter

import "net/url"

func resolveAbsoluteURL(baseURLstr string, hrefStr string) string {
	base, err := url.Parse(baseURLstr)
	if err != nil {
		return hrefStr
	}

	href, err := url.Parse(hrefStr)
	if err != nil {
		return hrefStr
	}

	return base.ResolveReference(href).String()
}
