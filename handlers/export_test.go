package handlers

// Hooks for the external tests in handlers_test.

// SendHeartbeat sends the heartbeat its 30-second timer sends.
func (h *SSEHandler) SendHeartbeat() { h.sendHeartbeat() }

// CompactHTML is what a live update's HTML goes through before it is sent.
func CompactHTML(html string) string { return compactHTMLForSSE(html) }
