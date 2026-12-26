# ReAnchor

A focus timer that anchors you with a short bell while you work, to bring your attention back the way you return to an anchor in meditation.

![Focus screen](docs/focus.png)
![Dashboard](docs/dashboard.png)

## What it does

You pick a category such as "Math homework" or "Video editing", set how long you want to work, and start. A bell rings at regular intervals. When you hear it, you come back to your task without having to open the app.

If you notice your mind has wandered before the bell, press `Ctrl+Shift+Space` and the bells come sooner. At the end of a session you say where your mind usually was when the bell rang, and ReAnchor adjusts the interval for next time.

The dashboard shows your daily, weekly and monthly hours and a breakdown by category.

## How it differs from a Pomodoro timer

A Pomodoro timer splits your time into fixed blocks of work and breaks, usually 25 and 5 minutes. ReAnchor leaves the session length to you and helps with what happens inside it, when you are still at your desk but thinking about something else. Its bell interval changes with what you report, so it can ring more often when you drift and less often as you stay with your work.

The adjustment rules are experimental and have not been scientifically validated. So treat the drift count as your own notes rather than a measurement of attention.

Everything is stored on your computer. There are no accounts and ReAnchor does not watch your screen or apps.

## Running it

You need Go 1.27.5 or newer and Node 22 or newer. On macOS, also run `xcode-select --install`. On Windows, you need the WebView2 runtime.

```
cd frontend && npm install && npm run build && cd ..
go mod tidy
go run .
```

Closing the window keeps ReAnchor running. Use the anchor icon in the menu bar or system tray to reopen or quit it.

Your data is in `ReAnchor/reanchor.db` inside your user config folder.
