// Package lp drives DeepSeek webchat in a persistent local Chromium tab.
// It retains upstream response extraction, retry and pending-shell recovery.
// Marulin adds desktop CAPTCHA handling, named conversation previews and
// a Client whose browser survives individual terminal requests.
// Authentication uses the website session, never an API key.
package lp
