import Cocoa
import WebKit

private let daemonAddr = ProcessInfo.processInfo.environment["ILLUMINATE_ADDR"] ?? "127.0.0.1:17171"
private let baseURL = URL(string: "http://\(daemonAddr)")!
private let healthURL = URL(string: "http://\(daemonAddr)/api/health")!

private let healthSession: URLSession = {
    let cfg = URLSessionConfiguration.ephemeral
    cfg.timeoutIntervalForRequest = 0.4
    cfg.timeoutIntervalForResource = 0.6
    return URLSession(configuration: cfg)
}()

private func isDaemonHealthy() -> Bool {
    let sem = DispatchSemaphore(value: 0)
    var ok = false
    var req = URLRequest(url: healthURL)
    req.timeoutInterval = 0.4
    let task = healthSession.dataTask(with: req) { data, resp, _ in
        if let http = resp as? HTTPURLResponse, http.statusCode == 200, let data, !data.isEmpty {
            ok = true
        }
        sem.signal()
    }
    task.resume()
    _ = sem.wait(timeout: .now() + 0.6)
    return ok
}

private func findDaemonBinary() -> String? {
    let fm = FileManager.default
    let rawExeURL = URL(fileURLWithPath: CommandLine.arguments[0]).standardizedFileURL
    let resolvedExeURL = rawExeURL.resolvingSymlinksInPath().standardizedFileURL
    let rawDir = rawExeURL.deletingLastPathComponent()
    let resolvedDir = resolvedExeURL.deletingLastPathComponent()

    var candidates: [String] = []
    if let envBin = ProcessInfo.processInfo.environment["ILLUMINATE_BIN"], !envBin.isEmpty {
        candidates.append(envBin)
    }
    candidates.append(contentsOf: [
        fm.currentDirectoryPath + "/backend/bin/illuminate",
        resolvedDir.deletingLastPathComponent().appendingPathComponent("backend/bin/illuminate").path,
        rawDir.deletingLastPathComponent().appendingPathComponent("backend/bin/illuminate").path,
        resolvedDir.appendingPathComponent("illuminate").path,
        rawDir.appendingPathComponent("illuminate").path,
    ])
    return candidates.first { fm.isExecutableFile(atPath: $0) }
}

private func escapeHTML(_ s: String) -> String {
    s.replacingOccurrences(of: "&", with: "&amp;")
        .replacingOccurrences(of: "<", with: "&lt;")
        .replacingOccurrences(of: ">", with: "&gt;")
}

private func startupErrorHTML(_ message: String) -> String {
    """
    <!doctype html>
    <html>
    <head>
      <meta charset="utf-8" />
      <style>
        body {
          margin: 0; padding: 32px; background: #0d1117; color: #e6edf3;
          font-family: -apple-system, BlinkMacSystemFont, "SF Mono", Menlo, monospace;
          display: flex; align-items: center; justify-content: center; height: 100vh; box-sizing: border-box;
        }
        .card {
          max-width: 560px; width: 100%; background: #161b22; border: 1px solid #30363d;
          border-radius: 10px; padding: 24px;
        }
        h1 { margin: 0 0 10px; font-size: 16px; color: #ff7b72; }
        pre {
          margin: 0 0 14px; padding: 12px; background: #0d1117; border: 1px solid #30363d;
          border-radius: 6px; white-space: pre-wrap; font-size: 12px; line-height: 1.5; color: #c9d1d9;
        }
        p { margin: 0; font-size: 12px; color: #8b949e; }
        code { color: #79c0ff; }
      </style>
    </head>
    <body>
      <div class="card">
        <h1>Illuminate daemon failed to start</h1>
        <pre>\(escapeHTML(message))</pre>
        <p>Run <code>make build</code> or <code>make serve</code> in the repo, then press <code>⌘R</code> to reload.</p>
      </div>
    </body>
    </html>
    """
}

@MainActor
final class AppDelegate: NSObject, NSApplicationDelegate {
    private var window: NSWindow!
    private var webView: WKWebView!
    private var daemonProcess: Process?
    private var daemonStdin: Pipe?

    func applicationDidFinishLaunching(_ notification: Notification) {
        let startupError = startDaemonIfNeeded()
        setupMenu()
        setupWindow()
        if let err = startupError {
            webView.loadHTMLString(startupErrorHTML(err), baseURL: nil)
        } else {
            webView.load(URLRequest(url: baseURL))
        }
    }

    func applicationShouldTerminateAfterLastWindowClosed(_ sender: NSApplication) -> Bool {
        true
    }

    func applicationWillTerminate(_ notification: Notification) {
        try? daemonStdin?.fileHandleForWriting.close()
        if let proc = daemonProcess, proc.isRunning {
            proc.terminate()
        }
    }

    private func startDaemonIfNeeded() -> String? {
        if isDaemonHealthy() {
            fputs("illuminate-hud: attached to existing daemon at http://\(daemonAddr)\n", stderr)
            return nil
        }
        guard let bin = findDaemonBinary() else {
            let msg = "backend/bin/illuminate not found.\nBuild it with: make build"
            fputs("illuminate-hud: \(msg)\n", stderr)
            return msg
        }
        let proc = Process()
        proc.executableURL = URL(fileURLWithPath: bin)
        proc.arguments = ["serve", "--addr", daemonAddr, "--watch-stdin"]
        let pipe = Pipe()
        proc.standardInput = pipe
        do {
            try proc.run()
            daemonProcess = proc
            daemonStdin = pipe
        } catch {
            let msg = "failed to spawn \(bin): \(error.localizedDescription)"
            fputs("illuminate-hud: \(msg)\n", stderr)
            return msg
        }
        let deadline = Date().addingTimeInterval(4.0)
        while Date() < deadline {
            if isDaemonHealthy() { return nil }
            if !proc.isRunning {
                let msg = "daemon exited early with status \(proc.terminationStatus) (port \(daemonAddr) may already be in use)."
                fputs("illuminate-hud: \(msg)\n", stderr)
                return msg
            }
            Thread.sleep(forTimeInterval: 0.05)
        }
        let msg = "timed out waiting for http://\(daemonAddr)/api/health"
        fputs("illuminate-hud: \(msg)\n", stderr)
        return msg
    }

    private func setupWindow() {
        let rect = NSRect(x: 0, y: 0, width: 840, height: 460)
        let style: NSWindow.StyleMask = [.titled, .closable, .miniaturizable, .resizable]
        window = NSWindow(contentRect: rect, styleMask: style, backing: .buffered, defer: false)
        window.title = "Illuminate"
        window.minSize = NSSize(width: 640, height: 320)
        window.center()

        let cfg = WKWebViewConfiguration()
        webView = WKWebView(frame: rect, configuration: cfg)
        webView.autoresizingMask = [.width, .height]
        window.contentView = webView
        window.makeKeyAndOrderFront(nil)
        NSApp.activate(ignoringOtherApps: true)
    }

    private func setupMenu() {
        let mainMenu = NSMenu()
        let appItem = NSMenuItem()
        mainMenu.addItem(appItem)
        let appMenu = NSMenu()
        appMenu.addItem(NSMenuItem(title: "Reload", action: #selector(reloadPage), keyEquivalent: "r"))
        appMenu.addItem(NSMenuItem.separator())
        appMenu.addItem(NSMenuItem(title: "Quit Illuminate", action: #selector(NSApplication.terminate(_:)), keyEquivalent: "q"))
        appItem.submenu = appMenu

        let editItem = NSMenuItem()
        mainMenu.addItem(editItem)
        let editMenu = NSMenu(title: "Edit")
        editMenu.addItem(NSMenuItem(title: "Copy", action: #selector(NSText.copy(_:)), keyEquivalent: "c"))
        editMenu.addItem(NSMenuItem(title: "Paste", action: #selector(NSText.paste(_:)), keyEquivalent: "v"))
        editMenu.addItem(NSMenuItem(title: "Select All", action: #selector(NSText.selectAll(_:)), keyEquivalent: "a"))
        editItem.submenu = editMenu
        NSApp.mainMenu = mainMenu
    }

    @objc private func reloadPage() {
        if webView.url == nil || webView.url?.scheme == "about" {
            if isDaemonHealthy() {
                webView.load(URLRequest(url: baseURL))
                return
            }
        }
        webView.reload()
    }
}

MainActor.assumeIsolated {
    let app = NSApplication.shared
    app.setActivationPolicy(.regular)
    let delegate = AppDelegate()
    app.delegate = delegate
    app.run()
}
