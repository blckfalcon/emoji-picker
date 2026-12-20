package main

import "github.com/egoist/mygo/ui"

func strokeIcon(body string) *ui.SVG {
	return ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round">` + body + `</svg>`))
}

var (
	iconClock  = strokeIcon(`<circle cx="12" cy="12" r="9"/><path d="M12 7v5l3.5 2"/>`)
	iconSmile  = strokeIcon(`<circle cx="12" cy="12" r="9"/><path d="M8 14s1.5 2 4 2 4-2 4-2"/><path d="M9 9.5h.01M15 9.5h.01" stroke-width="2.2"/>`)
	iconPaw    = strokeIcon(`<ellipse cx="6.5" cy="9" rx="1.7" ry="2.3"/><ellipse cx="11" cy="5.8" rx="1.7" ry="2.3"/><ellipse cx="16" cy="6.8" rx="1.7" ry="2.3"/><ellipse cx="19.2" cy="11" rx="1.6" ry="2.2"/><path d="M6.2 14.2c1.4-1.8 3.4-2.7 5.8-2.7s4.4.9 5.8 2.7c1.7 2.1.7 4.9-1.8 5.5-1.5.3-2.8-.2-4-.2s-2.5.5-4 .2c-2.5-.6-3.5-3.4-1.8-5.5Z"/>`)
	iconFood   = strokeIcon(`<path d="M4 3v6a2 2 0 0 0 2 2h2a2 2 0 0 0 2-2V3"/><path d="M7 3v18"/><path d="M20 15V3a5 5 0 0 0-5 5v6a2 2 0 0 0 2 2h3Z"/><path d="M20 15v6"/>`)
	iconTrophy = strokeIcon(`<path d="M7 9H5a2.5 2.5 0 0 1 0-5h2"/><path d="M17 9h2a2.5 2.5 0 0 0 0-5h-2"/><path d="M5 21h14"/><path d="M10 14.7V17c0 .6-.5 1-1 1.2C7.8 18.8 7 20.2 7 21.5"/><path d="M14 14.7V17c0 .6.5 1 1 1.2 1.2.6 2 2 2 3.3"/><path d="M17 3H7v6a5 5 0 0 0 10 0V3Z"/>`)
	iconPlane  = strokeIcon(`<path d="M17.8 19.2 16 11l3.5-3.5C21 6 21.5 4 21 3c-1-.5-3 0-4.5 1.5L13 8 4.8 6.2c-.5-.1-.9.1-1.1.5l-.3.5c-.2.5-.1 1 .3 1.3L9 12l-2 3H4l-1 1 3 2 2 3 1-1v-3l3-2 3.5 5.3c.3.4.8.5 1.3.3l.5-.2c.4-.3.6-.7.5-1.2z"/>`)
	iconBulb   = strokeIcon(`<path d="M15 14c.2-1 .7-1.7 1.5-2.5 1-.9 1.5-2.2 1.5-3.5A6 6 0 0 0 6 8c0 1 .5 2.2 1.5 3.5.7.7 1.3 1.5 1.5 2.5"/><path d="M9 18h6"/><path d="M10 21.5h4"/>`)
	iconHeart  = strokeIcon(`<path d="M19 14c1.5-1.5 3-3.2 3-5.5A5.5 5.5 0 0 0 16.5 3c-1.8 0-3 .5-4.5 2-1.5-1.5-2.7-2-4.5-2A5.5 5.5 0 0 0 2 8.5C2 10.8 3.5 12.5 5 14l7 7Z"/>`)
	iconFlag   = strokeIcon(`<path d="M4 15s1-1 4-1 5 2 8 2 4-1 4-1V3s-1 1-4 1-5-2-8-2-4 1-4 1Z"/><path d="M4 22v-7"/>`)

	iconSearch = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.6" stroke-linecap="round" stroke-linejoin="round"><circle cx="10.8" cy="10.8" r="7"/><path d="m20 20-4.1-4.1"/></svg>`))
	iconMenu   = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.7" stroke-linecap="butt"><path d="M3.5 7h17M3.5 12h17M3.5 17h17"/></svg>`))
	iconPlay   = strokeIcon(`<rect x="3" y="4" width="18" height="16" rx="4"/><path d="m10 9 5 3-5 3Z"/>`)
)
