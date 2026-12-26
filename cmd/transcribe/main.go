// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.

package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"log"
	"math"
	"net"
	"net/http"
	neturl "net/url"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"runtime"
	"runtime/debug"
	"strings"
	"time"

	"github.com/moliri-app/transcribe/internal/autostart"
	"github.com/moliri-app/transcribe/internal/datadir"
	"github.com/moliri-app/transcribe/internal/media"
	"github.com/moliri-app/transcribe/internal/memo"
	"github.com/moliri-app/transcribe/internal/prefs"
	"github.com/moliri-app/transcribe/internal/runner"
	"github.com/moliri-app/transcribe/internal/server"
	"github.com/moliri-app/transcribe/internal/setup"
	"github.com/moliri-app/transcribe/internal/sidecar"
	"github.com/moliri-app/transcribe/internal/update"
)

// dataDir is the data dir a start parameter fixes (--data, TRANSCRIBE_DATA), else the one
// internal/datadir finds; fixed tells which.
func dataDir(flagged string) (dir string, fixed bool) {
	if flagged != "" {
		return flagged, true
	}
	if d := os.Getenv("TRANSCRIBE_DATA"); d != "" {
		return d, true
	}
	exe, err := os.Executable()
	if err != nil {
		return datadir.Default(), false
	}
	dir, missing := datadir.Resolve(exe)
	if missing == "" {
		return dir, false
	}
	if !confirm(tx("The data folder %s cannot be reached. Is the drive connected?\n\n“Yes” starts Transcribe with the default folder %s, “No” quits it.",
		missing, datadir.Default())) {
		os.Exit(1)
	}
	if err := datadir.Forget(); err != nil {
		fail(err)
	}
	return datadir.Default(), false
}

func openBrowser(url string) {
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "windows":
		cmd = exec.Command("rundll32", "url.dll,FileProtocolHandler", url)
	case "darwin":
		cmd = exec.Command("open", url)
	default:
		cmd = exec.Command("xdg-open", url)
	}
	_ = cmd.Start()
}

// fail reports a fatal error in a message box (the Windows build has no console).
func fail(err error) {
	log.Println("Fehler:", err)
	showError(tx("Error: %s", err.Error()))
	os.Exit(1)
}

// setupLog writes the log to <data>/transcribe.log (and stderr when a console exists).
func setupLog(dataDir string) {
	_ = os.MkdirAll(dataDir, 0o755)
	f, err := os.OpenFile(filepath.Join(dataDir, "transcribe.log"), os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o644)
	if err == nil {
		log.SetOutput(io.MultiWriter(f, os.Stderr))
	}
	// What a crash leaves (a panic, a fatal runtime error, an exception in the speech recognition
	// libraries) goes to stderr only, which the Windows build does not have: keep it in crash.log,
	// appended, as the next start empties transcribe.log.
	if c, err := os.OpenFile(filepath.Join(dataDir, "crash.log"), os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644); err == nil {
		_ = debug.SetCrashOutput(c, debug.CrashOptions{})
		c.Close() // SetCrashOutput keeps a duplicate
	}
}

func main() {
	data := flag.String("data", "", "data directory (audio/, results/, models/); default: the one chosen in the settings, else "+datadir.Default())
	port := flag.Int("port", 31765, "HTTP port")
	noBrowser := flag.Bool("no-browser", false, "do not open the browser")
	background := flag.Bool("background", false, "start without a window, in the notification area (as at sign-in)")
	threads := flag.Int("threads", prefs.DefaultThreads(), "default thread count for new jobs")
	showVersion := flag.Bool("version", false, "print the version and exit")
	flag.Parse()
	if *showVersion {
		fmt.Println(version)
		return
	}
	var fixed bool
	*data, fixed = dataDir(*data)

	// before setupLog, which would empty the running app's log
	unlock, ok := claimInstance(*data, !*noBrowser && !*background)
	if !ok {
		return
	}
	defer unlock()
	setupLog(*data)
	useLocaleOf(*data)
	log.Println("Transcribe", version)

	// an update puts the new EXE in place and ends the app; the new one starts once this one is done
	exe, _ := os.Executable()
	var restartArgs []string
	defer func() {
		if restartArgs != nil {
			log.Println("starting the new version")
			unlock() // the new version may serve the data dir now
			relaunch(exe, restartArgs)
		}
	}()
	go update.Cleanup(exe) // the EXE the last update replaced
	if !fixed {
		go datadir.Cleanup(*data) // the folder the data was moved from
	}

	for _, d := range []string{"audio", "results", "models"} {
		if err := os.MkdirAll(filepath.Join(*data, d), 0o755); err != nil {
			fail(err)
		}
	}
	media.SetDataDir(*data)
	go media.LinkedIn(*data) // the first walk of the connected folders, before the library asks for it
	pl := runner.New(*data)
	upd := newUpdater(exe)
	srv := server.New(server.Config{DataDir: *data, Runner: pl.Run, Retranscriber: pl, Threads: *threads, Live: pl.OpenLive, Warmer: pl, Voices: pl,
		OCR: ocrEngines(*data, pl), Updater: upd, Embed: embedModel(*data, pl, *threads),
		EmbedFetch: func(ctx context.Context) error { return setup.FetchEmbedModel(ctx, *data) },
		Filter:     filterModel(*data), FilterModel: setup.LLMModelName, FilterSizeMB: setup.LLMSizeMB,
		FilterFetch: func(ctx context.Context) error { return setup.FetchLLM(ctx, *data) }})
	srv.Live.Warm() // while the live mode is on, recognition is loaded once it can be
	go func() {
		if err := setup.EnsureAll(context.Background(), *data, prefs.Load(*data).UsesModels()); err != nil {
			log.Println("setup:", err)
		}
		srv.Live.Warm() // on the first start, the models it needs have only just come
	}()
	dict := &dictation{hub: srv.Live, data: *data}
	if runtime.GOOS == "windows" {
		srv.Dictation = dict
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	srv.Start(ctx)

	lns, err := listenLoopback(*port)
	if err != nil {
		fail(err)
	}
	listenPort := lns[0].Addr().(*net.TCPAddr).Port
	if listenPort != *port {
		log.Printf("port %d is busy, picked %d", *port, listenPort)
	}
	url := fmt.Sprintf("http://localhost:%d", listenPort)
	fmt.Println(url, "(data:", *data+")")
	restart := func() {
		restartArgs = relaunchArgs(os.Args[1:], listenPort, *noBrowser && !*background)
		stop()
	}
	if !fixed {
		srv.Restart = restart // once the data moved to another folder
	}
	hs := &http.Server{Handler: srv.Handler()}
	for _, ln := range lns {
		go func() {
			if err := hs.Serve(ln); !errors.Is(err, http.ErrServerClosed) {
				fail(err)
			}
		}()
	}
	writeInstance(*data, url)
	defer removeInstance(*data)
	var tr *tray
	if upd != nil {
		upd.Idle = func() bool { return !srv.Queue.Busy() && !srv.Live.Busy() }
		upd.Restart = restart
		upd.Found = func(v string) {
			tr.notify(tx("Transcribe %s is available", strings.TrimPrefix(v, "v")),
				tx("A click on “Update” in the icon's menu or in the settings installs the new version."))
		}
	}
	if *noBrowser && !*background {
		dict.attach(nil) // no tray icon, so no shortcut; the settings say why
	}

	if !*noBrowser || *background {
		tr = startTray(trayActions{
			open:     func() { showAppWindow(url, *data) },
			settings: func() { openAppWindow(url+"/settings", *data) },
			quit: func() {
				closeAppWindows(*data) // a window left open would only show that the app is gone
				stop()
			},

			dictate:       dict.toggle,
			cancelDictate: dict.cancel,
			openNote:      func(id string) { openAppWindow(url+"/live?aufnahme="+neturl.QueryEscape(id), *data) },

			updateItem: func() (string, bool) { return updateMenuItem(upd) },
			update: func() {
				if upd.Install() == nil {
					openAppWindow(url+"/settings#programm", *data)
				}
			},
		})
		defer tr.close()
		dict.attach(tr)
		// a page asks for the app while no window is in sight: the window would show the request,
		// the notification brings it there
		srv.Live.Asked = func(origin, client string) {
			if srv.WindowInSight() {
				return
			}
			title := tx("May %s use Transcribe?", strings.TrimPrefix(strings.TrimPrefix(origin, "https://"), "http://"))
			if origin == "null" {
				title = tx("May a file or an embedded page use Transcribe?")
			}
			tr.notifyThen(title,
				tx("The page wants to turn speech into text or have text read from images. Click here to see the request."),
				func() { showAppWindow(url, *data) })
		}
		firstWait := 90 * time.Second
		if *background {
			firstWait = math.MaxInt64 // started without a window: wait until one was opened and closed again
		} else {
			openAppWindow(url, *data)
		}
		go func() {
			told := false
			for range time.Tick(3 * time.Second) {
				switch {
				// a minimized or covered window's page beats rarely, or not at all while the browser
				// freezes it: a window still there counts as open
				case !srv.WindowGone(150*time.Second, firstWait) || hasAppWindow(*data):
				case prefs.Load(*data).Background || autostart.Enabled():
					if !told && srv.WindowSeen() {
						log.Println("window closed, running on in the background")
						tr.notify(tx("Transcribe keeps running in the background"),
							tx("Jobs and live requests carry on. Click the icon to open the window again."))
						told = true
					}
				case !srv.Queue.Busy() && !srv.Live.Busy():
					// window closed, no job or live transcription active
					log.Println("window closed, shutting down")
					stop()
					return
				}
			}
		}()
	}

	if upd != nil {
		go upd.Run(ctx)
	}

	<-ctx.Done()
	sctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	_ = hs.Shutdown(sctx)
	srv.Queue.Wait()
	sidecar.Flush()
	memo.Flush()
	srv.FlushIndex()
}
